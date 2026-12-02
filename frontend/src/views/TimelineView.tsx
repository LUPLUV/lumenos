import * as React from "react";
import {
  Clapperboard,
  FileAudio,
  Flag,
  Magnet,
  Pause,
  Play,
  Plus,
  Repeat,
  SkipBack,
  Square,
  Trash2,
  TriangleAlert,
  Volume2,
  VolumeX,
  Waves,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { Toggle } from "@/components/PanelControls";
import { EffectEditor, defaultEffect } from "@/components/programmer/FXGenerator";
import { AttrSlider, Chip } from "@/components/programmer/controls";
import { Stage3DPanel } from "@/components/visualizer/Stage3DPanel";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  loadAudioAsset,
  unlockTimelineAudio,
  useAudioPeaks,
  useTimelineAudioStore,
} from "@/hooks/useTimelineAudio";
import { TimelineService, TrackKind, type Clip, type FixtureSet, type Timeline, type Track } from "@/lib/api";
import { cctToHex, groupColor } from "@/lib/colors";
import { cn, errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";
import { beatMs, findClip, formatBeat, formatTime, useTimeline, type ClipRef } from "@/store/timeline";

const RULER_H = 30;
const SECTION_H = 20;
const TRACK_H = 56;
const HEADER_W = 168;
const EDGE_PX = 6;

const TRACK_STYLE: Record<string, { icon: React.ElementType; color: string }> = {
  [TrackKind.TrackAudio]: { icon: FileAudio, color: "#22c55e" },
  [TrackKind.TrackCues]: { icon: Clapperboard, color: "#ffb020" },
  [TrackKind.TrackFX]: { icon: Waves, color: "#3ab8ff" },
  [TrackKind.TrackMaster]: { icon: Volume2, color: "#9aa4b2" },
};

const TRACK_DEFAULTS: Record<string, string> = {
  [TrackKind.TrackAudio]: "Audio",
  [TrackKind.TrackCues]: "Scenes / Cues",
  [TrackKind.TrackFX]: "FX / Chases",
  [TrackKind.TrackMaster]: "Master",
};

export function TimelineView() {
  const timelines = useTimeline((s) => s.timelines);
  const transport = useTimeline((s) => s.transport);
  const create = useTimeline((s) => s.create);
  const current = timelines.find((t) => t.id === transport.timelineId);
  useTimelineShortcuts();

  if (!current) {
    return (
      <div className="flex h-full items-center justify-center p-3">
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border px-16 py-12 text-muted-foreground">
          <Clapperboard className="size-8 opacity-50" />
          <div>No timeline yet. A timeline holds cues, effects and master fades for a song.</div>
          <Button variant="outline" onClick={() => void create("Song 1")}>
            <Plus /> New timeline
          </Button>
        </div>
      </div>
    );
  }
  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-3">
      <TimelineHeader timeline={current} />
      <div className="flex min-h-0 flex-1 gap-3">
        <Editor timeline={current} />
        <aside className="flex w-[320px] shrink-0 flex-col gap-3">
          <ClipInspector timeline={current} />
          <Stage3DPanel compact className="min-h-[220px]" />
        </aside>
      </div>
    </div>
  );
}

/* ---------------------------------------------------------------- header */

