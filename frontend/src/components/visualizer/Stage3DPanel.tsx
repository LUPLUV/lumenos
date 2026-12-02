import * as React from "react";
import {
  Crosshair,
  ExternalLink,
  Loader2,
  Magnet,
  MapPin,
  Monitor,
  Move,
  Move3d,
  PanelTopClose,
  Rotate3d,
  Tag,
  TriangleAlert,
} from "lucide-react";
import { Toggle } from "@/components/PanelControls";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { isStageWindow, useConsole } from "@/store/console";
import { previewStage, updateStage, useVisualizer, type CameraPreset } from "@/store/visualizer";

// three.js + R3F are ~1 MB: load them only when a 3D view is shown.
const Stage3DCanvas = React.lazy(() => import("./Stage3DCanvas"));

const CAMERAS: { preset: CameraPreset; label: string; key: string; title: string }[] = [
  { preset: "front", label: "Front", key: "1", title: "Front / FOH view" },
  { preset: "top", label: "Top", key: "2", title: "Top view (plan)" },
  { preset: "side", label: "Side", key: "3", title: "Side view (section)" },
  { preset: "reset", label: "Reset", key: "0", title: "Reset camera" },
];

/**
 * Toolbar + 3D viewport. `compact` is the preview beside the programmer.
 * While the 3D view is popped out into its own window, the main window shows
 * a placeholder instead of a second (GPU-hungry) canvas.
 */
export function Stage3DPanel({ compact = false, className }: { compact?: boolean; className?: string }) {
  const detached = useVisualizer((s) => s.detached) && !isStageWindow;
  return (
    <section
      className={cn(
        "flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-lg border border-border bg-panel",
        className,
      )}
    >
      <Toolbar compact={compact} detached={detached} />
      <div className="relative min-h-0 flex-1 bg-[#050608]">
        {detached ? <DetachedPlaceholder compact={compact} /> : <Viewport />}
        <EditBadge />
      </div>
      {!compact && !detached && <StatusLine />}
    </section>
  );
}

function DetachedPlaceholder({ compact }: { compact: boolean }) {
  const { popOut, dock } = useVisualizer();
  return (
    <div className="absolute inset-0 flex flex-col items-center justify-center gap-3 p-4 text-center text-muted-foreground">
      <Monitor className="size-8 opacity-50" />
      <div className="text-[12px]">The 3D stage is open in its own window.</div>
      <div className={cn("flex gap-2", compact && "flex-col")}>
        <Button size="sm" variant="secondary" onClick={() => void popOut()}>
          <ExternalLink /> Show window
        </Button>
        <Button size="sm" variant="outline" onClick={() => void dock()}>
          <PanelTopClose /> Dock here
        </Button>
      </div>
    </div>
  );
}

function Viewport() {
  return (
    <>
      <ViewportBoundary>
        <React.Suspense
          fallback={
            <div className="absolute inset-0 flex items-center justify-center gap-2 text-[11px] text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Loading 3D view…
            </div>
          }
        >
          <Stage3DCanvas />
        </React.Suspense>
      </ViewportBoundary>
    </>
  );
}

function Toolbar({ compact, detached }: { compact: boolean; detached: boolean }) {
  const v = useVisualizer();
  const selectedCount = useConsole((s) => s.selected.length);
  const windowButton = isStageWindow ? (
    <Button
      size="sm"
      variant="ghost"
      className="shrink-0"
      title="Close this window and show the 3D view in the console again"
      onClick={() => void v.dock()}
    >
      <PanelTopClose /> Dock
    </Button>
  ) : (
    !detached && (
      <Button
        size="sm"
        variant="ghost"
        className="shrink-0"
        title="Pop out into its own window (second monitor)"
        onClick={() => void v.popOut()}
      >
        <ExternalLink /> {!compact && "Pop out"}
      </Button>
    )
  );
  if (detached) {
    return (
      <div className="flex h-10 shrink-0 items-center gap-1 border-b border-border px-2">
        <span className="mr-2 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Stage 3D</span>
        <span className="text-[10px] text-muted-foreground">popped out</span>
      </div>
    );
  }
  return (
    <div className="flex h-10 shrink-0 items-center gap-1 overflow-x-auto border-b border-border px-2">
      <span className="mr-2 shrink-0 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
        Stage 3D
      </span>
      <Toggle
        on={v.aimMode}
        onClick={() => v.setAimMode(!v.aimMode)}
        title="Click in 3D to aim: click the stage to point the selected moving heads there (A)"
      >
        <Crosshair /> {!compact && "Aim"}
      </Toggle>
      <Toggle
        on={v.editing}
        onClick={() => v.setEditing(!v.editing)}
        title="Edit Rig / Move: drag the selected fixture (E)"
      >
        <Move3d /> {compact ? "Edit" : "Edit rig"}
      </Toggle>
      {v.editing && (
        <>
          <Toggle
            on={v.transformMode === "translate"}
            onClick={() => v.setTransformMode("translate")}
            title="Move (T)"
            disabled={selectedCount !== 1}
          >
            <Move /> {!compact && "Move"}
          </Toggle>
          <Toggle
            on={v.transformMode === "rotate"}
            onClick={() => v.setTransformMode("rotate")}
            title="Rotate (R)"
            disabled={selectedCount !== 1}
          >
            <Rotate3d /> {!compact && "Rotate"}
          </Toggle>
          <Toggle on={v.snap} onClick={() => v.setSnap(!v.snap)} title="Snap to 5 cm / 15°">
            <Magnet /> {!compact && "Snap"}
          </Toggle>
        </>
      )}
      <span className="mx-1 h-5 w-px shrink-0 bg-border" />
      <Toggle on={v.labels} onClick={() => v.setLabels(!v.labels)} title="Fixture numbers">
        <Tag /> {!compact && "Labels"}
      </Toggle>
      <Toggle
        on={v.showPOIs}
        onClick={() => v.setShowPOIs(!v.showPOIs)}
        title="Points of interest (click one to aim the selection)"
      >
        <MapPin /> {!compact && "POIs"}
      </Toggle>
      {compact && <HazeSlider className="ml-1 w-24" showValue={false} />}
      <div className="ml-auto" />
      {windowButton}
      <div className="flex shrink-0 items-center gap-0.5 rounded-md border border-border bg-background p-0.5">
        {CAMERAS.map((c) => (
          <button
            key={c.preset}
            title={`${c.title} (${c.key})`}
            onClick={() => v.requestCamera(c.preset)}
            className="h-6 cursor-pointer rounded-sm px-2 text-[10px] font-bold uppercase tracking-wider text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            {compact ? c.label[0] : c.label}
          </button>
        ))}
      </div>
    </div>
  );
}

