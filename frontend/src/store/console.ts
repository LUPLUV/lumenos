import { create } from "zustand";
import {
  EngineService,
  OutputService,
  PatchService,
  PresetService,
  ProgrammerService,
  ShowService,
  TempoService,
  type FixtureSummary,
  type Frame,
  type Group,
  type OutputStatus,
  type PatchEntry,
  type Preset,
  type ShowInfo,
  type Stage,
} from "@/lib/api";
import { createCoalescer } from "@/lib/coalesce";
import { writeLiveUniverse } from "@/lib/liveDmx";
import { errorMessage } from "@/lib/utils";

export type View = "program" | "timeline" | "stage3d" | "stage" | "patch" | "outputs";

/** This browser window is the detached 3D stage window. */
export const isStageWindow = new URLSearchParams(window.location.search).get("window") === "stage";

export interface Toast {
  id: number;
  kind: "info" | "success" | "error";
  message: string;
}

const chanKey = (universe: number, channel: number) => `${universe}:${channel}`;

// Coalesced senders: at most one backend call per control per animation frame.
const sendChannel = createCoalescer<number>((k, v) => {
  const [u, c] = k.split(":").map(Number);
  void EngineService.SetChannel(u, c, v);
});
const sendGrandMaster = createCoalescer<number>((_k, v) => {
  void EngineService.SetGrandMaster(v);
});

interface ConsoleState {
  // live engine feedback
  dmx: Record<number, Uint8Array>;
  fps: number;
  grandMaster: number;
  blackout: boolean;
  lastFrameAt: number;
  bpm: number;

  // show data
  show: ShowInfo | null;
  patch: PatchEntry[];
  definitions: FixtureSummary[];
  groups: Group[];
  presets: Preset[];
  /** Stage / room configuration for the 3D visualizer. */
  stage: Stage | null;
  outputs: OutputStatus[];

  // UI state
  view: View;
  /** Selected fixtures, shared with the backend and all windows. */
  selected: number[];
  channelFaders: Record<string, number>;
  toasts: Toast[];

  // actions
  applyFrame: (f: Frame) => void;
  setView: (v: View) => void;
  setOutputs: (o: OutputStatus[]) => void;
  setShow: (s: ShowInfo) => void;
  loadAll: () => Promise<void>;
  refreshPatch: () => Promise<void>;
  refreshDefinitions: () => Promise<void>;
  refreshShowData: () => Promise<void>;

  select: (ids: number[]) => void;
  toggleSelect: (id: number, additive: boolean) => void;
  /** Selection changed elsewhere (event from the backend). */
  receiveSelection: (ids: number[]) => void;

  getChannelFader: (universe: number, channel: number) => number | undefined;
  setChannelFader: (universe: number, channel: number, value: number) => void;
  releaseChannels: () => Promise<void>;
  syncChannelFaders: () => Promise<void>;

  setGrandMaster: (v: number) => void;
  setBlackout: (on: boolean) => Promise<void>;
  setBpm: (bpm: number) => Promise<void>;
  tap: () => Promise<void>;

  notify: (message: string, kind?: Toast["kind"]) => void;
  dismiss: (id: number) => void;
}

let toastSeq = 0;

