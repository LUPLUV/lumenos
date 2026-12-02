import { create } from "zustand";
import { TimelineService, type Clip, type Timeline, type TimelineInfo, type Transport } from "@/lib/api";
import { createCoalescer } from "@/lib/coalesce";
import { errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";

const fail = (err: unknown) => useConsole.getState().notify(errorMessage(err), "error");

const sendSeek = createCoalescer<number>((_k, ms) => {
  TimelineService.Seek(ms)
    .then((t) => useTimeline.getState().receiveTransport(t))
    .catch(fail);
});

export interface ClipRef {
  trackId: number;
  clipId: number;
}

interface TimelineStore {
  timelines: TimelineInfo[];
  transport: Transport;
  /** performance.now() when `transport` was received (for extrapolation). */
  receivedAt: number;
  selectedClip: ClipRef | null;
  /** Zoom: pixels per second. */
  pxPerSec: number;
  /** Snap clip edits to beats. */
  snap: boolean;
  /** A drag is in progress: don't let backend refreshes overwrite it. */
  dragging: boolean;

  refresh: () => Promise<void>;
  receiveTransport: (t: Transport) => void;
  current: () => TimelineInfo | undefined;
  /** Extrapolated playhead position in ms. */
  position: () => number;

  select: (id: number) => Promise<void>;
  create: (name?: string) => Promise<void>;
  remove: (id: number) => Promise<void>;
  /** Edits the current timeline locally and saves it (debounced). */
  edit: (fn: (t: Timeline) => Timeline, opts?: { immediate?: boolean }) => void;
  setBpm: (bpm: number) => Promise<void>;
  selectClip: (ref: ClipRef | null) => void;
  setZoom: (pxPerSec: number) => void;
  setSnap: (on: boolean) => void;
  setDragging: (on: boolean) => void;

  play: () => Promise<void>;
  pause: () => Promise<void>;
  stop: () => Promise<void>;
  seek: (ms: number) => void;
}

const emptyTransport: Transport = {
  timelineId: 0,
  playing: false,
  active: false,
  positionMs: 0,
  durationMs: 0,
  bpm: 120,
  loop: false,
};

let saveTimer: ReturnType<typeof setTimeout> | null = null;
let pending: Timeline | null = null;

function normalise(t: TimelineInfo): TimelineInfo {
  return {
    ...t,
    sections: t.sections ?? [],
    problems: t.problems ?? [],
    tracks: (t.tracks ?? []).map((tr) => ({ ...tr, clips: tr.clips ?? [] })),
  };
}

export const useTimeline = create<TimelineStore>((set, get) => {
  const flush = async () => {
    saveTimer = null;
    const t = pending;
    pending = null;
    if (!t) return;
    try {
      const saved = await TimelineService.SaveTimeline(t);
      // Keep local edits made while saving; adopt server-assigned IDs.
      if (!pending) {
        set({
          timelines: get().timelines.map((x) => (x.id === saved.id ? normalise({ ...x, ...saved }) : x)),
        });
      }
    } catch (err) {
      fail(err);
      void get().refresh();
    }
  };

  return {
    timelines: [],
    transport: emptyTransport,
    receivedAt: performance.now(),
    selectedClip: null,
    pxPerSec: 60,
    snap: true,
    dragging: false,

    refresh: async () => {
      if (get().dragging || pending) return;
      const [list, transport] = await Promise.all([TimelineService.ListTimelines(), TimelineService.GetTransport()]);
      set({ timelines: (list ?? []).map(normalise) });
      get().receiveTransport(transport);
    },
    receiveTransport: (transport) => set({ transport, receivedAt: performance.now() }),
    current: () => get().timelines.find((t) => t.id === get().transport.timelineId),
    position: () => {
      const { transport, receivedAt } = get();
      if (!transport.playing) return transport.positionMs;
      const pos = transport.positionMs + (performance.now() - receivedAt);
      if (transport.loop && transport.durationMs > 0) return pos % transport.durationMs;
      return Math.min(pos, transport.durationMs);
    },

    select: async (id) => {
      try {
        get().receiveTransport(await TimelineService.Select(id));
        set({ selectedClip: null });
      } catch (err) {
        fail(err);
      }
    },
    create: async (name) => {
      try {
        await TimelineService.CreateTimeline(name ?? "");
        await get().refresh();
      } catch (err) {
        fail(err);
      }
    },
    remove: async (id) => {
      try {
        await TimelineService.DeleteTimeline(id);
        set({ selectedClip: null });
        await get().refresh();
      } catch (err) {
        fail(err);
      }
    },
    edit: (fn, opts) => {
      const cur = get().current();
      if (!cur) return;
      const { problems, ...plain } = cur;
      const next = fn(structuredClone(plain));
      set({ timelines: get().timelines.map((t) => (t.id === next.id ? normalise({ ...next, problems }) : t)) });
      pending = next;
      if (saveTimer) clearTimeout(saveTimer);
      saveTimer = setTimeout(() => void flush(), opts?.immediate ? 0 : 250);
    },
    setBpm: async (bpm) => {
      const cur = get().current();
      if (!cur) return;
      try {
        await TimelineService.SetBPM(cur.id, bpm);
        await get().refresh();
      } catch (err) {
        fail(err);
      }
    },
    selectClip: (selectedClip) => set({ selectedClip }),
    setZoom: (pxPerSec) => set({ pxPerSec: Math.max(5, Math.min(600, pxPerSec)) }),
    setSnap: (snap) => set({ snap }),
    setDragging: (dragging) => set({ dragging }),

    play: async () => {
      try {
        get().receiveTransport(await TimelineService.Play());
      } catch (err) {
        fail(err);
      }
    },
    pause: async () => get().receiveTransport(await TimelineService.Pause()),
    stop: async () => get().receiveTransport(await TimelineService.Stop()),
    seek: (ms) => {
      // Move the playhead at once; the backend renders the new position.
      set({ transport: { ...get().transport, positionMs: ms, active: true }, receivedAt: performance.now() });
      sendSeek("seek", ms);
    },
  };
});

/** Finds a clip in a timeline. */
export function findClip(t: Timeline | undefined, ref: ClipRef | null): Clip | undefined {
  if (!t || !ref) return undefined;
  return t.tracks?.find((tr) => tr.id === ref.trackId)?.clips?.find((c) => c.id === ref.clipId);
}

/** Milliseconds per beat. */
export const beatMs = (bpm: number) => 60000 / bpm;

/** Formats ms as m:ss.cc. */
export function formatTime(ms: number): string {
  const s = Math.max(0, ms) / 1000;
  const m = Math.floor(s / 60);
  return `${m}:${(s - m * 60).toFixed(2).padStart(5, "0")}`;
}

/** Formats ms as bar.beat (4/4), 1-based. */
export function formatBeat(ms: number, bpm: number): string {
  const beats = Math.max(0, ms) / beatMs(bpm);
  return `${Math.floor(beats / 4) + 1}.${(Math.floor(beats) % 4) + 1}`;
}