/** Haze / beam visibility (0..100 %), persisted in the show on release. */
export function HazeSlider({ className, showValue = true }: { className?: string; showValue?: boolean }) {
  const haze = useConsole((s) => s.stage?.haze ?? 0);
  const disabled = useConsole((s) => !s.stage);
  return (
    <label className={cn("flex items-center gap-2", className)} title="Haze / beam visibility">
      <span className="shrink-0 text-[9px] uppercase tracking-wider text-muted-foreground">Haze</span>
      <input
        type="range"
        min={0}
        max={100}
        step={1}
        disabled={disabled}
        value={Math.round(haze * 100)}
        onChange={(e) => previewStage({ haze: Number(e.target.value) / 100 })}
        onPointerUp={(e) => void updateStage({ haze: Number((e.target as HTMLInputElement).value) / 100 })}
        onKeyUp={(e) => void updateStage({ haze: Number((e.target as HTMLInputElement).value) / 100 })}
        className="h-1 min-w-0 flex-1 cursor-pointer accent-primary"
      />
      {showValue && (
        <span className="w-8 shrink-0 text-right font-mono text-[10px] text-muted-foreground">
          {Math.round(haze * 100)}%
        </span>
      )}
    </label>
  );
}

function EditBadge() {
  const editing = useVisualizer((s) => s.editing);
  const aimMode = useVisualizer((s) => s.aimMode);
  const detached = useVisualizer((s) => s.detached) && !isStageWindow;
  const selected = useConsole((s) => s.selected.length);
  if (detached || (!editing && !aimMode)) return null;
  return (
    <div className="pointer-events-none absolute top-2 left-2 rounded-sm border border-primary/50 bg-background/80 px-2 py-0.5 text-[10px] font-bold uppercase tracking-widest text-primary">
      {aimMode
        ? `Aim · ${selected === 0 ? "select moving heads first" : "click the stage"}`
        : `Edit rig${selected !== 1 ? " · select one fixture" : ""}`}
    </div>
  );
}

function StatusLine() {
  const editing = useVisualizer((s) => s.editing);
  return (
    <div className="flex h-7 shrink-0 items-center gap-4 border-t border-border px-3 text-[10px] text-muted-foreground">
      <span className="truncate">
        {editing
          ? "Drag the gizmo to move / rotate · T move · R rotate · changes are saved on release · E leaves edit mode"
          : "Click a fixture to select · Shift/Ctrl+click to add · Click a POI to aim · A aim mode · E edit rig · Drag to orbit · Right-drag to pan · 1 Front · 2 Top · 3 Side · 0 Reset"}
      </span>
    </div>
  );
}

/** WebGL can be unavailable (drivers, remote sessions): fail softly. */
class ViewportBoundary extends React.Component<{ children: React.ReactNode }, { error: string | null }> {
  state = { error: null as string | null };
  static getDerivedStateFromError(err: unknown) {
    return { error: err instanceof Error ? err.message : String(err) };
  }
  render() {
    if (this.state.error) {
      return (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 p-6 text-center text-[12px] text-muted-foreground">
          <TriangleAlert className="size-6 text-warning" />
          <div>The 3D view could not start (WebGL unavailable?).</div>
          <div className="max-w-md font-mono text-[10px] opacity-70">{this.state.error}</div>
        </div>
      );
    }
    return this.props.children;
  }
}

/** Keyboard shortcuts of the full Stage 3D view. */
export function useStage3DShortcuts() {
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t?.closest("input, textarea, select, [contenteditable=true], [role=dialog]")) return;
      if (document.querySelector("[role=dialog]") || e.ctrlKey || e.metaKey || e.altKey) return;
      const v = useVisualizer.getState();
      const key = e.key.toLowerCase();
      if (key === "e") v.setEditing(!v.editing);
      else if (key === "a") v.setAimMode(!v.aimMode);
      else if (key === "t" || key === "g") v.setTransformMode("translate");
      else if (key === "r") v.setTransformMode("rotate");
      else if (key === "1") v.requestCamera("front");
      else if (key === "2") v.requestCamera("top");
      else if (key === "3") v.requestCamera("side");
      else if (key === "0") v.requestCamera("reset");
      else if (e.key === "Escape") useConsole.getState().select([]);
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}
