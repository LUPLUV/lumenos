import * as React from "react";
import {
  Box,
  CircleAlert,
  CircleCheck,
  ExternalLink,
  FilePlus,
  FolderOpen,
  Grid3x3,
  Info,
  ListMusic,
  MonitorCog,
  PanelTopClose,
  Power,
  Save,
  SaveAll,
  SlidersHorizontal,
  Sparkles,
  Theater,
  X,
} from "lucide-react";
import { AIAssistant } from "@/components/AIAssistant";
import { Button } from "@/components/ui/button";
import { UnsavedChangesDialog } from "@/components/UnsavedChangesDialog";
import { useEngineEvents } from "@/hooks/useEngineEvents";
import { useTimelineAudio } from "@/hooks/useTimelineAudio";
import { TempoService } from "@/lib/api";
import { cn } from "@/lib/utils";
import { ShowService, guarded, isStageWindow, useConsole, type View } from "@/store/console";
import { useProgrammer } from "@/store/programmer";
import { useStage } from "@/store/stage";
import { useTimeline } from "@/store/timeline";
import { useVisualizer } from "@/store/visualizer";
import { OutputsView } from "@/views/OutputsView";
import { PatchView } from "@/views/PatchView";
import { ProgrammerView } from "@/views/ProgrammerView";
import { Stage3DView } from "@/views/Stage3DView";
import { StageView } from "@/views/StageView";
import { TimelineView } from "@/views/TimelineView";

const NAV: { view: View; label: string; key: string; icon: React.ElementType }[] = [
  { view: "program", label: "Programmer", key: "F1", icon: SlidersHorizontal },
  { view: "timeline", label: "Timeline", key: "F2", icon: ListMusic },
  { view: "stage3d", label: "Stage 3D", key: "F3", icon: Box },
  { view: "stage", label: "Plot", key: "F4", icon: Theater },
  { view: "patch", label: "Patch", key: "F5", icon: Grid3x3 },
  { view: "outputs", label: "Outputs", key: "F6", icon: MonitorCog },
];

export default function App() {
  return isStageWindow ? <StageWindowApp /> : <ConsoleApp />;
}

/** The detached 3D stage window: the Stage 3D view on its own. */
function StageWindowApp() {
  useEngineEvents();
  const show = useConsole((s) => s.show);
  const dock = useVisualizer((s) => s.dock);
  React.useEffect(() => {
    document.title = `${show?.name ?? "LumenOS"} — Stage 3D`;
  }, [show?.name]);
  return (
    <div className="flex h-full flex-col">
      <header className="drag-region flex h-9 shrink-0 items-center gap-3 border-b border-border bg-panel pr-2 pl-20 md:pl-3">
        <Logo />
        <span className="text-[11px] text-muted-foreground">
          <span className="font-semibold text-foreground">{show?.name ?? "—"}</span> · Stage 3D
        </span>
        <Button size="sm" variant="ghost" className="no-drag ml-auto" onClick={() => void dock()}>
          <PanelTopClose /> Dock into console
        </Button>
      </header>
      <main className="min-h-0 flex-1">
        <Stage3DView />
      </main>
      <Toasts />
    </div>
  );
}

function ConsoleApp() {
  useEngineEvents();
  const activeTimeline = useTimeline((s) => s.timelines.find((t) => t.id === s.transport.timelineId));
  useTimelineAudio(activeTimeline);
  const view = useConsole((s) => s.view);
  const setView = useConsole((s) => s.setView);
  const [aiOpen, setAiOpen] = React.useState(false);
  const fileActions = useFileActions();

  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      const nav = NAV.find((n) => n.key === e.key);
      if (nav) setView(nav.view);
      else if (mod && e.key.toLowerCase() === "s") fileActions[e.shiftKey ? "saveAs" : "save"]();
      else if (mod && e.key.toLowerCase() === "o") fileActions.open();
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [setView, fileActions]);

  return (
    <div className="flex h-full flex-col">
      <TopBar fileActions={fileActions} aiOpen={aiOpen} onToggleAI={() => setAiOpen(!aiOpen)} />
      <main className="min-h-0 flex-1">
        {view === "program" && <ProgrammerView />}
        {view === "timeline" && <TimelineView />}
        {view === "stage3d" && <Stage3DView />}
        {view === "stage" && <StageView />}
        {view === "patch" && <PatchView />}
        {view === "outputs" && <OutputsView />}
      </main>
      <StatusBar />
      <AIAssistant open={aiOpen} onClose={() => setAiOpen(false)} />
      <Toasts />
      <UnsavedChangesDialog />
    </div>
  );
}