export const useConsole = create<ConsoleState>((set, get) => ({
  dmx: {},
  fps: 0,
  grandMaster: 1,
  blackout: false,
  lastFrameAt: 0,
  bpm: 120,

  show: null,
  patch: [],
  definitions: [],
  groups: [],
  presets: [],
  stage: null,
  outputs: [],

  view: "program",
  selected: [],
  channelFaders: {},
  toasts: [],

  applyFrame: (f) => {
    const patch: Partial<ConsoleState> = {
      fps: f.fps,
      grandMaster: f.grandMaster,
      blackout: f.blackout,
      lastFrameAt: performance.now(),
    };
    if (f.universes && f.universes.length > 0) {
      const dmx = { ...get().dmx };
      for (const u of f.universes) {
        if (!u.values) continue;
        dmx[u.universe] = Uint8Array.from(u.values);
        writeLiveUniverse(u.universe, u.values);
      }
      patch.dmx = dmx;
    }
    set(patch);
  },

  setView: (view) => set({ view }),
  setOutputs: (outputs) => set({ outputs }),
  setShow: (show) => set({ show }),

  loadAll: async () => {
    try {
      const [show, status, tempo, selection] = await Promise.all([
        ShowService.GetInfo(),
        EngineService.GetStatus(),
        TempoService.GetTempo(),
        ProgrammerService.GetSelection(),
      ]);
      set({
        show,
        outputs: status.outputs ?? [],
        fps: status.stats.fps,
        grandMaster: status.stats.grandMaster,
        blackout: status.stats.blackout,
        bpm: tempo.bpm,
        selected: selection ?? [],
      });
      const universes = await Promise.all(
        Array.from({ length: show.universes }, (_, i) => EngineService.GetUniverse(i + 1).catch(() => null)),
      );
      const dmx: Record<number, Uint8Array> = {};
      universes.forEach((vals, i) => {
        if (!vals) return;
        dmx[i + 1] = Uint8Array.from(vals);
        writeLiveUniverse(i + 1, vals);
      });
      set({ dmx });
      await Promise.all([get().refreshDefinitions(), get().refreshShowData(), get().syncChannelFaders()]);
    } catch (err) {
      get().notify(`Backend not reachable: ${errorMessage(err)}`, "error");
    }
  },

  refreshPatch: async () => {
    const patch = ((await PatchService.GetPatch()) ?? []).map((p) => ({
      ...p,
      channels: p.channels ?? [],
      caps: p.caps ?? [],
    }));
    set({ patch });
  },

  refreshDefinitions: async () => {
    set({ definitions: (await PatchService.ListDefinitions()) ?? [] });
  },

  refreshShowData: async () => {
    const [groups, presets, stage] = await Promise.all([
      PatchService.ListGroups(),
      PresetService.ListPresets(),
      PatchService.GetStage(),
    ]);
    set({
      groups: (groups ?? []).map((g) => ({ ...g, fixtureIds: g.fixtureIds ?? [], tags: g.tags ?? [] })),
      presets: (presets ?? []).map((p) => ({ ...p, fixtures: p.fixtures ?? [], values: p.values ?? [] })),
      stage: { ...stage, trusses: stage.trusses ?? [], pois: stage.pois ?? [] },
    });
    await get().refreshPatch();
  },

  select: (ids) => {
    const unique = [...new Set(ids)];
    set({ selected: unique });
    ProgrammerService.SetSelection(unique).catch((err) => get().notify(errorMessage(err), "error"));
  },
  toggleSelect: (id, additive) => {
    const cur = get().selected;
    if (!additive) {
      get().select(cur.length === 1 && cur[0] === id ? [] : [id]);
      return;
    }
    get().select(cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]);
  },
  receiveSelection: (ids) => {
    const cur = get().selected;
    if (cur.length !== ids.length || cur.some((x, i) => x !== ids[i])) set({ selected: ids });
  },

  getChannelFader: (u, c) => get().channelFaders[chanKey(u, c)],
  setChannelFader: (u, c, value) => {
    set({ channelFaders: { ...get().channelFaders, [chanKey(u, c)]: value } });
    sendChannel(chanKey(u, c), value);
  },
  releaseChannels: async () => {
    set({ channelFaders: {} });
    await EngineService.ReleaseAllChannels();
  },
  syncChannelFaders: async () => {
    const chans = await EngineService.GetChannelFaders();
    const channelFaders: Record<string, number> = {};
    for (const c of chans ?? []) channelFaders[chanKey(c.universe, c.channel)] = c.value;
    set({ channelFaders });
  },

  setGrandMaster: (v) => {
    set({ grandMaster: v });
    sendGrandMaster("gm", v);
  },
  setBlackout: async (on) => {
    set({ blackout: on });
    await EngineService.SetBlackout(on);
  },
  setBpm: async (bpm) => {
    try {
      set({ bpm: (await TempoService.SetBPM(bpm)).bpm });
    } catch (err) {
      get().notify(errorMessage(err), "error");
    }
  },
  tap: async () => {
    set({ bpm: (await TempoService.Tap()).bpm });
  },

  notify: (message, kind = "info") => {
    const id = ++toastSeq;
    set({ toasts: [...get().toasts, { id, kind, message }] });
    setTimeout(() => get().dismiss(id), kind === "error" ? 7000 : 3500);
  },
  dismiss: (id) => set({ toasts: get().toasts.filter((t) => t.id !== id) }),
}));

/** Read one DMX output value (0..255) reactively. */
export function useDmx(universe: number, channel: number): number {
  return useConsole((s) => s.dmx[universe]?.[channel - 1] ?? 0);
}

/** Run an async action and report failures as toasts. */
export async function guarded<T>(fn: () => Promise<T>, success?: string): Promise<T | undefined> {
  try {
    const r = await fn();
    if (success) useConsole.getState().notify(success, "success");
    return r;
  } catch (err) {
    useConsole.getState().notify(errorMessage(err), "error");
    return undefined;
  }
}

/** Like guarded, but resolves to whether the action succeeded. */
export async function attempt(fn: () => Promise<unknown>, success?: string): Promise<boolean> {
  try {
    await fn();
    if (success) useConsole.getState().notify(success, "success");
    return true;
  } catch (err) {
    useConsole.getState().notify(errorMessage(err), "error");
    return false;
  }
}

export { OutputService, PatchService, ShowService, EngineService };
