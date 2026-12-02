import { create } from "zustand";
import {
  PatchService,
  RiggingType,
  WindowService,
  type PatchEntry,
  type Stage,
  type TransformUpdate,
  type Vec3,
} from "@/lib/api";
import { tidy } from "@/lib/stage";
import { errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";

export type CameraPreset = "front" | "top" | "side" | "reset";
export type TransformMode = "translate" | "rotate";

interface VisualizerState {
  /** Edit Rig / Move: TransformControls on the selected fixture. */
  editing: boolean;
  transformMode: TransformMode;
  /** Snap moves to 5 cm and rotations to 15°. */
  snap: boolean;
  /** Fixture numbers floating above the fixtures. */
  labels: boolean;
  /** Live programmer: 3D view beside the faders. */
  split: boolean;
  /** Last camera preset request; `seq` changes on every request. */
  camera: { preset: CameraPreset; seq: number };
  /** The 3D view lives in its own window (main window hides its canvas). */
  detached: boolean;
  /** "Click in 3D to aim": clicks on the stage aim the selected heads. */
  aimMode: boolean;
  /** Show points of interest in the 3D view. */
  showPOIs: boolean;
  /** Programmer: show the embedded 3D preview. */
  showPreview: boolean;

  setEditing: (on: boolean) => void;
  setTransformMode: (m: TransformMode) => void;
  setSnap: (on: boolean) => void;
  setLabels: (on: boolean) => void;
  setSplit: (on: boolean) => void;
  requestCamera: (preset: CameraPreset) => void;
  setDetached: (on: boolean) => void;
  popOut: () => Promise<void>;
  dock: () => Promise<void>;
  setAimMode: (on: boolean) => void;
  setShowPOIs: (on: boolean) => void;
  setShowPreview: (on: boolean) => void;
}

const SPLIT_KEY = "lumenos.live.split3d";

function loadSplit(): boolean {
  try {
    return localStorage.getItem(SPLIT_KEY) === "1";
  } catch {
    return false;
  }
}

export const useVisualizer = create<VisualizerState>((set, get) => ({
  editing: false,
  transformMode: "translate",
  snap: true,
  labels: true,
  split: loadSplit(),
  camera: { preset: "reset", seq: 0 },
  detached: false,
  aimMode: false,
  showPOIs: true,
  showPreview: true,

  setEditing: (editing) => set({ editing, aimMode: editing ? false : get().aimMode }),
  setTransformMode: (transformMode) => set({ transformMode }),
  setSnap: (snap) => set({ snap }),
  setLabels: (labels) => set({ labels }),
  setSplit: (split) => {
    try {
      localStorage.setItem(SPLIT_KEY, split ? "1" : "0");
    } catch {
      /* per-viewer convenience only */
    }
    set({ split });
  },
  requestCamera: (preset) => set({ camera: { preset, seq: get().camera.seq + 1 } }),
  setDetached: (detached) => set({ detached }),
  popOut: async () => {
    try {
      set({ detached: (await WindowService.OpenStageWindow()).open });
    } catch (err) {
      useConsole.getState().notify(errorMessage(err), "error");
    }
  },
  dock: async () => {
    await WindowService.CloseStageWindow();
  },
  setAimMode: (aimMode) => set({ aimMode, editing: aimMode ? false : get().editing }),
  setShowPOIs: (showPOIs) => set({ showPOIs }),
  setShowPreview: (showPreview) => set({ showPreview }),
}));

/* ------------------------------------------------------------ transforms */

export interface Transform {
  position: Vec3;
  rotation: Vec3;
  riggingType: RiggingType;
}

export function transformOf(p: PatchEntry): Transform {
  return {
    position: { ...p.position },
    rotation: { ...p.rotation },
    riggingType: p.riggingType ?? RiggingType.$zero,
  };
}

const tidyVec = (v: Vec3): Vec3 => ({ x: tidy(v.x), y: tidy(v.y), z: tidy(v.z) });

/**
 * Stores 3D transforms: optimistic update of the patch in the store, then the
 * backend. On failure the patch is reloaded and false is returned so callers
 * can reset objects they moved directly.
 */
export async function saveTransforms(updates: { id: number; transform: Transform }[]): Promise<boolean> {
  if (updates.length === 0) return true;
  const payload: TransformUpdate[] = updates.map(({ id, transform: t }) => ({
    id,
    position: tidyVec(t.position),
    rotation: tidyVec(t.rotation),
    riggingType: t.riggingType,
  }));
  const byId = new Map(payload.map((u) => [u.id, u]));
  const cs = useConsole.getState();
  useConsole.setState({
    patch: cs.patch.map((p) => {
      const u = byId.get(p.id);
      return u ? { ...p, position: u.position, rotation: u.rotation, riggingType: u.riggingType } : p;
    }),
  });
  try {
    await PatchService.SetFixtureTransform(payload);
    return true;
  } catch (err) {
    cs.notify(errorMessage(err), "error");
    void useConsole.getState().refreshPatch();
    return false;
  }
}

/* ----------------------------------------------------------------- stage */

/**
 * Changes the stage in the store only (e.g. while a slider is dragged). The
 * 3D scene picks it up on its next frame; call updateStage to persist.
 */
export function previewStage(patch: Partial<Stage>) {
  const cur = useConsole.getState().stage;
  if (cur) useConsole.setState({ stage: { ...cur, ...patch } });
}

/** Updates the stage optimistically and persists it in the show. */
export async function updateStage(patch: Partial<Stage>): Promise<void> {
  const cur = useConsole.getState().stage;
  if (!cur) return;
  const next: Stage = { ...cur, ...patch };
  useConsole.setState({ stage: next });
  try {
    const stored = await PatchService.SetStage(next);
    useConsole.setState({ stage: { ...stored, trusses: stored.trusses ?? [] } });
  } catch (err) {
    useConsole.getState().notify(errorMessage(err), "error");
    void useConsole.getState().refreshShowData();
  }
}
