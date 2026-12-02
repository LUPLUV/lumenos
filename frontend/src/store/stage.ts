import { create } from "zustand";
import type { LayoutUpdate, PatchEntry } from "@/lib/api";
import { normAngle, tidy, type Placed } from "@/lib/stage";
import { errorMessage } from "@/lib/utils";
import { PatchService, useConsole } from "@/store/console";

/** Screen = world * scale + offset (scale in px per metre). */
export interface Viewport {
  scale: number;
  ox: number;
  oy: number;
}

interface Step {
  label: string;
  before: LayoutUpdate[];
  after: LayoutUpdate[];
}

interface StageState {
  viewport: Viewport | null; // null until the canvas fits itself on first show
  snap: boolean;
  locked: boolean;
  past: Step[];
  future: Step[];
  /** Bumped to ask the canvas to zoom to fit (e.g. after "Place all"). */
  fitRequest: number;

  setViewport: (v: Viewport) => void;
  setSnap: (on: boolean) => void;
  setLocked: (on: boolean) => void;
  requestFit: () => void;

  /** Places/moves fixtures; one undo step. */
  place: (items: Placed[], label: string) => Promise<void>;
  /** Removes fixtures from the plot (they stay patched); one undo step. */
  unplace: (ids: number[]) => Promise<void>;
  undo: () => Promise<void>;
  redo: () => Promise<void>;
  clearHistory: () => void;
}

const HISTORY_LIMIT = 200;

function snapshot(patch: PatchEntry[], ids: number[]): LayoutUpdate[] {
  const byId = new Map(patch.map((p) => [p.id, p]));
  return ids.map((id) => {
    const l = byId.get(id)?.layout;
    return { id, layout: l ? { ...l } : null };
  });
}

/** Applies updates to the store immediately, then to the backend. */
async function apply(updates: LayoutUpdate[]): Promise<boolean> {
  const cs = useConsole.getState();
  const byId = new Map(updates.map((u) => [u.id, u.layout]));
  useConsole.setState({
    patch: cs.patch.map((p) => (byId.has(p.id) ? { ...p, layout: byId.get(p.id) ?? null } : p)),
  });
  try {
    await PatchService.SetFixtureLayout(updates);
    return true;
  } catch (err) {
    cs.notify(errorMessage(err), "error");
    void useConsole.getState().refreshPatch(); // roll back the optimistic update
    return false;
  }
}

export const useStage = create<StageState>((set, get) => {
  const commit = async (label: string, after: LayoutUpdate[]) => {
    if (after.length === 0) return;
    const before = snapshot(
      useConsole.getState().patch,
      after.map((u) => u.id),
    );
    if (JSON.stringify(before) === JSON.stringify(after)) return;
    if (await apply(after)) {
      set({ past: [...get().past, { label, before, after }].slice(-HISTORY_LIMIT), future: [] });
    }
  };

  return {
    viewport: null,
    snap: true,
    locked: false,
    past: [],
    future: [],
    fitRequest: 0,

    setViewport: (viewport) => set({ viewport }),
    setSnap: (snap) => set({ snap }),
    setLocked: (locked) => set({ locked }),
    requestFit: () => set({ fitRequest: get().fitRequest + 1 }),

    place: (items, label) =>
      commit(
        label,
        items.map((p) => ({ id: p.id, layout: { x: tidy(p.x), y: tidy(p.y), rotation: normAngle(p.rotation) } })),
      ),
    unplace: (ids) =>
      commit(
        ids.length === 1 ? "Remove from plot" : `Remove ${ids.length} from plot`,
        ids.map((id) => ({ id, layout: null })),
      ),

    undo: async () => {
      const step = get().past[get().past.length - 1];
      if (!step) return;
      if (await apply(step.before)) {
        set({ past: get().past.slice(0, -1), future: [...get().future, step] });
        useConsole.getState().notify(`Undo: ${step.label}`);
      } else {
        set({ past: [], future: [] }); // history no longer matches the show
      }
    },
    redo: async () => {
      const step = get().future[get().future.length - 1];
      if (!step) return;
      if (await apply(step.after)) {
        set({ future: get().future.slice(0, -1), past: [...get().past, step] });
        useConsole.getState().notify(`Redo: ${step.label}`);
      } else {
        set({ past: [], future: [] });
      }
    },
    clearHistory: () => set({ past: [], future: [] }),
  };
});

/** Placed fixtures as geometry items. */
export function placedOf(patch: PatchEntry[], ids?: Iterable<number>): Placed[] {
  const want = ids ? new Set(ids) : null;
  const out: Placed[] = [];
  for (const p of patch) {
    if (p.layout && (!want || want.has(p.id))) out.push({ id: p.id, ...p.layout });
  }
  return out;
}