type FileActions = ReturnType<typeof useFileActions>;

/** A different show: drop layout undo history and reset the stage views. */
function resetStage() {
  useStage.getState().clearHistory();
  useStage.setState({ viewport: null });
  useVisualizer.getState().setEditing(false);
  useVisualizer.getState().requestCamera("reset");
  void useProgrammer.getState().sync();
}

function useFileActions() {
  return React.useMemo(() => {
    const notify = (m: string) => useConsole.getState().notify(m, "success");
    return {
      newShow: () => {
        const show = useConsole.getState().show;
        if (show?.dirty && !window.confirm("Discard unsaved changes?")) return;
        void guarded(() => ShowService.NewShow()).then((r) => {
          if (!r) return;
          resetStage();
          notify("New show");
        });
      },
      open: () => {
        const show = useConsole.getState().show;
        if (show?.dirty && !window.confirm("Discard unsaved changes?")) return;
        void guarded(() => ShowService.OpenShow()).then((r) => {
          if (!r) return;
          resetStage();
          notify(`Opened ${r.name}`);
        });
      },
      save: () => void guarded(() => ShowService.SaveShow()).then((r) => r && notify(`Saved ${r.path}`)),
      saveAs: () => void guarded(() => ShowService.SaveShowAs()).then((r) => r && notify(`Saved ${r.path}`)),
    };
  }, []);
}

function Logo() {
  return (
    <div className="flex items-center gap-1.5">
      <div className="size-3 rounded-full bg-primary shadow-[0_0_12px_var(--primary)]" />
      <span className="text-[13px] font-black tracking-[0.2em]">
        LUMEN<span className="text-primary">OS</span>
      </span>
    </div>
  );
}

