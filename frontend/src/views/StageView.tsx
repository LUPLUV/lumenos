import * as React from "react";
import {
  AlignHorizontalJustifyCenter,
  AlignHorizontalJustifyEnd,
  AlignHorizontalJustifyStart,
  AlignHorizontalSpaceAround,
  AlignVerticalJustifyCenter,
  AlignVerticalJustifyEnd,
  AlignVerticalJustifyStart,
  AlignVerticalSpaceAround,
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  CircleDashed,
  LayoutGrid,
  Lightbulb,
  Lock,
  LockOpen,
  Magnet,
  Maximize,
  Plus,
  Redo2,
  Rows3,
  Search,
  SlidersHorizontal,
  Trash2,
  Undo2,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { PatchEntry } from "@/lib/api";
import { fixtureColor } from "@/lib/colors";
import {
  STAGE,
  SNAP_STEP,
  align,
  block,
  bounds,
  circle,
  direction,
  distribute,
  facing,
  placeAt,
  row,
  snap,
  type AlignMode,
  type Placed,
  type Point,
} from "@/lib/stage";
import { NumberField, Section, Toggle } from "@/components/PanelControls";
import { cn } from "@/lib/utils";
import { ProgrammerService } from "@/lib/api";
import { PatchService, guarded, useConsole } from "@/store/console";
import { placedOf, useStage, type Viewport } from "@/store/stage";

const DRAG_MIME = "application/x-lumenos-fixtures";
/** Fixtures being dragged from the tray (WebKit may hide custom types during dragover). */
let trayDrag: number[] | null = null;
const MIN_SCALE = 8;
const MAX_SCALE = 400;
const FIT_PADDING = 70;
/** Screen distance (px) within which a dragged fixture snaps to another's X or Y. */
const GUIDE_SNAP_PX = 7;

export function StageView() {
  const patchCount = useConsole((s) => s.patch.length);
  const setView = useConsole((s) => s.setView);
  useStageShortcuts();

  if (patchCount === 0) {
    return (
      <div className="flex h-full items-center justify-center p-3">
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border px-16 py-12 text-muted-foreground">
          <Lightbulb className="size-8 opacity-50" />
          <div>Patch some fixtures first, then lay them out here.</div>
          <Button variant="outline" onClick={() => setView("patch")}>
            <Plus /> Patch fixtures
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 gap-3 p-3">
      <Tray />
      <StageCanvas />
      <Inspector />
    </div>
  );
}

/* ================================================================ canvas */

type Gesture =
  | { kind: "pan"; sx: number; sy: number; ox: number; oy: number }
  | {
      kind: "move";
      id: number;
      ids: number[];
      start: Point; // world
      sx: number;
      sy: number;
      origin: Map<number, Placed>;
      moved: boolean;
      // what a click (no movement) does on release
      click: "none" | "only" | "toggle";
    }
  | { kind: "marquee"; start: Point; additive: boolean; base: number[] }
  | { kind: "rotate"; ids: number[]; center: Point; origin: Map<number, Placed> };

interface Preview {
  dx: number;
  dy: number;
  ids: Set<number>;
  guideX?: number;
  guideY?: number;
}

function StageCanvas() {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const select = useConsole((s) => s.select);
  const { viewport, setViewport, snap: snapOn, locked, fitRequest, place } = useStage();

  const wrapRef = React.useRef<HTMLDivElement>(null);
  const svgRef = React.useRef<SVGSVGElement>(null);
  const [size, setSize] = React.useState({ w: 0, h: 0 });
  const gesture = React.useRef<Gesture | null>(null);
  const [move, setMove] = React.useState<Preview | null>(null);
  const [rotation, setRotation] = React.useState<Map<number, number> | null>(null);
  const [marquee, setMarquee] = React.useState<{ a: Point; b: Point } | null>(null);
  const [cursor, setCursor] = React.useState<Point | null>(null);
  const [panning, setPanning] = React.useState(false);
  const [dropHover, setDropHover] = React.useState(false);
  const spaceHeld = useSpaceHeld();

  const placed = React.useMemo(() => patch.filter((p) => p.layout), [patch]);
  const selectedSet = React.useMemo(() => new Set(selected), [selected]);

  // Track canvas size.
  React.useLayoutEffect(() => {
    const el = wrapRef.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setSize({ w: e.contentRect.width, h: e.contentRect.height }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const fit = React.useCallback(() => {
    if (size.w === 0) return;
    const pts = placedOf(useConsole.getState().patch);
    const b =
      pts.length > 0
        ? bounds(pts)
        : { minX: STAGE.left, maxX: STAGE.right, minY: STAGE.top, maxY: STAGE.bottom + 1, cx: 0, cy: STAGE.top / 2 };
    const w = Math.max(b.maxX - b.minX, 4);
    const h = Math.max(b.maxY - b.minY, 3);
    const scale = clamp(Math.min((size.w - FIT_PADDING * 2) / w, (size.h - FIT_PADDING * 2) / h), MIN_SCALE, 120);
    setViewport({ scale, ox: size.w / 2 - b.cx * scale, oy: size.h / 2 - b.cy * scale });
  }, [size, setViewport]);

  // Fit once the canvas has a size, and whenever asked to.
  React.useEffect(() => {
    if (size.w > 0 && !useStage.getState().viewport) fit();
  }, [size, fit]);
  React.useEffect(() => {
    if (fitRequest > 0) fit();
  }, [fitRequest, fit]);

  const vp: Viewport = viewport ?? { scale: 40, ox: size.w / 2, oy: size.h / 2 };
  const toScreen = (p: Point): Point => ({ x: p.x * vp.scale + vp.ox, y: p.y * vp.scale + vp.oy });
  const toWorld = React.useCallback(
    (sx: number, sy: number): Point => ({ x: (sx - vp.ox) / vp.scale, y: (sy - vp.oy) / vp.scale }),
    [vp.ox, vp.oy, vp.scale],
  );
  const local = (e: { clientX: number; clientY: number }) => {
    const r = svgRef.current!.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };

  const zoomAt = React.useCallback(
    (factor: number, sx: number, sy: number) => {
      const cur = useStage.getState().viewport;
      if (!cur) return;
      const scale = clamp(cur.scale * factor, MIN_SCALE, MAX_SCALE);
      const k = scale / cur.scale;
      setViewport({ scale, ox: sx - (sx - cur.ox) * k, oy: sy - (sy - cur.oy) * k });
    },
    [setViewport],
  );

  // Wheel: zoom around the cursor; Shift+wheel or a horizontal trackpad swipe pans.
  React.useEffect(() => {
    const svg = svgRef.current;
    if (!svg) return;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? 400 : 1;
      const cur = useStage.getState().viewport;
      if (!cur) return;
      if (e.shiftKey || (!e.ctrlKey && Math.abs(e.deltaX) > Math.abs(e.deltaY))) {
        const dx = (e.shiftKey && e.deltaX === 0 ? e.deltaY : e.deltaX) * unit;
        const dy = e.shiftKey ? 0 : e.deltaY * unit;
        setViewport({ ...cur, ox: cur.ox - dx, oy: cur.oy - dy });
        return;
      }
      const r = svg.getBoundingClientRect();
      zoomAt(Math.exp(-e.deltaY * unit * (e.ctrlKey ? 0.01 : 0.0015)), e.clientX - r.left, e.clientY - r.top);
    };
    svg.addEventListener("wheel", onWheel, { passive: false });
    return () => svg.removeEventListener("wheel", onWheel);
  }, [zoomAt, setViewport]);

  /* ------------------------------------------------------------ pointer */

  const onPointerDown = (e: React.PointerEvent<SVGSVGElement>) => {
    const p = local(e);
    const target = e.target as Element;
    svgRef.current!.setPointerCapture(e.pointerId);
    (document.activeElement as HTMLElement | null)?.blur?.();

    if (e.button === 1 || e.button === 2 || (e.button === 0 && spaceHeld.current)) {
      gesture.current = { kind: "pan", sx: p.x, sy: p.y, ox: vp.ox, oy: vp.oy };
      setPanning(true);
      e.preventDefault();
      return;
    }
    if (e.button !== 0) return;

    const additive = e.shiftKey || e.ctrlKey || e.metaKey;
    const cur = useConsole.getState().selected;

    const rotEl = target.closest("[data-rotate]");
    if (rotEl && !locked) {
      const id = Number(rotEl.getAttribute("data-rotate"));
      const entry = placed.find((f) => f.id === id);
      if (!entry?.layout) return;
      const ids = cur.filter((x) => placed.some((f) => f.id === x));
      gesture.current = {
        kind: "rotate",
        ids: ids.includes(id) ? ids : [id],
        center: toScreen(entry.layout),
        origin: new Map(placedOf(placed, ids).map((f) => [f.id, f])),
      };
      return;
    }

    const fxEl = target.closest("[data-fixture]");
    if (fxEl) {
      const id = Number(fxEl.getAttribute("data-fixture"));
      const isSel = cur.includes(id);
      let click: "none" | "only" | "toggle" = "none";
      let next = cur;
      if (additive) {
        if (isSel) click = "toggle";
        else next = [...cur, id];
      } else if (isSel) {
        click = "only";
      } else {
        next = [id];
      }
      if (next !== cur) select(next);
      const ids = next.filter((x) => placed.some((f) => f.id === x));
      gesture.current = {
        kind: "move",
        id,
        ids,
        start: toWorld(p.x, p.y),
        sx: p.x,
        sy: p.y,
        origin: new Map(placedOf(placed, ids).map((f) => [f.id, f])),
        moved: false,
        click,
      };
      return;
    }

    gesture.current = { kind: "marquee", start: p, additive, base: additive ? cur : [] };
  };

  const onPointerMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const p = local(e);
    setCursor(toWorld(p.x, p.y));
    const g = gesture.current;
    if (!g) return;

    if (g.kind === "pan") {
      setViewport({ ...vp, ox: g.ox + p.x - g.sx, oy: g.oy + p.y - g.sy });
      return;
    }

    if (g.kind === "marquee") {
      setMarquee({ a: g.start, b: p });
      const a = toWorld(g.start.x, g.start.y);
      const b = toWorld(p.x, p.y);
      const [x0, x1] = [Math.min(a.x, b.x), Math.max(a.x, b.x)];
      const [y0, y1] = [Math.min(a.y, b.y), Math.max(a.y, b.y)];
      const inside = placed
        .filter((f) => f.layout!.x >= x0 && f.layout!.x <= x1 && f.layout!.y >= y0 && f.layout!.y <= y1)
        .map((f) => f.id);
      select(g.additive ? [...new Set([...g.base, ...inside])] : inside);
      return;
    }

    if (g.kind === "rotate") {
      let angle = facing(p.x - g.center.x, p.y - g.center.y);
      if (snapOn && !e.altKey) angle = Math.round(angle / 15) * 15;
      setRotation(new Map(g.ids.map((id) => [id, angle])));
      return;
    }

    // move
    if (locked) return;
    if (!g.moved && Math.hypot(p.x - g.sx, p.y - g.sy) < 4) return;
    g.moved = true;
    const w = toWorld(p.x, p.y);
    const anchor = g.origin.get(g.id);
    if (!anchor) return;
    let ax = anchor.x + w.x - g.start.x;
    let ay = anchor.y + w.y - g.start.y;
    let guideX: number | undefined;
    let guideY: number | undefined;
    if (snapOn && !e.altKey) {
      // Prefer lining up with other fixtures; fall back to the grid.
      const tol = GUIDE_SNAP_PX / vp.scale;
      let bx = tol;
      let by = tol;
      for (const f of placed) {
        if (g.origin.has(f.id)) continue;
        const dx = Math.abs(f.layout!.x - ax);
        const dy = Math.abs(f.layout!.y - ay);
        if (dx < bx) [bx, guideX] = [dx, f.layout!.x];
        if (dy < by) [by, guideY] = [dy, f.layout!.y];
      }
      ax = guideX ?? snap(ax);
      ay = guideY ?? snap(ay);
    }
    setMove({ dx: ax - anchor.x, dy: ay - anchor.y, ids: new Set(g.ids), guideX, guideY });
  };

  const onPointerUp = (e: React.PointerEvent<SVGSVGElement>) => {
    const g = gesture.current;
    gesture.current = null;
    svgRef.current?.releasePointerCapture(e.pointerId);
    setPanning(false);

    if (g?.kind === "marquee") {
      const p = local(e);
      if (Math.hypot(p.x - g.start.x, p.y - g.start.y) < 4 && !g.additive) select([]);
      setMarquee(null);
    } else if (g?.kind === "rotate") {
      if (rotation) {
        const items = [...g.origin.values()].map((f) => ({ ...f, rotation: rotation.get(f.id) ?? f.rotation }));
        void place(items, items.length === 1 ? "Rotate fixture" : `Rotate ${items.length} fixtures`);
      }
      setRotation(null);
    } else if (g?.kind === "move") {
      if (g.moved && move && !locked) {
        const items = [...g.origin.values()].map((f) => ({ ...f, x: f.x + move.dx, y: f.y + move.dy }));
        void place(items, items.length === 1 ? "Move fixture" : `Move ${items.length} fixtures`);
      } else if (!g.moved) {
        const cur = useConsole.getState().selected;
        if (g.click === "only") select([g.id]);
        else if (g.click === "toggle") select(cur.filter((x) => x !== g.id));
      }
      setMove(null);
    }
  };

  /* --------------------------------------------------------- tray drop */

  const onDragOver = (e: React.DragEvent) => {
    if (!trayDrag && !e.dataTransfer.types.includes(DRAG_MIME)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    setDropHover(true);
    const p = local(e);
    setCursor(toWorld(p.x, p.y));
  };
  const onDrop = (e: React.DragEvent) => {
    setDropHover(false);
    const raw = e.dataTransfer.getData(DRAG_MIME);
    const ids = trayDrag ?? (raw ? (JSON.parse(raw) as number[]) : null);
    trayDrag = null;
    if (!ids?.length) return;
    e.preventDefault();
    const p = local(e);
    const w = toWorld(p.x, p.y);
    const start = snapOn ? { x: snap(w.x), y: snap(w.y) } : w;
    void place(placeAt(ids, start), ids.length === 1 ? "Place fixture" : `Place ${ids.length} fixtures`);
    select(ids);
  };

  /* ------------------------------------------------------------ render */

  const nodeSize = clamp(0.55 * vp.scale, 22, 60);
  const showHandles = !locked && selected.length > 0 && selected.length <= 24;

  return (
    <section className="relative flex min-w-0 flex-1 flex-col overflow-hidden rounded-lg border border-border bg-panel">
      <CanvasToolbar
        onFit={fit}
        onZoom={(f) => zoomAt(f, size.w / 2, size.h / 2)}
        scale={vp.scale}
      />
      <div
        ref={wrapRef}
        className={cn("relative min-h-0 flex-1", dropHover && "ring-2 ring-inset ring-primary/60")}
        onDragOver={onDragOver}
        onDragLeave={() => setDropHover(false)}
        onDrop={onDrop}
      >
        <svg
          ref={svgRef}
          data-stage-canvas
          className={cn(
            "absolute inset-0 size-full touch-none select-none",
            panning ? "cursor-grabbing" : spaceHeld.current ? "cursor-grab" : "cursor-default",
          )}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={onPointerUp}
          onPointerCancel={onPointerUp}
          onPointerLeave={() => !gesture.current && setCursor(null)}
          onContextMenu={(e) => e.preventDefault()}
          onDoubleClick={(e) => {
            if (!(e.target as Element).closest("[data-fixture]")) fit();
          }}
        >
          <Grid vp={vp} w={size.w} h={size.h} />
          <StageOutline vp={vp} />

          {move?.guideX !== undefined && (
            <line
              x1={toScreen({ x: move.guideX, y: 0 }).x}
              x2={toScreen({ x: move.guideX, y: 0 }).x}
              y1={0}
              y2={size.h}
              className="stroke-info"
              strokeDasharray="4 3"
            />
          )}
          {move?.guideY !== undefined && (
            <line
              y1={toScreen({ x: 0, y: move.guideY }).y}
              y2={toScreen({ x: 0, y: move.guideY }).y}
              x1={0}
              x2={size.w}
              className="stroke-info"
              strokeDasharray="4 3"
            />
          )}

          {placed.map((f) => {
            const l = f.layout!;
            const moving = move?.ids.has(f.id);
            const pos = toScreen(moving ? { x: l.x + move!.dx, y: l.y + move!.dy } : l);
            return (
              <FixtureNode
                key={f.id}
                entry={f}
                x={pos.x}
                y={pos.y}
                rotation={rotation?.get(f.id) ?? l.rotation}
                size={nodeSize}
                selected={selectedSet.has(f.id)}
                handle={showHandles && selectedSet.has(f.id)}
                dragging={!!moving}
              />
            );
          })}

          {marquee && (
            <rect
              x={Math.min(marquee.a.x, marquee.b.x)}
              y={Math.min(marquee.a.y, marquee.b.y)}
              width={Math.abs(marquee.b.x - marquee.a.x)}
              height={Math.abs(marquee.b.y - marquee.a.y)}
              className="fill-primary/10 stroke-primary"
              strokeDasharray="4 3"
            />
          )}
        </svg>

        {placed.length === 0 && (
          <div className="pointer-events-none absolute inset-x-0 top-6 flex justify-center">
            <div className="rounded-md border border-border bg-card/90 px-4 py-2.5 text-[12px] text-muted-foreground shadow-lg">
              Drag fixtures from the list on the left onto the stage, or use{" "}
              <span className="font-semibold text-foreground">Place all</span>.
            </div>
          </div>
        )}
        <ScaleBar scale={vp.scale} />
        {rotation && (
          <div className="pointer-events-none absolute top-3 left-1/2 -translate-x-1/2 rounded bg-card/90 px-2 py-1 font-mono text-[11px] shadow">
            {Math.round([...rotation.values()][0])}°
          </div>
        )}
      </div>
      <StatusLine cursor={cursor} move={move} />
    </section>
  );
}

function CanvasToolbar({ onFit, onZoom, scale }: { onFit: () => void; onZoom: (f: number) => void; scale: number }) {
  const { snap: snapOn, setSnap, locked, setLocked, past, future, undo, redo } = useStage();
  return (
    <div className="flex h-10 shrink-0 items-center gap-1 border-b border-border px-2">
      <span className="mr-2 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Stage plot</span>
      <Button size="icon-sm" variant="ghost" title="Undo (Ctrl+Z)" disabled={past.length === 0} onClick={() => void undo()}>
        <Undo2 />
      </Button>
      <Button
        size="icon-sm"
        variant="ghost"
        title="Redo (Ctrl+Shift+Z)"
        disabled={future.length === 0}
        onClick={() => void redo()}
      >
        <Redo2 />
      </Button>
      <span className="mx-1 h-5 w-px bg-border" />
      <Toggle on={snapOn} onClick={() => setSnap(!snapOn)} title="Snap to grid and to other fixtures (hold Alt to bypass)">
        <Magnet /> Snap
      </Toggle>
      <Toggle on={locked} onClick={() => setLocked(!locked)} title="Lock layout: select only, no moving (L)">
        {locked ? <Lock /> : <LockOpen />} {locked ? "Locked" : "Lock"}
      </Toggle>
      <div className="ml-auto flex items-center gap-0.5">
        <Button size="icon-sm" variant="ghost" title="Zoom out (−)" onClick={() => onZoom(1 / 1.25)}>
          <ZoomOut />
        </Button>
        <span className="w-12 text-center font-mono text-[11px] text-muted-foreground">{Math.round((scale / 40) * 100)}%</span>
        <Button size="icon-sm" variant="ghost" title="Zoom in (+)" onClick={() => onZoom(1.25)}>
          <ZoomIn />
        </Button>
        <Button size="sm" variant="ghost" title="Zoom to fit (F, or double-click empty space)" onClick={onFit}>
          <Maximize /> Fit
        </Button>
      </div>
    </div>
  );
}


function StatusLine({ cursor, move }: { cursor: Point | null; move: Preview | null }) {
  const locked = useStage((s) => s.locked);
  return (
    <div className="flex h-7 shrink-0 items-center gap-4 border-t border-border px-3 text-[10px] text-muted-foreground">
      <span className="w-40 font-mono">
        {move ? `Δ ${fmt(move.dx)}  ${fmt(move.dy)}` : cursor ? `x ${fmt(cursor.x)}  y ${fmt(cursor.y)}` : ""}
      </span>
      <span className="truncate">
        {locked
          ? "Layout locked: click to select, drag empty space to box-select"
          : "Drag to move · Drag the dot to aim · Shift/Ctrl+click to add · Drag empty space to box-select · Wheel to zoom · Space/right-drag to pan · Alt disables snapping"}
      </span>
    </div>
  );
}

/* -------------------------------------------------------- canvas layers */

function Grid({ vp, w, h }: { vp: Viewport; w: number; h: number }) {
  if (w === 0) return null;
  // Finest step that keeps lines at least ~14px apart.
  const step = [0.25, 0.5, 1, 2, 5, 10, 20].find((s) => s * vp.scale >= 14) ?? 50;
  const major = [1, 5, 10, 50, 100].find((m) => m >= step * 2) ?? 100;
  const x0 = Math.floor(-vp.ox / vp.scale / step) * step;
  const x1 = (w - vp.ox) / vp.scale;
  const y0 = Math.floor(-vp.oy / vp.scale / step) * step;
  const y1 = (h - vp.oy) / vp.scale;
  const minor: string[] = [];
  const majors: string[] = [];
  for (let x = x0; x <= x1; x += step) {
    const sx = Math.round(x * vp.scale + vp.ox) + 0.5;
    (isMultiple(x, major) ? majors : minor).push(`M${sx} 0V${h}`);
  }
  for (let y = y0; y <= y1; y += step) {
    const sy = Math.round(y * vp.scale + vp.oy) + 0.5;
    (isMultiple(y, major) ? majors : minor).push(`M0 ${sy}H${w}`);
  }
  return (
    <g pointerEvents="none">
      <path d={minor.join("")} stroke="#ffffff" strokeOpacity={0.035} />
      <path d={majors.join("")} stroke="#ffffff" strokeOpacity={0.08} />
    </g>
  );
}

function StageOutline({ vp }: { vp: Viewport }) {
  const x = STAGE.left * vp.scale + vp.ox;
  const y = STAGE.top * vp.scale + vp.oy;
  const w = (STAGE.right - STAGE.left) * vp.scale;
  const h = (STAGE.bottom - STAGE.top) * vp.scale;
  const cx = vp.ox;
  const label = "fill-muted-foreground text-[10px] font-bold tracking-[0.25em]";
  return (
    <g pointerEvents="none">
      <rect x={x} y={y} width={w} height={h} fill="#ffffff" fillOpacity={0.015} stroke="#ffffff" strokeOpacity={0.18} />
      <line x1={x} x2={x + w} y1={y + h} y2={y + h} className="stroke-primary/50" strokeWidth={2} />
      <text x={cx} y={y - 8} textAnchor="middle" className={label} opacity={0.6}>
        UPSTAGE
      </text>
      <text x={cx} y={y + h + 18} textAnchor="middle" className={label} opacity={0.6}>
        AUDIENCE
      </text>
      <path d={`M${cx - 6} ${vp.oy}H${cx + 6}M${cx} ${vp.oy - 6}V${vp.oy + 6}`} className="stroke-primary/60" />
    </g>
  );
}

function ScaleBar({ scale }: { scale: number }) {
  const metres = [0.5, 1, 2, 5, 10, 20].find((m) => m * scale >= 50) ?? 50;
  return (
    <div className="pointer-events-none absolute bottom-3 left-3 flex flex-col items-start gap-0.5 text-[10px] text-muted-foreground">
      <span className="font-mono">{metres} m</span>
      <div className="h-1.5 border-x border-b border-muted-foreground/70" style={{ width: metres * scale }} />
    </div>
  );
}

const FixtureNode = React.memo(function FixtureNode({
  entry,
  x,
  y,
  rotation,
  size,
  selected,
  handle,
  dragging,
}: {
  entry: PatchEntry;
  x: number;
  y: number;
  rotation: number;
  size: number;
  selected: boolean;
  handle: boolean;
  dragging: boolean;
}) {
  const light = useLight(entry);
  const r = size / 2;
  const isHead = (entry.channels ?? []).some((c) => c.type === "Pan" || c.type === "Tilt");
  const color = fixtureColor(entry.id);
  const lens = `rgb(${light.r} ${light.g} ${light.b})`;
  const dir = direction(rotation);
  const hd = r + 16;
  const name = entry.name.length > 16 ? entry.name.slice(0, 15) + "…" : entry.name;

  return (
    <g transform={`translate(${x} ${y})`} opacity={dragging ? 0.85 : 1}>
      {light.level > 0.02 && (
        <circle r={r * 1.9} fill={lens} opacity={light.level * 0.28} pointerEvents="none" />
      )}
      {handle && (
        <g>
          <line x1={dir.x * r} y1={dir.y * r} x2={dir.x * hd} y2={dir.y * hd} className="stroke-primary" strokeWidth={1.5} />
          <circle
            data-rotate={entry.id}
            cx={dir.x * hd}
            cy={dir.y * hd}
            r={6}
            className="cursor-crosshair fill-primary stroke-background"
            strokeWidth={2}
          >
            <title>Drag to aim (snaps to 15°, Alt for free)</title>
          </circle>
        </g>
      )}
      <g data-fixture={entry.id} className="cursor-pointer">
        {selected && <circle r={r + 5} className="fill-primary/10 stroke-primary" strokeWidth={2} />}
        <g transform={`rotate(${rotation})`}>
          {isHead ? (
            <rect
              x={-r}
              y={-r}
              width={size}
              height={size}
              rx={r * 0.35}
              fill="#14171c"
              stroke={entry.missing ? "#ff4d4f" : color}
              strokeWidth={2}
              strokeDasharray={entry.missing ? "3 2" : undefined}
            />
          ) : (
            <circle
              r={r}
              fill="#14171c"
              stroke={entry.missing ? "#ff4d4f" : color}
              strokeWidth={2}
              strokeDasharray={entry.missing ? "3 2" : undefined}
            />
          )}
          <circle r={r * 0.62} fill={lens} opacity={0.12 + 0.88 * light.level} />
          {/* beam direction */}
          <path d={`M${-r * 0.3} ${r - 1}L${r * 0.3} ${r - 1}L0 ${r + r * 0.42}Z`} fill={color} />
        </g>
        <text
          textAnchor="middle"
          dominantBaseline="central"
          className="fill-foreground font-mono font-bold"
          style={{ fontSize: Math.max(10, size * 0.32), paintOrder: "stroke", stroke: "#08090b", strokeWidth: 3 }}
        >
          {entry.id}
        </text>
        {size >= 28 && (
          <text
            y={r + 14 + (Math.abs(dir.y) > 0.7 && dir.y > 0 ? r * 0.42 : 0)}
            textAnchor="middle"
            className={cn("text-[10px]", selected ? "fill-primary" : "fill-muted-foreground")}
            style={{ paintOrder: "stroke", stroke: "#0d0f12", strokeWidth: 3 }}
          >
            {name}
          </text>
        )}
        <title>
          {entry.id} · {entry.name} — {entry.manufacturer} {entry.model} · {entry.universe}.{entry.address}
        </title>
      </g>
    </g>
  );
});

/** Live output colour of a fixture, derived from its DMX values. */
function useLight(entry: PatchEntry): { r: number; g: number; b: number; level: number } {
  const key = useConsole((s) => {
    const u = s.dmx[entry.universe];
    if (!u) return "0,0,0,0";
    const v: Partial<Record<string, number>> = {};
    for (const ch of entry.channels ?? []) {
      if (v[ch.type] === undefined) v[ch.type] = u[entry.address - 1 + ch.offset] ?? 0;
    }
    const W = v.White ?? 0;
    const A = v.Amber ?? 0;
    let r: number;
    let g: number;
    let b: number;
    if (v.Red !== undefined || v.Green !== undefined || v.Blue !== undefined || v.White !== undefined) {
      r = (v.Red ?? 0) + W + A;
      g = (v.Green ?? 0) + W + A * 0.6;
      b = (v.Blue ?? 0) + W;
    } else if (v.Cyan !== undefined || v.Magenta !== undefined || v.Yellow !== undefined) {
      r = 255 - (v.Cyan ?? 0);
      g = 255 - (v.Magenta ?? 0);
      b = 255 - (v.Yellow ?? 0);
    } else {
      [r, g, b] = [255, 226, 180]; // plain dimmer: warm white
    }
    const peak = Math.max(r, g, b);
    if (peak <= 0) return "0,0,0,0";
    const dim = v.Dimmer !== undefined ? v.Dimmer / 255 : 1;
    const level = Math.min(1, peak / 255) * dim;
    const k = 255 / peak;
    // Quantised so tiny DMX changes don't re-render every node.
    return [r * k, g * k, b * k].map((c) => Math.round(c / 8) * 8).join(",") + "," + level.toFixed(2);
  });
  const [r, g, b, level] = key.split(",").map(Number);
  return { r, g, b, level };
}

/* ================================================================== tray */

function Tray() {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const select = useConsole((s) => s.select);
  const toggle = useConsole((s) => s.toggleSelect);
  const place = useStage((s) => s.place);
  const requestFit = useStage((s) => s.requestFit);
  const [filter, setFilter] = React.useState("");
  const lastClicked = React.useRef<number | null>(null);

  const unplaced = patch.filter((p) => !p.layout);
  const q = filter.trim().toLowerCase();
  const shown = q
    ? unplaced.filter((p) => `${p.id} ${p.name} ${p.manufacturer} ${p.model}`.toLowerCase().includes(q))
    : unplaced;

  const onClick = (e: React.MouseEvent, id: number) => {
    if (e.shiftKey && lastClicked.current !== null) {
      const ids = shown.map((p) => p.id);
      const a = ids.indexOf(lastClicked.current);
      const b = ids.indexOf(id);
      if (a >= 0 && b >= 0) {
        select([...new Set([...selected, ...ids.slice(Math.min(a, b), Math.max(a, b) + 1)])]);
        return;
      }
    }
    toggle(id, e.ctrlKey || e.metaKey);
    lastClicked.current = id;
  };

  const placeAll = (ids: number[]) => {
    const pts = placedOf(patch);
    const perRow = 10;
    const width = (Math.min(perRow, ids.length) - 1) * 1;
    // Fresh plot: start upstage-ish; otherwise add rows above what is there.
    const rows = Math.ceil(ids.length / perRow);
    const top = pts.length > 0 ? bounds(pts).minY - 1.5 - (rows - 1) : STAGE.top + 2;
    const cx = pts.length > 0 ? bounds(pts).cx : 0;
    void place(placeAt(ids, { x: snap(cx - width / 2), y: snap(top) }, perRow), `Place ${ids.length} fixtures`).then(
      requestFit,
    );
    select(ids);
  };

  return (
    <aside className="flex w-[210px] shrink-0 flex-col rounded-lg border border-border bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-border px-2.5">
        <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Not on plot</span>
        <span className="font-mono text-[10px] text-muted-foreground">{unplaced.length}</span>
      </div>
      {unplaced.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-1 px-4 text-center text-[11px] text-muted-foreground">
          <span>All {patch.length} fixtures are on the plot.</span>
          <span className="text-muted-foreground/60">Press Delete to send selected fixtures back here.</span>
        </div>
      ) : (
        <>
          {unplaced.length > 8 && (
            <div className="relative px-2 pt-2">
              <Search className="absolute top-1/2 left-4 mt-1 size-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                placeholder="Filter…"
                className="h-7 pl-7 text-[12px]"
              />
            </div>
          )}
          <div className="min-h-0 flex-1 overflow-y-auto p-2">
            <div className="flex flex-col gap-1">
              {shown.map((p) => {
                const isSel = selected.includes(p.id);
                return (
                  <div
                    key={p.id}
                    draggable
                    onDragStart={(e) => {
                      // Dragging one of several selected tray items takes them all.
                      const ids = isSel ? shown.filter((x) => selected.includes(x.id)).map((x) => x.id) : [p.id];
                      if (!isSel) select([p.id]);
                      trayDrag = ids;
                      e.dataTransfer.setData(DRAG_MIME, JSON.stringify(ids));
                      e.dataTransfer.effectAllowed = "copy";
                    }}
                    onDragEnd={() => (trayDrag = null)}
                    onClick={(e) => onClick(e, p.id)}
                    className={cn(
                      "relative flex cursor-grab items-center gap-2 overflow-hidden rounded-md border px-2 py-1.5 select-none active:cursor-grabbing",
                      isSel ? "border-primary bg-primary/15" : "border-border bg-card hover:border-muted-foreground/50",
                    )}
                  >
                    <div className="absolute top-0 bottom-0 left-0 w-[3px]" style={{ background: fixtureColor(p.id) }} />
                    <span className={cn("w-7 pl-0.5 font-mono text-[12px] font-bold", isSel && "text-primary")}>{p.id}</span>
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[11px]">{p.name}</div>
                      <div className="truncate text-[9px] text-muted-foreground">
                        {p.universe}.{p.address} · {p.model || "unknown type"}
                      </div>
                    </div>
                  </div>
                );
              })}
              {shown.length === 0 && <div className="py-4 text-center text-[11px] text-muted-foreground">No match</div>}
            </div>
          </div>
          <div className="border-t border-border p-2">
            <Button size="sm" variant="secondary" className="w-full" onClick={() => placeAll(shown.map((p) => p.id))}>
              <LayoutGrid /> Place {q ? "these" : "all"} ({shown.length})
            </Button>
            <div className="mt-1.5 text-center text-[10px] text-muted-foreground/70">or drag onto the stage</div>
          </div>
        </>
      )}
    </aside>
  );
}

/* ============================================================= inspector */

function Inspector() {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const setView = useConsole((s) => s.setView);
  const { place, unplace, locked } = useStage();

  const entries = selected.map((id) => patch.find((p) => p.id === id)).filter((p): p is PatchEntry => !!p);
  const placed = placedOf(entries);
  const unplacedSel = entries.filter((e) => !e.layout);
  const single = entries.length === 1 ? entries[0] : null;

  if (entries.length === 0) {
    return (
      <aside className="flex w-[250px] shrink-0 flex-col gap-3 rounded-lg border border-border bg-panel p-3 text-[11px] text-muted-foreground">
        <div className="text-[10px] font-bold uppercase tracking-widest">Nothing selected</div>
        <p>Click a fixture to select it, or drag a box around several.</p>
        <Shortcuts />
      </aside>
    );
  }

  const arrange = (fn: (items: Placed[]) => Placed[], label: string) => void place(fn(placed), label);
  const setAll = (patchFn: (p: Placed) => Placed, label: string) => void place(placed.map(patchFn), label);
  const same = (k: "x" | "y" | "rotation") =>
    placed.length > 0 && placed.every((p) => p[k] === placed[0][k]) ? placed[0][k] : undefined;

  return (
    <aside className="flex w-[250px] shrink-0 flex-col gap-3 overflow-y-auto rounded-lg border border-border bg-panel p-3">
      <div>
        <div className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
          {single ? `Fixture ${single.id}` : `${entries.length} fixtures selected`}
        </div>
        {single ? (
          <>
            <NameField entry={single} />
            <div className="mt-1.5 text-[11px] text-muted-foreground">
              {single.manufacturer} {single.model}
              <span className="font-mono"> · {single.mode}</span>
            </div>
            <div className="font-mono text-[11px] text-muted-foreground">
              DMX {single.universe}.{single.address}
              {single.footprint > 1 && `–${single.address + single.footprint - 1}`}
            </div>
          </>
        ) : (
          <div className="mt-1 flex flex-wrap gap-1">
            {entries.slice(0, 40).map((e) => (
              <span key={e.id} className="rounded-sm bg-secondary px-1.5 py-0.5 font-mono text-[10px]">
                {e.id}
              </span>
            ))}
            {entries.length > 40 && <span className="text-[10px] text-muted-foreground">+{entries.length - 40}</span>}
          </div>
        )}
      </div>

      {unplacedSel.length > 0 && (
        <div className="rounded-md border border-dashed border-border p-2 text-[11px] text-muted-foreground">
          {unplacedSel.length === entries.length ? "Not on the plot yet." : `${unplacedSel.length} not on the plot yet.`}
          <Button
            size="sm"
            variant="secondary"
            className="mt-1.5 w-full"
            disabled={locked}
            onClick={() => {
              const b = placed.length > 0 ? bounds(placed) : null;
              const start = b ? { x: snap(b.maxX + 1), y: snap(b.minY) } : { x: 0, y: STAGE.top + 2 };
              void place(placeAt(unplacedSel.map((e) => e.id), start), `Place ${unplacedSel.length} fixtures`);
            }}
          >
            <Plus /> Place on stage
          </Button>
        </div>
      )}

      {placed.length > 0 && (
        <Section title="Position">
          <div className="grid grid-cols-3 gap-1.5">
            <NumberField
              label="X m"
              value={same("x")}
              step={SNAP_STEP}
              disabled={locked}
              onCommit={(v) => setAll((p) => ({ ...p, x: v }), "Set X")}
            />
            <NumberField
              label="Y m"
              value={same("y")}
              step={SNAP_STEP}
              disabled={locked}
              onCommit={(v) => setAll((p) => ({ ...p, y: v }), "Set Y")}
            />
            <NumberField
              label="Rot °"
              value={same("rotation")}
              step={15}
              disabled={locked}
              onCommit={(v) => setAll((p) => ({ ...p, rotation: v }), "Rotate")}
            />
          </div>
          <div className="mt-1.5 flex items-center gap-1">
            <span className="mr-auto text-[10px] text-muted-foreground">Facing</span>
            {(
              [
                [0, ArrowDown, "Audience"],
                [90, ArrowLeft, "Stage right"],
                [180, ArrowUp, "Upstage"],
                [270, ArrowRight, "Stage left"],
              ] as const
            ).map(([deg, Icon, title]) => (
              <Button
                key={deg}
                size="icon-sm"
                variant={same("rotation") === deg ? "secondary" : "ghost"}
                title={`Face ${title.toLowerCase()}`}
                disabled={locked}
                onClick={() => setAll((p) => ({ ...p, rotation: deg }), "Rotate")}
              >
                <Icon />
              </Button>
            ))}
          </div>
        </Section>
      )}

      {placed.length > 1 && (
        <Section title="Arrange">
          <div className="grid grid-cols-4 gap-1">
            {(
              [
                ["left", AlignHorizontalJustifyStart, "Align left"],
                ["hcenter", AlignHorizontalJustifyCenter, "Align centres horizontally"],
                ["right", AlignHorizontalJustifyEnd, "Align right"],
                ["top", AlignVerticalJustifyStart, "Align upstage edge"],
                ["vcenter", AlignVerticalJustifyCenter, "Align centres vertically (same Y)"],
                ["bottom", AlignVerticalJustifyEnd, "Align downstage edge"],
              ] as [AlignMode, React.ElementType, string][]
            ).map(([mode, Icon, title]) => (
              <IconAction key={mode} title={title} disabled={locked} onClick={() => arrange((i) => align(i, mode), title)}>
                <Icon />
              </IconAction>
            ))}
            <IconAction
              title="Distribute evenly left to right"
              disabled={locked || placed.length < 3}
              onClick={() => arrange((i) => distribute(i, "x"), "Distribute horizontally")}
            >
              <AlignHorizontalSpaceAround />
            </IconAction>
            <IconAction
              title="Distribute evenly upstage to downstage"
              disabled={locked || placed.length < 3}
              onClick={() => arrange((i) => distribute(i, "y"), "Distribute vertically")}
            >
              <AlignVerticalSpaceAround />
            </IconAction>
          </div>
          <div className="mt-1.5 grid grid-cols-3 gap-1">
            <Button size="sm" variant="secondary" disabled={locked} title="One row, 1 m apart, by fixture number" onClick={() => arrange(row, "Arrange in a row")}>
              <Rows3 /> Row
            </Button>
            <Button size="sm" variant="secondary" disabled={locked} title="Square grid, 1 m apart, by fixture number" onClick={() => arrange(block, "Arrange in a grid")}>
              <LayoutGrid /> Grid
            </Button>
            <Button size="sm" variant="secondary" disabled={locked} title="Circle, all facing the centre" onClick={() => arrange(circle, "Arrange in a circle")}>
              <CircleDashed /> Circle
            </Button>
          </div>
        </Section>
      )}

      <div className="mt-auto flex flex-col gap-1.5">
        <Button size="sm" onClick={() => setView("program")} title="Open the programmer with this selection (F1)">
          <SlidersHorizontal /> Program selection
        </Button>
        <Button
          size="sm"
          variant="secondary"
          onClick={() => void guarded(() => ProgrammerService.Highlight(selected))}
        >
          <Lightbulb /> Highlight
        </Button>
        {placed.length > 0 && (
          <Button
            size="sm"
            variant="ghost"
            disabled={locked}
            title="Send back to the list; the fixtures stay patched (Delete)"
            onClick={() => void unplace(placed.map((p) => p.id))}
          >
            <Trash2 /> Remove from plot
          </Button>
        )}
      </div>
    </aside>
  );
}


function IconAction({ children, ...props }: React.ComponentProps<typeof Button>) {
  return (
    <Button size="icon-sm" variant="secondary" className="w-full" {...props}>
      {children}
    </Button>
  );
}

/** Number input that commits on Enter or blur; empty shows "mixed". */

function NameField({ entry }: { entry: PatchEntry }) {
  const [name, setName] = React.useState(entry.name);
  React.useEffect(() => setName(entry.name), [entry.name, entry.id]);
  const commit = () => {
    const n = name.trim();
    if (!n || n === entry.name) return setName(entry.name);
    void guarded(() => PatchService.UpdateFixture(entry.id, n, entry.universe, entry.address));
  };
  return (
    <Input
      value={name}
      className="mt-1 h-8 text-[13px] font-semibold"
      onChange={(e) => setName(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === "Enter") (e.target as HTMLInputElement).blur();
        if (e.key === "Escape") {
          setName(entry.name);
          (e.target as HTMLInputElement).blur();
        }
      }}
    />
  );
}

function Shortcuts() {
  const rows: [string, string][] = [
    ["Drag", "move (snaps; Alt = free)"],
    ["Shift / Ctrl+click", "add / remove"],
    ["Drag empty space", "box-select"],
    ["Arrows", "nudge 5 cm (Shift = 50 cm)"],
    ["R / Shift+R", "rotate ±45°"],
    ["Delete", "remove from plot"],
    ["Ctrl+A / Esc", "select all / none"],
    ["Ctrl+Z / Ctrl+Shift+Z", "undo / redo"],
    ["Wheel", "zoom"],
    ["Space+drag, right-drag", "pan"],
    ["F / double-click", "zoom to fit"],
    ["L", "lock layout"],
  ];
  return (
    <div className="mt-2 flex flex-col gap-1.5">
      <div className="text-[10px] font-bold uppercase tracking-widest">Shortcuts</div>
      {rows.map(([k, v]) => (
        <div key={k} className="flex flex-col">
          <span className="font-mono text-[10px] text-foreground/80">{k}</span>
          <span>{v}</span>
        </div>
      ))}
    </div>
  );
}

/* ============================================================ shortcuts */

function useStageShortcuts() {
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && (t.closest("input, textarea, select, [contenteditable=true]") || t.closest("[role=dialog]"))) return;
      if (document.querySelector("[role=dialog]")) return;

      const cs = useConsole.getState();
      const st = useStage.getState();
      const mod = e.ctrlKey || e.metaKey;
      const key = e.key.toLowerCase();
      const sel = placedOf(cs.patch, cs.selected);

      if (mod && key === "z") void (e.shiftKey ? st.redo() : st.undo());
      else if (mod && key === "y") void st.redo();
      else if (mod && key === "a") cs.select(cs.patch.filter((p) => p.layout).map((p) => p.id));
      else if (mod) return;
      else if (e.key === "Escape") cs.select([]);
      else if (key === "f") st.requestFit();
      else if (key === "l") st.setLocked(!st.locked);
      else if (key === "+" || key === "=") zoomCentre(1.25);
      else if (key === "-") zoomCentre(1 / 1.25);
      else if (st.locked || sel.length === 0) return;
      else if (e.key === "Delete" || e.key === "Backspace") void st.unplace(sel.map((p) => p.id));
      else if (key === "r") {
        const d = e.shiftKey ? -45 : 45;
        void st.place(
          sel.map((p) => ({ ...p, rotation: p.rotation + d })),
          "Rotate",
        );
      } else if (e.key.startsWith("Arrow")) {
        const n = e.shiftKey ? 0.5 : 0.05;
        const [dx, dy] = { ArrowLeft: [-n, 0], ArrowRight: [n, 0], ArrowUp: [0, -n], ArrowDown: [0, n] }[e.key] ?? [0, 0];
        void st.place(
          sel.map((p) => ({ ...p, x: p.x + dx, y: p.y + dy })),
          "Nudge",
        );
      } else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}

function zoomCentre(factor: number) {
  const st = useStage.getState();
  const vp = st.viewport;
  const svg = document.querySelector<SVGSVGElement>("svg[data-stage-canvas]");
  if (!vp || !svg) return;
  const r = svg.getBoundingClientRect();
  const scale = clamp(vp.scale * factor, MIN_SCALE, MAX_SCALE);
  const k = scale / vp.scale;
  const cx = r.width / 2;
  const cy = r.height / 2;
  st.setViewport({ scale, ox: cx - (cx - vp.ox) * k, oy: cy - (cy - vp.oy) * k });
}

/* ================================================================ utils */

function useSpaceHeld() {
  const held = React.useRef(false);
  const [, force] = React.useReducer((x: number) => x + 1, 0);
  React.useEffect(() => {
    const down = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (e.code !== "Space" || t?.closest("input, textarea, button")) return;
      e.preventDefault();
      if (!held.current) {
        held.current = true;
        force();
      }
    };
    const up = (e: KeyboardEvent) => {
      if (e.code === "Space" && held.current) {
        held.current = false;
        force();
      }
    };
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    return () => {
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
    };
  }, []);
  return held;
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const isMultiple = (v: number, m: number) => Math.abs(v / m - Math.round(v / m)) < 1e-6;
const fmt = (v: number) => `${v >= 0 ? " " : "−"}${Math.abs(v).toFixed(2)} m`;