function TimelineHeader({ timeline }: { timeline: Timeline & { problems?: string[] | null } }) {
  const t = useTimeline();
  const audioMuted = useTimelineAudioStore((s) => s.muted);
  const toggleAudioMute = useTimelineAudioStore((s) => s.toggleMute);
  const [bpmText, setBpmText] = React.useState(String(timeline.bpm));
  React.useEffect(() => setBpmText(String(timeline.bpm)), [timeline.bpm]);
  const problems = timeline.problems ?? [];
  const audioClipCount = (timeline.tracks ?? [])
    .filter((tr) => tr.kind === TrackKind.TrackAudio)
    .reduce((n, tr) => n + (tr.clips ?? []).length, 0);
  const audioName = timeline.audioPath ? timeline.audioPath.split(/[\\/]/).pop() : "";
  const hasAudio = audioClipCount > 0 || Boolean(audioName);

  const addSection = () => {
    const name = window.prompt("Section name", `Section ${(timeline.sections?.length ?? 0) + 1}`);
    if (!name) return;
    const start = snapMs(t.position(), timeline.bpm, true);
    t.edit((tl) => ({
      ...tl,
      sections: [...(tl.sections ?? []), { name, startMs: start, durationMs: Math.round(16 * beatMs(tl.bpm)) }].sort(
        (a, b) => a.startMs - b.startMs,
      ),
    }));
  };

  return (
    <section className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-panel px-2 py-1.5">
      <Select value={String(timeline.id)} onValueChange={(v) => void t.select(Number(v))}>
        <SelectTrigger className="h-7 w-44">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {t.timelines.map((x) => (
            <SelectItem key={x.id} value={String(x.id)}>
              {x.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Button size="icon-sm" variant="ghost" title="New timeline" onClick={() => void t.create()}>
        <Plus />
      </Button>
      <Button
        size="icon-sm"
        variant="ghost"
        title="Rename"
        onClick={() => {
          const name = window.prompt("Timeline name", timeline.name);
          if (name) t.edit((tl) => ({ ...tl, name }));
        }}
      >
        <span className="text-[11px] font-bold">Aa</span>
      </Button>
      <Button
        size="icon-sm"
        variant="ghost"
        title="Delete timeline"
        onClick={() => window.confirm(`Delete timeline “${timeline.name}”?`) && void t.remove(timeline.id)}
      >
        <Trash2 />
      </Button>

      <span className="mx-1 h-5 w-px bg-border" />
      <div className="flex items-center gap-0.5 rounded-md border border-border bg-background p-0.5">
        <Button size="icon-sm" variant="ghost" title="To start" onClick={() => t.seek(0)}>
          <SkipBack />
        </Button>
        <Button
          size="icon-sm"
          variant={t.transport.playing ? "secondary" : "ghost"}
          className={cn(t.transport.playing && "text-primary")}
          title="Play / pause (Space)"
          onClick={() => {
            if (!t.transport.playing) unlockTimelineAudio();
            void (t.transport.playing ? t.pause() : t.play());
          }}
        >
          {t.transport.playing ? <Pause /> : <Play />}
        </Button>
        <Button
          size="icon-sm"
          variant="ghost"
          title="Stop: rewind and release the timeline output"
          onClick={() => void t.stop()}
        >
          <Square />
        </Button>
      </div>
      <PositionReadout bpm={timeline.bpm} />
      <span
        className={cn(
          "rounded-sm border px-1.5 py-0.5 text-[9px] font-bold uppercase tracking-widest",
          t.transport.active ? "border-primary/60 text-primary" : "border-border text-muted-foreground/60",
        )}
        title="The timeline outputs while playing or paused"
      >
        {t.transport.playing ? "playing" : t.transport.active ? "paused" : "stopped"}
      </span>

      <span className="mx-1 h-5 w-px bg-border" />
      <label className="flex items-center gap-1 text-[10px] text-muted-foreground">
        BPM
        <Input
          value={bpmText}
          onChange={(e) => setBpmText(e.target.value)}
          onBlur={() => {
            const v = Number(bpmText.replace(",", "."));
            if (Number.isFinite(v) && v !== timeline.bpm) void t.setBpm(v);
            else setBpmText(String(timeline.bpm));
          }}
          onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
          className="h-7 w-16 font-mono"
          title="Beat-aligned clips keep their beat position when the tempo changes"
        />
      </label>
      <label className="flex items-center gap-1 text-[10px] text-muted-foreground">
        Length
        <Input
          key={timeline.durationMs}
          defaultValue={(timeline.durationMs / 1000).toFixed(1)}
          onBlur={(e) => {
            const s = Number(e.target.value.replace(",", "."));
            if (Number.isFinite(s) && s >= 1) t.edit((tl) => ({ ...tl, durationMs: Math.round(s * 1000) }));
          }}
          onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
          className="h-7 w-16 font-mono"
        />
        s
      </label>
      <Toggle on={timeline.loop} onClick={() => t.edit((tl) => ({ ...tl, loop: !tl.loop }))} title="Loop playback">
        <Repeat /> Loop
      </Toggle>
      <Toggle on={t.snap} onClick={() => t.setSnap(!t.snap)} title="Snap to beats (hold Alt to bypass)">
        <Magnet /> Snap
      </Toggle>
      <Button
        size="sm"
        variant="ghost"
        onClick={addSection}
        title="Add a section (intro, verse, drop…) at the playhead"
      >
        <Flag /> Section
      </Button>

      <div className="ml-auto flex items-center gap-1">
        {hasAudio && (
          <div className="mr-1 flex items-center gap-1 rounded-sm border border-border bg-background px-1.5 py-0.5 text-[10px] text-muted-foreground">
            <FileAudio className="size-3 text-emerald-500" />
            <span className="max-w-36 truncate" title={timeline.audioPath || `${audioClipCount} audio clip(s)`}>
              {audioClipCount > 0 ? `${audioClipCount} audio clip${audioClipCount > 1 ? "s" : ""}` : audioName}
            </span>
            <button
              type="button"
              onClick={toggleAudioMute}
              title={audioMuted ? "Unmute timeline audio" : "Mute timeline audio"}
              className="cursor-pointer rounded-sm p-0.5 text-muted-foreground hover:text-foreground"
            >
              {audioMuted ? <VolumeX className="size-3 text-warning" /> : <Volume2 className="size-3" />}
            </button>
          </div>
        )}
        {problems.length > 0 && (
          <span className="flex items-center gap-1 text-[10px] text-warning" title={problems.join("\n")}>
            <TriangleAlert className="size-3.5" /> {problems.length} clip{problems.length > 1 ? "s" : ""} can't play
          </span>
        )}
        <Button size="icon-sm" variant="ghost" title="Zoom out" onClick={() => t.setZoom(t.pxPerSec / 1.4)}>
          <ZoomOut />
        </Button>
        <Button size="icon-sm" variant="ghost" title="Zoom in" onClick={() => t.setZoom(t.pxPerSec * 1.4)}>
          <ZoomIn />
        </Button>
      </div>
    </section>
  );
}

/** Position display updated per animation frame (no React renders). */
function PositionReadout({ bpm }: { bpm: number }) {
  const ref = React.useRef<HTMLSpanElement>(null);
  React.useEffect(() => {
    let raf = 0;
    const tick = () => {
      const pos = useTimeline.getState().position();
      if (ref.current) ref.current.textContent = `${formatTime(pos)}  ·  ${formatBeat(pos, bpm)}`;
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [bpm]);
  return <span ref={ref} className="w-[150px] font-mono text-[13px] text-foreground" />;
}

/* ---------------------------------------------------------------- editor */

const snapMs = (ms: number, bpm: number, snap: boolean) => (snap ? Math.round(ms / beatMs(bpm)) * beatMs(bpm) : ms);

type ClipDrag = {
  ref: ClipRef;
  trackKind: TrackKind;
  mode: "move" | "start" | "end" | "fadeIn" | "fadeOut";
  x0: number;
  orig: Clip;
};

function Editor({ timeline }: { timeline: Timeline }) {
  const t = useTimeline();
  const scroller = React.useRef<HTMLDivElement>(null);
  const playhead = React.useRef<HTMLDivElement>(null);
  const drag = React.useRef<ClipDrag | null>(null);
  const scrub = React.useRef(false);
  const px = t.pxPerSec / 1000; // px per ms
  const width = Math.max(timeline.durationMs * px, 200);
  const tracks = timeline.tracks ?? [];

  // Playhead and auto-follow, straight on the DOM every frame.
  React.useEffect(() => {
    let raf = 0;
    const tick = () => {
      const st = useTimeline.getState();
      const x = st.position() * (st.pxPerSec / 1000);
      if (playhead.current) playhead.current.style.transform = `translateX(${x}px)`;
      const sc = scroller.current;
      if (
        sc &&
        st.transport.playing &&
        !st.dragging &&
        (x < sc.scrollLeft || x > sc.scrollLeft + sc.clientWidth - 40)
      ) {
        sc.scrollLeft = Math.max(0, x - 60);
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, []);

  const msAt = (clientX: number) => {
    const r = scroller.current!.getBoundingClientRect();
    return Math.max(0, Math.min(timeline.durationMs, (clientX - r.left + scroller.current!.scrollLeft) / px));
  };

  const updateClip = (ref: ClipRef, fn: (c: Clip) => Clip) =>
    t.edit((tl) => ({
      ...tl,
      tracks: (tl.tracks ?? []).map((tr) =>
        tr.id !== ref.trackId ? tr : { ...tr, clips: (tr.clips ?? []).map((c) => (c.id === ref.clipId ? fn(c) : c)) },
      ),
    }));

  const onPointerMove = (e: React.PointerEvent) => {
    if (scrub.current) {
      t.seek(msAt(e.clientX));
      return;
    }
    const d = drag.current;
    if (!d) return;
    const snap = t.snap && !e.altKey;
    const dms = (e.clientX - d.x0) / px;
    const o = d.orig;
    const end = o.startMs + o.durationMs;
    const minLen = Math.max(50, o.fadeInMs + o.fadeOutMs);
    updateClip(d.ref, (c) => {
      switch (d.mode) {
        case "move": {
          const start = Math.max(
            0,
            Math.min(timeline.durationMs - o.durationMs, snapMs(o.startMs + dms, timeline.bpm, snap)),
          );
          return { ...c, startMs: Math.round(start) };
        }
        case "start": {
          const minStart =
            d.trackKind === TrackKind.TrackAudio ? Math.max(0, o.startMs - (o.audioOffsetMs ?? 0)) : 0;
          const start = Math.max(minStart, Math.min(end - minLen, snapMs(o.startMs + dms, timeline.bpm, snap)));
          const roundedStart = Math.round(start);
          if (d.trackKind === TrackKind.TrackAudio) {
            const delta = roundedStart - o.startMs;
            return {
              ...c,
              startMs: roundedStart,
              durationMs: Math.round(end - roundedStart),
              audioOffsetMs: Math.max(0, (o.audioOffsetMs ?? 0) + delta),
            };
          }
          return { ...c, startMs: roundedStart, durationMs: Math.round(end - roundedStart) };
        }
        case "end": {
          const e2 = Math.max(o.startMs + minLen, Math.min(timeline.durationMs, snapMs(end + dms, timeline.bpm, snap)));
          return { ...c, durationMs: Math.round(e2 - o.startMs) };
        }
        case "fadeIn":
          return {
            ...c,
            fadeInMs: Math.round(
              Math.max(0, Math.min(o.durationMs - o.fadeOutMs, snapMs(o.fadeInMs + dms, timeline.bpm, snap))),
            ),
          };
        case "fadeOut":
          return {
            ...c,
            fadeOutMs: Math.round(
              Math.max(0, Math.min(o.durationMs - o.fadeInMs, snapMs(o.fadeOutMs - dms, timeline.bpm, snap))),
            ),
          };
      }
    });
  };
  const endDrag = () => {
    if (drag.current) t.edit((tl) => tl, { immediate: true }); // save now
    drag.current = null;
    scrub.current = false;
    t.setDragging(false);
  };

  const startClipDrag = (e: React.PointerEvent, track: Track, clip: Clip, mode?: ClipDrag["mode"]) => {
    e.stopPropagation();
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
    const el = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const local = e.clientX - el.left;
    const m = mode ?? (local < EDGE_PX ? "start" : local > el.width - EDGE_PX ? "end" : "move");
    drag.current = {
      ref: { trackId: track.id, clipId: clip.id },
      trackKind: track.kind,
      mode: m,
      x0: e.clientX,
      orig: clip,
    };
    t.selectClip({ trackId: track.id, clipId: clip.id });
    t.setDragging(true);
  };

  const addAudioClip = async (track: Track, rawStartMs: number) => {
    try {
      const path = await TimelineService.PickAudioFile();
      if (!path) return;
      unlockTimelineAudio();
      let durMs = Math.round(16 * beatMs(timeline.bpm));
      try {
        const asset = await loadAudioAsset(path);
        if (asset.durationMs > 50) durMs = asset.durationMs;
      } catch {
        // Error notification already shown by loadAudioAsset; still allow placing clip.
      }
      const startMs = Math.max(0, Math.round(rawStartMs));
      const baseName = path.split(/[\\/]/).pop()?.replace(/\.[^.]+$/, "") || "Audio";
      const curTl = useTimeline.getState().current() ?? timeline;
      const nextId = 1 + Math.max(0, ...(curTl.tracks ?? []).flatMap((tr) => (tr.clips ?? []).map((c) => c.id)));
      const clip: Clip = {
        id: nextId,
        name: baseName,
        startMs,
        durationMs: Math.max(50, durMs),
        fadeInMs: 0,
        fadeOutMs: 0,
        beatAligned: false,
        fixtures: {},
        audioPath: path,
        audioOffsetMs: 0,
        volume: 1,
      };
      t.edit(
        (tl) => ({
          ...tl,
          durationMs: Math.max(tl.durationMs, startMs + clip.durationMs),
          tracks: (tl.tracks ?? []).map((tr) =>
            tr.id === track.id ? { ...tr, clips: [...(tr.clips ?? []), clip] } : tr,
          ),
        }),
        { immediate: true },
      );
      t.selectClip({ trackId: track.id, clipId: clip.id });
    } catch (err) {
      useConsole.getState().notify(errorMessage(err), "error");
    }
  };

  const addTrack = (kind: TrackKind) => {
    const existingOfKind = tracks.filter((tr) => tr.kind === kind).length;
    const baseName = TRACK_DEFAULTS[kind] ?? "Track";
    const name = existingOfKind === 0 ? baseName : `${baseName} ${existingOfKind + 1}`;
    const nextId = 1 + Math.max(0, ...tracks.map((tr) => tr.id));
    const newTrack: Track = { id: nextId, name, kind, muted: false, clips: [] };
    t.edit(
      (tl) => ({
        ...tl,
        tracks: kind === TrackKind.TrackAudio ? [newTrack, ...(tl.tracks ?? [])] : [...(tl.tracks ?? []), newTrack],
      }),
      { immediate: true },
    );
  };

  const removeTrack = (track: Track) => {
    if (tracks.length <= 1) return;
    if ((track.clips ?? []).length > 0 && !window.confirm(`Delete track “${track.name}” and its clips?`)) return;
    if (t.selectedClip?.trackId === track.id) t.selectClip(null);
    t.edit(
      (tl) => ({
        ...tl,
        tracks: (tl.tracks ?? []).filter((tr) => tr.id !== track.id),
      }),
      { immediate: true },
    );
  };

  const createClip = (e: React.MouseEvent, track: Track) => {
    const start = snapMs(msAt(e.clientX), timeline.bpm, t.snap && !e.altKey);
    if (track.kind === TrackKind.TrackAudio) {
      void addAudioClip(track, start);
      return;
    }
    const len = Math.round(4 * beatMs(timeline.bpm));
    const sel = useConsole.getState().selected;
    const fixtures: FixtureSet = sel.length ? { fixtureIds: sel } : {};
    const base: Clip = {
      id: 0,
      startMs: Math.round(start),
      durationMs: Math.min(len, timeline.durationMs - Math.round(start)),
      fadeInMs: 0,
      fadeOutMs: 0,
      beatAligned: true,
      fixtures: {},
    };
    if (base.durationMs < 50) return;
    let clip: Clip;
    if (track.kind === TrackKind.TrackCues) clip = { ...base, name: "Cue", look: { dimmer: 1 }, fixtures };
    else if (track.kind === TrackKind.TrackFX) clip = { ...base, name: "FX", effect: { ...defaultEffect(), fixtures } };
    else clip = { ...base, name: "Fade out", level: 0, fadeInMs: base.durationMs };
    // Clip IDs are unique per timeline; assign the next one here so the new
    // clip can be selected right away.
    clip.id = 1 + Math.max(0, ...tracks.flatMap((tr) => (tr.clips ?? []).map((c) => c.id)));
    t.edit(
      (tl) => ({
        ...tl,
        tracks: (tl.tracks ?? []).map((tr) =>
          tr.id === track.id ? { ...tr, clips: [...(tr.clips ?? []), clip] } : tr,
        ),
      }),
      { immediate: true },
    );
    t.selectClip({ trackId: track.id, clipId: clip.id });
  };

  return (
    <section className="flex min-h-0 min-w-0 flex-1 overflow-y-auto overflow-x-hidden rounded-lg border border-border bg-panel">
      {/* Track headers */}
      <div className="flex shrink-0 flex-col border-r border-border" style={{ width: HEADER_W }}>
        <div
          className="flex items-end border-b border-border px-2 pb-1 text-[9px] text-muted-foreground"
          style={{ height: RULER_H }}
        >
          bar.beat / s
        </div>
        <div
          className="flex items-center border-b border-border px-2 text-[9px] uppercase tracking-widest text-muted-foreground"
          style={{ height: SECTION_H }}
        >
          Sections
        </div>
        {tracks.map((tr) => {
          const st = TRACK_STYLE[tr.kind] ?? TRACK_STYLE[TrackKind.TrackCues];
          const Icon = st.icon;
          return (
            <div
              key={tr.id}
              className="group flex items-center gap-1 border-b border-border px-2"
              style={{ height: TRACK_H }}
            >
              <span className="h-8 w-[3px] shrink-0 rounded-full" style={{ background: st.color }} />
              <Icon className="size-3.5 shrink-0 text-muted-foreground" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[11px] font-semibold" title={tr.name}>
                  {tr.name}
                </div>
                <div className="text-[9px] text-muted-foreground">{(tr.clips ?? []).length} clips</div>
              </div>
              {tr.kind === TrackKind.TrackAudio && (
                <Button
                  size="icon-sm"
                  variant="ghost"
                  className="size-6"
                  title="Add audio clip at playhead"
                  onClick={() => void addAudioClip(tr, t.position())}
                >
                  <Plus className="size-3.5" />
                </Button>
              )}
              <Button
                size="icon-sm"
                variant="ghost"
                className="size-6"
                title={tr.muted ? "Unmute" : "Mute"}
                onClick={() =>
                  t.edit((tl) => ({
                    ...tl,
                    tracks: (tl.tracks ?? []).map((x) => (x.id === tr.id ? { ...x, muted: !x.muted } : x)),
                  }))
                }
              >
                {tr.muted ? <VolumeX className="size-3.5 text-destructive" /> : <Volume2 className="size-3.5" />}
              </Button>
              {tracks.length > 1 && (
                <Button
                  size="icon-sm"
                  variant="ghost"
                  className="hidden size-6 text-muted-foreground hover:text-destructive group-hover:inline-flex"
                  title={`Remove track “${tr.name}”`}
                  onClick={() => removeTrack(tr)}
                >
                  <Trash2 className="size-3" />
                </Button>
              )}
            </div>
          );
        })}
        {/* Add track bar */}
        <div className="flex flex-wrap items-center gap-1 border-b border-border/60 bg-background/40 p-1.5">
          <Button
            size="sm"
            variant="outline"
            className="h-6 flex-1 px-1.5 text-[10px]"
            title="Add an audio / sound track"
            onClick={() => addTrack(TrackKind.TrackAudio)}
          >
            <Plus className="size-3 text-emerald-500" /> Audio
          </Button>
          <Button
            size="sm"
            variant="ghost"
            className="h-6 px-1.5 text-[10px]"
            title="Add a scenes / cues track"
            onClick={() => addTrack(TrackKind.TrackCues)}
          >
            +Cues
          </Button>
          <Button
            size="sm"
            variant="ghost"
            className="h-6 px-1.5 text-[10px]"
            title="Add an FX track"
            onClick={() => addTrack(TrackKind.TrackFX)}
          >
            +FX
          </Button>
        </div>
      </div>

      {/* Scrollable lanes */}
      <div
        ref={scroller}
        className="relative min-w-0 flex-1 overflow-x-auto overflow-y-hidden"
        onPointerMove={onPointerMove}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        onWheel={(e) => {
          if (e.ctrlKey || e.metaKey) {
            e.preventDefault();
            t.setZoom(t.pxPerSec * (e.deltaY < 0 ? 1.15 : 1 / 1.15));
          }
        }}
      >
        <div className="relative" style={{ width }}>
          <Ruler
            timeline={timeline}
            width={width}
            px={px}
            onScrub={(e) => {
              (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
              scrub.current = true;
              t.setDragging(true);
              t.seek(msAt(e.clientX));
            }}
          />
          <Sections timeline={timeline} px={px} onSeek={(ms) => t.seek(ms)} />
          {tracks.map((tr) => (
            <div
              key={tr.id}
              className={cn("relative border-b border-border", tr.muted && "opacity-40")}
              style={{ height: TRACK_H, backgroundImage: beatGrid(timeline.bpm, px) }}
              onDoubleClick={(e) => createClip(e, tr)}
              onClick={(e) => e.target === e.currentTarget && t.selectClip(null)}
              title={tr.kind === TrackKind.TrackAudio ? "Double-click to add an audio file" : "Double-click to add a clip"}
            >
              {(tr.clips ?? []).map((c) => (
                <ClipView
                  key={c.id}
                  clip={c}
                  track={tr}
                  px={px}
                  selected={t.selectedClip?.clipId === c.id && t.selectedClip.trackId === tr.id}
                  onPointerDown={(e, mode) => startClipDrag(e, tr, c, mode)}
                />
              ))}
            </div>
          ))}
          <div
            ref={playhead}
            className="pointer-events-none absolute top-0 bottom-0 left-0 z-20 w-px bg-primary shadow-[0_0_6px_var(--primary)]"
          >
            <div className="absolute -top-0 -left-[5px] size-0 border-x-[5px] border-t-[7px] border-x-transparent border-t-primary" />
          </div>
        </div>
      </div>
    </section>
  );
}

/** Background with a line per beat and a stronger one per bar. */
function beatGrid(bpm: number, px: number): string {
  const beat = beatMs(bpm) * px;
  if (beat < 4) return "none";
  return `repeating-linear-gradient(90deg, rgba(255,255,255,0.07) 0 1px, transparent 1px ${beat * 4}px), repeating-linear-gradient(90deg, rgba(255,255,255,0.025) 0 1px, transparent 1px ${beat}px)`;
}

function Ruler({
  timeline,
  width,
  px,
  onScrub,
}: {
  timeline: Timeline;
  width: number;
  px: number;
  onScrub: (e: React.PointerEvent) => void;
}) {
  const beat = beatMs(timeline.bpm);
  const beats = Math.floor(timeline.durationMs / beat);
  const barStep = beat * 4 * px < 28 ? (beat * 16 * px < 28 ? 16 : 4) : 1; // label density in bars
  const secStep = px * 1000 < 25 ? 10 : px * 1000 < 60 ? 5 : 1;
  const ticks: React.ReactNode[] = [];
  for (let b = 0; b <= beats; b++) {
    const x = b * beat * px;
    const bar = b % 4 === 0;
    if (!bar && beat * px < 6) continue;
    ticks.push(<line key={`b${b}`} x1={x} x2={x} y1={bar ? 0 : 9} y2={16} stroke={bar ? "#4a5260" : "#2c323c"} />);
    if (bar && (b / 4) % barStep === 0)
      ticks.push(
        <text key={`t${b}`} x={x + 3} y={11} fontSize={9} fill="#8b93a1" fontFamily="monospace">
          {b / 4 + 1}
        </text>,
      );
  }
  for (let s = 0; s * 1000 <= timeline.durationMs; s += secStep) {
    ticks.push(
      <text key={`s${s}`} x={s * 1000 * px + 2} y={27} fontSize={8} fill="#5b6472" fontFamily="monospace">
        {formatTime(s * 1000).replace(/\.00$/, "")}
      </text>,
    );
  }
  return (
    <svg
      width={width}
      height={RULER_H}
      className="block cursor-col-resize border-b border-border bg-background/60"
      onPointerDown={onScrub}
    >
      {ticks}
    </svg>
  );
}

function Sections({ timeline, px, onSeek }: { timeline: Timeline; px: number; onSeek: (ms: number) => void }) {
  const edit = useTimeline((s) => s.edit);
  return (
    <div className="relative border-b border-border" style={{ height: SECTION_H }}>
      {(timeline.sections ?? []).map((s, i) => (
        <div
          key={i}
          className="group absolute top-0.5 bottom-0.5 flex cursor-pointer items-center overflow-hidden rounded-sm border border-info/40 bg-info/10 px-1.5 text-[9px] font-bold uppercase tracking-wider text-info"
          style={{ left: s.startMs * px, width: Math.max(6, s.durationMs * px) }}
          onClick={() => onSeek(s.startMs)}
          title={`${s.name} — click to jump`}
        >
          <span className="truncate">{s.name}</span>
          <button
            className="ml-auto hidden cursor-pointer pl-1 text-info/70 group-hover:block hover:text-destructive"
            onClick={(e) => {
              e.stopPropagation();
              edit((tl) => ({ ...tl, sections: (tl.sections ?? []).filter((_, j) => j !== i) }));
            }}
          >
            ×
          </button>
        </div>
      ))}
    </div>
  );
}

function ClipView({
  clip,
  track,
  px,
  selected,
  onPointerDown,
}: {
  clip: Clip;
  track: Track;
  px: number;
  selected: boolean;
  onPointerDown: (e: React.PointerEvent, mode?: ClipDrag["mode"]) => void;
}) {
  const presets = useConsole((s) => s.presets);
  const groups = useConsole((s) => s.groups);
  const isAudio = track.kind === TrackKind.TrackAudio;
  const peaks = useAudioPeaks(isAudio ? clip.audioPath : undefined);
  const w = Math.max(4, clip.durationMs * px);
  const fi = clip.fadeInMs * px;
  const fo = clip.fadeOutMs * px;
  const preset = presets.find((p) => p.id === clip.presetId);
  const color = isAudio
    ? "#22c55e"
    : track.kind === TrackKind.TrackCues
      ? (clip.look?.color ??
        preset?.look?.color ??
        (preset?.look?.cct ? cctToHex(preset.look.cct) : undefined) ??
        "#ffb020")
      : track.kind === TrackKind.TrackFX
        ? "#3ab8ff"
        : "#9aa4b2";
  const group = groups.find((g) => g.id === (clip.effect?.fixtures?.groupId ?? clip.fixtures?.groupId));
  const audioFileName = clip.audioPath ? clip.audioPath.split(/[\\/]/).pop() : "";
  const label =
    clip.name ||
    (isAudio
      ? (audioFileName || "Audio")
      : track.kind === TrackKind.TrackCues
        ? (preset?.name ?? "Cue")
        : track.kind === TrackKind.TrackFX
          ? (clip.effect?.type ?? "FX")
          : "Master");
  const sub = isAudio
    ? [
        clip.volume != null && clip.volume < 0.995 ? `${Math.round(clip.volume * 100)}%` : null,
        clip.audioOffsetMs ? `+${(clip.audioOffsetMs / 1000).toFixed(1)}s` : null,
      ]
        .filter(Boolean)
        .join(" · ")
    : track.kind === TrackKind.TrackMaster
      ? `→ ${Math.round((clip.level ?? 1) * 100)}%`
      : [preset && clip.name ? preset.name : null, group?.name].filter(Boolean).join(" · ");

  const clipH = TRACK_H - 8;
  const wavePath = React.useMemo(() => {
    if (!peaks || peaks.length === 0 || w < 12) return "";
    const mid = clipH / 2;
    const step = w / peaks.length;
    let d = "";
    for (let i = 0; i < peaks.length; i++) {
      const x = (i + 0.5) * step;
      const amp = Math.max(1, peaks[i] * (mid - 3));
      d += `M${x.toFixed(1)},${(mid - amp).toFixed(1)}V${(mid + amp).toFixed(1)}`;
    }
    return d;
  }, [peaks, w, clipH]);

  return (
    <div
      className={cn(
        "absolute top-1 bottom-1 cursor-grab touch-none overflow-hidden rounded-sm border active:cursor-grabbing",
        selected ? "z-10 border-foreground ring-1 ring-primary" : "border-black/40",
      )}
      style={{
        left: clip.startMs * px,
        width: w,
        background: `${color}33`,
        borderLeftColor: group ? groupColor(group.id, group.color) : undefined,
      }}
      onPointerDown={(e) => onPointerDown(e)}
      title={`${label} · ${formatTime(clip.startMs)} – ${formatTime(clip.startMs + clip.durationMs)}\nDrag to move, edges to resize, top corners for fades`}
    >
      {/* Envelope: fade in / hold / fade out + waveform for audio clips */}
      <svg className="pointer-events-none absolute inset-0" width={w} height={clipH} preserveAspectRatio="none">
        {wavePath && (
          <path d={wavePath} stroke={`${color}aa`} strokeWidth={Math.max(1, w / (peaks?.length || 1) * 0.65)} />
        )}
        <polygon
          points={`0,${clipH} ${fi},2 ${w - fo},2 ${w},${clipH}`}
          fill={isAudio ? `${color}22` : `${color}55`}
          stroke={color}
          strokeWidth={1}
          vectorEffect="non-scaling-stroke"
        />
      </svg>
      <div className="pointer-events-none relative flex h-full flex-col justify-center px-2">
        <span className="truncate text-[11px] font-semibold text-foreground drop-shadow">{label}</span>
        {sub && <span className="truncate text-[9px] text-foreground/70">{sub}</span>}
      </div>
      {/* Fade handles */}
      <span
        className="absolute top-0 size-2.5 cursor-ew-resize rounded-full border border-background bg-foreground"
        style={{ left: Math.max(0, fi - 5) }}
        onPointerDown={(e) => onPointerDown(e, "fadeIn")}
        title="Fade in"
      />
      <span
        className="absolute top-0 size-2.5 cursor-ew-resize rounded-full border border-background bg-foreground"
        style={{ left: Math.min(w - 10, w - fo - 5) }}
        onPointerDown={(e) => onPointerDown(e, "fadeOut")}
        title="Fade out"
      />
      <span className="absolute inset-y-0 left-0 w-1.5 cursor-ew-resize" />
      <span className="absolute inset-y-0 right-0 w-1.5 cursor-ew-resize" />
    </div>
  );
}

/* ------------------------------------------------------------- inspector */

function ClipInspector({ timeline }: { timeline: Timeline }) {
  const t = useTimeline();
  const presets = useConsole((s) => s.presets);
  const groups = useConsole((s) => s.groups);
  const selected = useConsole((s) => s.selected);
  const ref = t.selectedClip;
  const clip = findClip(timeline, ref);
  const track = timeline.tracks?.find((tr) => tr.id === ref?.trackId);

  if (!clip || !track || !ref) {
    return (
      <section className="rounded-lg border border-border bg-panel p-3 text-[11px] text-muted-foreground">
        <div className="mb-1 text-[10px] font-bold uppercase tracking-widest">Clip</div>
        Double-click a track to add a clip (it uses the current fixture selection). Drag clips to move, their edges to
        resize and the dots in their top corners to set fades. Click or drag the ruler to scrub — the stage follows.
      </section>
    );
  }

  const isAudio = track.kind === TrackKind.TrackAudio;
  const unitMs = isAudio ? 1000 : beatMs(timeline.bpm);
  const update = (fn: (c: Clip) => Clip) =>
    t.edit((tl) => ({
      ...tl,
      tracks: (tl.tracks ?? []).map((tr) =>
        tr.id !== ref.trackId ? tr : { ...tr, clips: (tr.clips ?? []).map((c) => (c.id === ref.clipId ? fn(c) : c)) },
      ),
    }));
  const toUnit = (ms: number) => Math.round((ms / unitMs) * 100) / 100;
  const num = (label: string, ms: number, set: (ms: number) => void) => (
    <label className="flex flex-col gap-0.5">
      <span className="text-[9px] uppercase tracking-wider text-muted-foreground">{label}</span>
      <Input
        key={`${label}${ms}${unitMs}`}
        defaultValue={toUnit(ms)}
        onBlur={(e) => {
          const v = Number(e.target.value.replace(",", "."));
          if (Number.isFinite(v) && v >= 0) set(Math.round(v * unitMs));
        }}
        onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
        className="h-7 px-1.5 font-mono text-[12px]"
      />
    </label>
  );
  const fixtures = track.kind === TrackKind.TrackFX ? (clip.effect?.fixtures ?? {}) : clip.fixtures;
  const setFixtures = (fs: FixtureSet) =>
    update((c) =>
      track.kind === TrackKind.TrackFX && c.effect
        ? { ...c, effect: { ...c.effect, fixtures: fs } }
        : { ...c, fixtures: fs },
    );
  const target = fixtures.groupId ? `g${fixtures.groupId}` : fixtures.fixtureIds?.length ? "ids" : "all";

  return (
    <section className="flex min-h-0 flex-col gap-2.5 overflow-y-auto rounded-lg border border-border bg-panel p-3">
      <div className="flex items-center gap-2">
        <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">{track.name}</span>
        <Button
          size="icon-sm"
          variant="ghost"
          className="ml-auto"
          title="Delete clip (Del)"
          onClick={() => {
            t.selectClip(null);
            t.edit((tl) => ({
              ...tl,
              tracks: (tl.tracks ?? []).map((tr) =>
                tr.id !== ref.trackId ? tr : { ...tr, clips: (tr.clips ?? []).filter((c) => c.id !== ref.clipId) },
              ),
            }));
          }}
        >
          <Trash2 />
        </Button>
      </div>
      <Input
        defaultValue={clip.name ?? ""}
        key={`name${clip.id}`}
        placeholder="Clip name"
        onBlur={(e) => update((c) => ({ ...c, name: e.target.value }))}
        className="h-7"
      />
      <div className="grid grid-cols-4 gap-1.5">
        {num("Start", clip.startMs, (ms) =>
          update((c) => ({ ...c, startMs: Math.min(ms, timeline.durationMs - c.durationMs) })),
        )}
        {num("Length", clip.durationMs, (ms) =>
          update((c) => ({ ...c, durationMs: Math.max(ms, c.fadeInMs + c.fadeOutMs, 50) })),
        )}
        {num("Fade in", clip.fadeInMs, (ms) =>
          update((c) => ({ ...c, fadeInMs: Math.min(ms, c.durationMs - c.fadeOutMs) })),
        )}
        {num("Fade out", clip.fadeOutMs, (ms) =>
          update((c) => ({ ...c, fadeOutMs: Math.min(ms, c.durationMs - c.fadeInMs) })),
        )}
      </div>
      <div className="flex items-center gap-1 text-[9px] text-muted-foreground">
        values in {isAudio ? "seconds" : "beats"} ·
        <Chip
          active={clip.beatAligned}
          onClick={() => update((c) => ({ ...c, beatAligned: !c.beatAligned }))}
          title="Keep the beat position when the BPM changes"
        >
          beat-aligned
        </Chip>
      </div>

      {track.kind !== TrackKind.TrackMaster && track.kind !== TrackKind.TrackAudio && (
        <div>
          <div className="mb-1 text-[9px] uppercase tracking-wider text-muted-foreground">Fixtures</div>
          <Select
            value={target}
            onValueChange={(v) => {
              if (v === "all") setFixtures({});
              else if (v === "sel") setFixtures({ fixtureIds: selected });
              else if (v.startsWith("g")) setFixtures({ groupId: Number(v.slice(1)) });
            }}
          >
            <SelectTrigger className="h-7 w-full text-[12px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All fixtures</SelectItem>
              {target === "ids" && <SelectItem value="ids">{fixtures.fixtureIds?.length} fixtures</SelectItem>}
              {selected.length > 0 && <SelectItem value="sel">Current selection ({selected.length})</SelectItem>}
              {groups.map((g) => (
                <SelectItem key={g.id} value={`g${g.id}`}>
                  Group: {g.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}

      {track.kind === TrackKind.TrackCues && (
        <>
          <div>
            <div className="mb-1 text-[9px] uppercase tracking-wider text-muted-foreground">Preset</div>
            <Select
              value={String(clip.presetId ?? 0)}
              onValueChange={(v) => update((c) => ({ ...c, presetId: Number(v) || undefined }))}
            >
              <SelectTrigger className="h-7 w-full text-[12px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="0">— none (inline look) —</SelectItem>
                {presets.map((p) => (
                  <SelectItem key={p.id} value={String(p.id)}>
                    {p.name} · {p.type}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <AttrSlider
            label="Dimmer"
            value={clip.look?.dimmer ?? undefined}
            onChange={(v) => update((c) => ({ ...c, look: { ...(c.look ?? {}), dimmer: Math.round(v * 100) / 100 } }))}
          />
          <label className="flex items-center gap-2 text-[10px] text-muted-foreground">
            <span className="w-14 font-semibold uppercase tracking-wide">Color</span>
            <input
              type="color"
              value={clip.look?.color ?? "#ffffff"}
              onChange={(e) => update((c) => ({ ...c, look: { ...(c.look ?? {}), color: e.target.value } }))}
              className="h-6 w-10 cursor-pointer rounded-sm border border-border bg-transparent"
            />
            {clip.look?.color && (
              <button
                className="cursor-pointer hover:text-foreground"
                onClick={() => update((c) => ({ ...c, look: { ...(c.look ?? {}), color: undefined } }))}
              >
                clear
              </button>
            )}
          </label>
        </>
      )}
      {track.kind === TrackKind.TrackFX && clip.effect && (
        <EffectEditor spec={clip.effect} onChange={(spec) => update((c) => ({ ...c, effect: spec }))} />
      )}
      {track.kind === TrackKind.TrackMaster && (
        <AttrSlider
          label="Level"
          value={clip.level ?? 1}
          onChange={(v) => update((c) => ({ ...c, level: Math.round(v * 100) / 100 }))}
        />
      )}
      {track.kind === TrackKind.TrackAudio && (
        <>
          <div className="flex flex-col gap-1">
            <div className="text-[9px] uppercase tracking-wider text-muted-foreground">Audio File</div>
            <div className="flex items-center gap-1.5">
              <div
                className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md border border-border bg-background px-2 py-1 text-[11px]"
                title={clip.audioPath}
              >
                <FileAudio className="size-3.5 shrink-0 text-emerald-500" />
                <span className="truncate">{clip.audioPath?.split(/[\\/]/).pop() || "—"}</span>
              </div>
              <Button
                size="sm"
                variant="outline"
                className="h-7 shrink-0 px-2 text-[11px]"
                onClick={async () => {
                  try {
                    const path = await TimelineService.PickAudioFile();
                    if (!path) return;
                    unlockTimelineAudio();
                    let durMs = clip.durationMs;
                    try {
                      const asset = await loadAudioAsset(path);
                      if (asset.durationMs > 50) durMs = asset.durationMs;
                    } catch {
                      // already notified
                    }
                    const baseName = path.split(/[\\/]/).pop()?.replace(/\.[^.]+$/, "") || "Audio";
                    t.edit(
                      (tl) => ({
                        ...tl,
                        durationMs: Math.max(tl.durationMs, clip.startMs + durMs),
                        tracks: (tl.tracks ?? []).map((tr) =>
                          tr.id !== ref.trackId
                            ? tr
                            : {
                                ...tr,
                                clips: (tr.clips ?? []).map((c) =>
                                  c.id === ref.clipId
                                    ? { ...c, name: baseName, audioPath: path, audioOffsetMs: 0, durationMs: durMs }
                                    : c,
                                ),
                              },
                        ),
                      }),
                      { immediate: true },
                    );
                  } catch (err) {
                    useConsole.getState().notify(errorMessage(err), "error");
                  }
                }}
              >
                Change…
              </Button>
            </div>
          </div>
          <AttrSlider
            label="Volume"
            value={clip.volume ?? 1}
            onChange={(v) => update((c) => ({ ...c, volume: Math.round(v * 100) / 100 }))}
          />
          <label className="flex items-center justify-between gap-2 text-[10px] text-muted-foreground">
            <span className="font-semibold uppercase tracking-wide">Trim Offset (s)</span>
            <Input
              key={`offset${clip.audioOffsetMs ?? 0}`}
              defaultValue={Math.round(((clip.audioOffsetMs ?? 0) / 1000) * 100) / 100}
              onBlur={(e) => {
                const s = Number(e.target.value.replace(",", "."));
                if (Number.isFinite(s) && s >= 0) update((c) => ({ ...c, audioOffsetMs: Math.round(s * 1000) }));
              }}
              onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
              className="h-7 w-20 px-1.5 font-mono text-[12px]"
            />
          </label>
        </>
      )}
    </section>
  );
}

function useTimelineShortcuts() {
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (el?.closest("input, textarea, select, [contenteditable=true], [role=dialog]")) return;
      const t = useTimeline.getState();
      if (e.key === " ") {
        if (!t.transport.playing) unlockTimelineAudio();
        void (t.transport.playing ? t.pause() : t.play());
      } else if ((e.key === "Delete" || e.key === "Backspace") && t.selectedClip) {
        const ref = t.selectedClip;
        t.selectClip(null);
        t.edit((tl) => ({
          ...tl,
          tracks: (tl.tracks ?? []).map((tr) =>
            tr.id !== ref.trackId ? tr : { ...tr, clips: (tr.clips ?? []).filter((c) => c.id !== ref.clipId) },
          ),
        }));
      } else if (e.key === "Home") t.seek(0);
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}