function TopBar({
  fileActions,
  aiOpen,
  onToggleAI,
}: {
  fileActions: FileActions;
  aiOpen: boolean;
  onToggleAI: () => void;
}) {
  const view = useConsole((s) => s.view);
  const setView = useConsole((s) => s.setView);
  const show = useConsole((s) => s.show);
  const detached = useVisualizer((s) => s.detached);
  const { popOut, dock } = useVisualizer();

  return (
    <header className="drag-region flex h-11 shrink-0 items-center gap-2 border-b border-border bg-panel px-3">
      <div className="pr-1">
        <Logo />
      </div>

      <nav className="no-drag flex gap-0.5 rounded-md border border-border bg-background p-0.5">
        {NAV.map(({ view: v, label, key, icon: Icon }) => (
          <button
            key={v}
            onClick={() => setView(v)}
            title={`${label} (${key})`}
            className={cn(
              "flex h-7 cursor-pointer items-center gap-1.5 rounded-sm px-2.5 text-[11px] font-bold uppercase tracking-wider transition-colors",
              view === v ? "bg-accent text-primary" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Icon className="size-3.5" />
            <span className="hidden xl:inline">{label}</span>
          </button>
        ))}
      </nav>

      <div className="no-drag flex items-center gap-0.5">
        <Button size="icon-sm" variant="ghost" title="New show" onClick={fileActions.newShow}>
          <FilePlus />
        </Button>
        <Button size="icon-sm" variant="ghost" title="Open show… (Ctrl+O)" onClick={fileActions.open}>
          <FolderOpen />
        </Button>
        <Button size="icon-sm" variant="ghost" title="Save (Ctrl+S)" onClick={fileActions.save}>
          <Save />
        </Button>
        <Button size="icon-sm" variant="ghost" title="Save as… (Ctrl+Shift+S)" onClick={fileActions.saveAs}>
          <SaveAll />
        </Button>
      </div>
      <div className="min-w-0 max-w-[200px] truncate text-[12px]" title={show?.path || "not saved yet"}>
        <span className="font-semibold">{show?.name ?? "—"}</span>
        {show?.dirty && (
          <span className="ml-1.5 text-primary" title="Unsaved changes">
            ●
          </span>
        )}
      </div>

      <div className="no-drag ml-auto flex items-center gap-2">
        <BpmControl />
        <MasterControl />
        <BlackoutButton />
        <Button
          size="sm"
          variant={detached ? "secondary" : "ghost"}
          className={cn(detached && "text-primary")}
          title={detached ? "Dock the 3D view back into the console" : "Pop out the 3D view into its own window"}
          onClick={() => void (detached ? dock() : popOut())}
        >
          {detached ? <PanelTopClose /> : <ExternalLink />}
          <span className="hidden 2xl:inline">{detached ? "Dock 3D" : "Pop out 3D"}</span>
        </Button>
        <Button
          size="sm"
          variant={aiOpen ? "secondary" : "ghost"}
          className={cn(aiOpen && "text-primary")}
          title="AI Assistant"
          onClick={onToggleAI}
        >
          <Sparkles /> <span className="hidden 2xl:inline">AI</span>
        </Button>
      </div>
    </header>
  );
}

/** Global BPM: click to type, TAP to tap; the LED blinks on the beat. */
function BpmControl() {
  const bpm = useConsole((s) => s.bpm);
  const setBpm = useConsole((s) => s.setBpm);
  const tap = useConsole((s) => s.tap);
  const [editing, setEditing] = React.useState(false);
  const [text, setText] = React.useState("");
  const led = React.useRef<HTMLSpanElement>(null);

  // Beat LED: phase from the backend's effect clock, extrapolated locally.
  React.useEffect(() => {
    let anchorBeat = 0;
    let anchorAt = performance.now();
    let raf = 0;
    let alive = true;
    void TempoService.Beat().then((b) => {
      anchorBeat = b;
      anchorAt = performance.now();
    });
    const tick = () => {
      if (!alive) return;
      const beat = anchorBeat + ((performance.now() - anchorAt) / 60000) * bpm;
      if (led.current) led.current.style.opacity = beat % 1 < 0.15 ? "1" : "0.15";
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => {
      alive = false;
      cancelAnimationFrame(raf);
    };
  }, [bpm]);

  return (
    <div className="flex h-7 items-center gap-1 rounded-md border border-border bg-background pr-0.5 pl-2">
      <span ref={led} className="size-1.5 rounded-full bg-primary shadow-[0_0_6px_var(--primary)]" />
      {editing ? (
        <input
          autoFocus
          value={text}
          onChange={(e) => setText(e.target.value)}
          onBlur={() => {
            setEditing(false);
            const v = Number(text.replace(",", "."));
            if (Number.isFinite(v) && v !== bpm) void setBpm(v);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter") (e.target as HTMLInputElement).blur();
            if (e.key === "Escape") setEditing(false);
          }}
          className="w-12 bg-transparent font-mono text-[12px] outline-none"
        />
      ) : (
        <button
          className="w-12 cursor-text text-left font-mono text-[12px]"
          title="Global tempo for live effects (click to type)"
          onClick={() => {
            setText(String(bpm));
            setEditing(true);
          }}
        >
          {bpm.toFixed(bpm % 1 ? 1 : 0)}
        </button>
      )}
      <span className="text-[9px] text-muted-foreground">BPM</span>
      <button
        onClick={() => void tap()}
        title="Tap tempo"
        className="ml-1 h-5 cursor-pointer rounded-sm border border-border bg-secondary px-1.5 text-[9px] font-black tracking-widest hover:bg-accent active:bg-primary active:text-primary-foreground"
      >
        TAP
      </button>
    </div>
  );
}

function MasterControl() {
  const gm = useConsole((s) => s.grandMaster);
  const setGM = useConsole((s) => s.setGrandMaster);
  return (
    <label
      className="flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2"
      title="Grand master"
    >
      <span className="text-[9px] font-bold tracking-widest text-muted-foreground">GM</span>
      <input
        type="range"
        min={0}
        max={100}
        value={Math.round(gm * 100)}
        onChange={(e) => setGM(Number(e.target.value) / 100)}
        onDoubleClick={() => setGM(gm < 1 ? 1 : 0)}
        className="h-1 w-20 cursor-pointer accent-primary"
      />
      <span className={cn("w-8 text-right font-mono text-[11px]", gm < 1 ? "text-warning" : "text-success")}>
        {gm >= 1 ? "FL" : Math.round(gm * 100)}
      </span>
    </label>
  );
}

function BlackoutButton() {
  const blackout = useConsole((s) => s.blackout);
  const setBlackout = useConsole((s) => s.setBlackout);
  return (
    <button
      onClick={() => void setBlackout(!blackout)}
      title="Blackout"
      className={cn(
        "flex h-7 cursor-pointer items-center gap-1 rounded-md border-2 px-2 text-[10px] font-black tracking-widest transition-colors",
        blackout
          ? "animate-pulse border-destructive bg-destructive text-white shadow-[0_0_16px_rgba(255,77,79,0.45)]"
          : "border-destructive/60 bg-destructive/10 text-destructive hover:bg-destructive/20",
      )}
    >
      <Power className="size-3.5" /> BO
    </button>
  );
}

function Indicator({ label, value, tone }: { label: string; value: string; tone: "ok" | "warn" }) {
  return (
    <span className="flex items-center gap-1">
      <span className="text-muted-foreground/70">{label}</span>
      <span className={tone === "ok" ? "text-success" : "text-warning"}>{value}</span>
    </span>
  );
}

function StatusBar() {
  const outputs = useConsole((s) => s.outputs);
  const show = useConsole((s) => s.show);
  const fps = useConsole((s) => s.fps);
  const selected = useConsole((s) => s.selected.length);
  const lastFrameAt = useConsole((s) => s.lastFrameAt);
  const [now, setNow] = React.useState(performance.now());
  React.useEffect(() => {
    const t = setInterval(() => setNow(performance.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const linked = lastFrameAt > 0 && now - lastFrameAt < 2500;

  return (
    <footer className="flex h-6 shrink-0 items-center gap-4 border-t border-border bg-panel px-3 font-mono text-[10px] text-muted-foreground">
      <span className="flex items-center gap-1.5">
        <span className={cn("size-1.5 rounded-full", linked ? "bg-success" : "bg-destructive")} />
        engine {linked ? "linked" : "no feedback"}
      </span>
      <Indicator label="DMX" value={`${fps.toFixed(0)} fps`} tone={fps >= 40 ? "ok" : "warn"} />
      <span>{show?.fixtureCount ?? 0} fixtures</span>
      <span>{selected} selected</span>
      <span>{show?.universes ?? 0} universes</span>
      <span className="flex items-center gap-3">
        {outputs.map((o) => (
          <span key={o.config.id} className="flex items-center gap-1">
            <span
              className={cn(
                "size-1.5 rounded-full",
                o.status.state === "running"
                  ? "bg-success"
                  : o.status.state === "error"
                    ? "bg-destructive"
                    : o.status.state === "connecting"
                      ? "bg-warning"
                      : "bg-muted-foreground/40",
              )}
            />
            {o.config.name}
            {o.status.state === "running" && ` ${o.status.fps.toFixed(0)}fps`}
          </span>
        ))}
      </span>
      <span className="ml-auto truncate">{show?.path || "unsaved show"}</span>
    </footer>
  );
}

function Toasts() {
  const toasts = useConsole((s) => s.toasts);
  const dismiss = useConsole((s) => s.dismiss);
  return (
    <div className="pointer-events-none fixed right-3 bottom-9 z-[60] flex w-[360px] flex-col gap-2">
      {toasts.map((t) => {
        const Icon = t.kind === "error" ? CircleAlert : t.kind === "success" ? CircleCheck : Info;
        return (
          <div
            key={t.id}
            className={cn(
              "pointer-events-auto flex items-start gap-2 rounded-md border bg-popover px-3 py-2 text-[12px] shadow-xl",
              t.kind === "error" && "border-destructive/50",
              t.kind === "success" && "border-success/40",
            )}
          >
            <Icon
              className={cn(
                "mt-px size-4 shrink-0",
                t.kind === "error" ? "text-destructive" : t.kind === "success" ? "text-success" : "text-info",
              )}
            />
            <span className="min-w-0 flex-1 break-words whitespace-pre-line">{t.message}</span>
            <button
              className="cursor-pointer text-muted-foreground hover:text-foreground"
              onClick={() => dismiss(t.id)}
            >
              <X className="size-3.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
}
