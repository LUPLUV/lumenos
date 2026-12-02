import { create } from "zustand";
import {
  ProgrammerService,
  type EffectSpec,
  type FixtureState,
  type LiveEffect,
  type Look,
  type ProgrammerState,
  type Vec3,
} from "@/lib/api";
import { createCoalescer } from "@/lib/coalesce";
import { errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";

/** Merges look b over a with the backend's rules (colour vs CCT, target vs pan/tilt). */
export function mergeLook(a: Look, b: Look): Look {
  const out: Look = { ...a };
  for (const [k, v] of Object.entries(b) as [keyof Look, unknown][]) {
    if (v === undefined || v === null) continue;
    (out as Record<string, unknown>)[k] = v;
  }
  if (b.color != null) delete out.cct;
  else if (b.cct != null) delete out.color;
  if (b.target != null) {
    delete out.pan;
    delete out.tilt;
  } else if (b.pan != null || b.tilt != null) delete out.target;
  return out;
}

const fail = (err: unknown) => useConsole.getState().notify(errorMessage(err), "error");

// Continuous controls (faders, colour picker, pan/tilt pad) send at most one
// call per attribute set and animation frame, always with the latest value.
const sendLook = createCoalescer<{ ids: number[]; look: Look }>((_k, v) => {
  ProgrammerService.SetLook(v.ids, v.look).catch(fail);
});
const sendChannel = createCoalescer<{ ids: number[]; channel: string; value: number }>((_k, v) => {
  ProgrammerService.SetChannel(v.ids, v.channel, v.value).catch(fail);
});
const sendCellColor = createCoalescer<{ ids: number[]; cells: number[]; hex: string }>((_k, v) => {
  ProgrammerService.SetCellColor(v.ids, v.cells, v.hex).catch(fail);
});

interface ProgrammerStore {
  fixtures: Record<number, FixtureState>;
  effects: LiveEffect[];

  receive: (s: ProgrammerState) => void;
  sync: () => Promise<void>;
  /** Sets attributes on the selection (or ids). */
  setLook: (look: Look, ids?: number[]) => void;
  setChannel: (channel: string, value: number, ids?: number[]) => void;
  setCellColor: (cells: number[], hex: string, ids?: number[]) => void;
  aimAt: (point: Vec3) => Promise<void>;
  aimAtPOI: (poiId: number) => Promise<void>;
  highlight: () => Promise<void>;
  release: (ids: number[]) => Promise<void>;
  clear: () => Promise<void>;
  startEffect: (spec: EffectSpec) => Promise<number | undefined>;
  stopEffect: (id: number) => Promise<void>;
}

export const useProgrammer = create<ProgrammerStore>((set, get) => ({
  fixtures: {},
  effects: [],

  receive: (s) => {
    const fixtures: Record<number, FixtureState> = {};
    for (const f of s.fixtures ?? []) fixtures[f.fixtureId] = { ...f, raw: f.raw ?? {} };
    set({ fixtures, effects: s.effects ?? [] });
  },
  sync: async () => get().receive(await ProgrammerService.GetState()),

  setLook: (look, ids) => {
    const target = ids ?? useConsole.getState().selected;
    if (target.length === 0) {
      useConsole.getState().notify("Select fixtures first");
      return;
    }
    // Optimistic: show the value at once; the backend event confirms.
    const fixtures = { ...get().fixtures };
    const caps = new Map(useConsole.getState().patch.map((p) => [p.id, p.caps ?? []]));
    for (const id of target) {
      const supported = restrictLook(look, caps.get(id) ?? []);
      if (Object.keys(supported).length === 0) continue;
      const cur = fixtures[id] ?? { fixtureId: id, look: {}, raw: {} };
      fixtures[id] = { ...cur, look: mergeLook(cur.look, supported) };
    }
    set({ fixtures });
    const key = `${target.join(",")}|${Object.keys(look).sort().join(",")}`;
    sendLook(key, { ids: target, look });
  },
  setChannel: (channel, value, ids) => {
    const target = ids ?? useConsole.getState().selected;
    if (target.length === 0) return;
    const fixtures = { ...get().fixtures };
    for (const id of target) {
      const cur = fixtures[id] ?? { fixtureId: id, look: {}, raw: {} };
      fixtures[id] = { ...cur, raw: { ...cur.raw, [channel]: value } };
    }
    set({ fixtures });
    sendChannel(`${target.join(",")}|${channel}`, { ids: target, channel, value });
  },
  setCellColor: (cells, hex, ids) => {
    const target = ids ?? useConsole.getState().selected;
    if (target.length === 0 || cells.length === 0) return;
    sendCellColor(`${target.join(",")}|${cells.join(",")}`, { ids: target, cells, hex });
  },
  aimAt: (point) => ProgrammerService.AimAt(null, point).catch(fail),
  aimAtPOI: (poiId) => ProgrammerService.AimAtPOI(null, poiId).catch(fail),
  highlight: () => ProgrammerService.Highlight(null).catch(fail),
  release: (ids) => ProgrammerService.Release(ids).catch(fail),
  clear: async () => {
    set({ fixtures: {}, effects: [] });
    await ProgrammerService.Clear().catch(fail);
  },
  startEffect: async (spec) => {
    try {
      return await ProgrammerService.StartEffect(spec);
    } catch (err) {
      fail(err);
      return undefined;
    }
  },
  stopEffect: (id) => ProgrammerService.StopEffect(id).catch(fail),
}));

/* ------------------------------------------------------------ capabilities */

export type Cap = "dimmer" | "color" | "pantilt" | "zoom" | "focus" | "iris" | "frost" | "strobe" | "gobo";

/** Normalises backend caps ("color:rgbw", "dimmer:virtual") to plain names. */
export function capSet(caps: string[]): Set<Cap> {
  return new Set(caps.map((c) => c.split(":")[0] as Cap));
}

const LOOK_CAP: Record<keyof Look, Cap> = {
  dimmer: "dimmer",
  color: "color",
  cct: "color",
  pan: "pantilt",
  tilt: "pantilt",
  target: "pantilt",
  zoom: "zoom",
  focus: "focus",
  iris: "iris",
  frost: "frost",
  strobe: "strobe",
  gobo: "gobo",
};

/** Keeps only the attributes a fixture supports (mirrors Profile.Restrict). */
export function restrictLook(look: Look, caps: string[]): Look {
  const have = capSet(caps);
  const out: Look = {};
  for (const [k, v] of Object.entries(look) as [keyof Look, unknown][]) {
    if (v != null && have.has(LOOK_CAP[k])) (out as Record<string, unknown>)[k] = v;
  }
  return out;
}

/**
 * Value of a look attribute shared by all given fixtures: the value, "mixed"
 * if they differ, or undefined if none has it in the programmer.
 */
export function commonAttr<K extends keyof Look>(
  fixtures: Record<number, FixtureState>,
  ids: number[],
  key: K,
): Look[K] | "mixed" | undefined {
  let found: Look[K] | undefined;
  let any = false;
  for (const id of ids) {
    const v = fixtures[id]?.look?.[key];
    if (v == null) continue;
    if (!any) {
      found = v;
      any = true;
    } else if (JSON.stringify(v) !== JSON.stringify(found)) return "mixed";
  }
  return found;
}
