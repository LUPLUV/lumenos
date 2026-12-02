import * as React from "react";
import { Crosshair, MapPin, Save, Target } from "lucide-react";
import { ColorWheelSwatch, PrismIcon, RotationModeIcon } from "@/components/CapabilityIcons";
import { Fader } from "@/components/Fader";
import { Button } from "@/components/ui/button";
import { ChannelType, PresetService, PresetType, type Capability, type Look, type PatchEntry } from "@/lib/api";
import { SWATCHES, cctToHex, channelTypeColor, channelTypeShort } from "@/lib/colors";
import { cn } from "@/lib/utils";
import { attempt, useConsole } from "@/store/console";
import { capSet, commonAttr, useProgrammer, type Cap } from "@/store/programmer";
import { useVisualizer } from "@/store/visualizer";
import { AttrSlider, Chip, EncoderSection } from "./controls";

/** Union of the semantic capabilities of the selected fixtures. */
export function useSelectionCaps(): { entries: PatchEntry[]; caps: Set<Cap> } {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  return React.useMemo(() => {
    const byId = new Map(patch.map((p) => [p.id, p]));
    const entries = selected.map((id) => byId.get(id)).filter((p): p is PatchEntry => !!p);
    const caps = new Set<Cap>();
    for (const e of entries) for (const c of capSet(e.caps ?? [])) caps.add(c);
    return { entries, caps };
  }, [patch, selected]);
}

function useAttr<K extends keyof Look>(key: K) {
  const selected = useConsole((s) => s.selected);
  return useProgrammer((s) => commonAttr(s.fixtures, selected, key));
}

const num = (v: unknown): number | "mixed" | undefined => (typeof v === "number" || v === "mixed" ? v : undefined);

/** Attribute encoders for the selection; only what the fixtures support. */
export function Encoders() {
  const { entries, caps } = useSelectionCaps();
  if (entries.length === 0) {
    return (
      <div className="flex flex-1 items-center justify-center rounded-md border border-dashed border-border p-6 text-center text-[12px] text-muted-foreground">
        Select fixtures or a group to control them.
      </div>
    );
  }
  const hasBeamExtras = entries.some((e) =>
    (e.channels ?? []).some(
      (c) =>
        c.type === ChannelType.TypeGoboRotation ||
        c.type === ChannelType.TypePrism ||
        c.type === ChannelType.TypePrismRotation,
    ),
  );
  return (
    <div className="grid min-h-0 grid-cols-1 content-start gap-2 overflow-y-auto pr-0.5 lg:grid-cols-2">
      {caps.has("dimmer") && <IntensitySection />}
      {caps.has("color") && <ColorSection entries={entries} />}
      {caps.has("pantilt") && <PositionSection />}
      {(caps.has("zoom") ||
        caps.has("focus") ||
        caps.has("iris") ||
        caps.has("frost") ||
        caps.has("strobe") ||
        caps.has("gobo") ||
        hasBeamExtras) && <BeamSection caps={caps} entries={entries} />}
    </div>
  );
}

function IntensitySection() {
  const dimmer = num(useAttr("dimmer"));
  const setLook = useProgrammer((s) => s.setLook);
  const highlight = useProgrammer((s) => s.highlight);
  return (
    <EncoderSection title="Intensity" modified={dimmer !== undefined}>
      <div className="flex items-end gap-3">
        <Fader
          value={typeof dimmer === "number" ? dimmer : undefined}
          onChange={(v) => setLook({ dimmer: v })}
          label="Dimmer"
          sublabel={dimmer === "mixed" ? "mixed" : undefined}
          height={150}
          width={56}
        />
        <div className="flex flex-col gap-1">
          {[1, 0.75, 0.5, 0.25, 0].map((v) => (
            <Chip key={v} active={dimmer === v} onClick={() => setLook({ dimmer: v })}>
              {v === 1 ? "FULL" : v === 0 ? "OUT" : `${v * 100}%`}
            </Chip>
          ))}
          <Button size="sm" variant="secondary" className="mt-1" onClick={() => void highlight()}>
            Highlight
          </Button>
        </div>
      </div>
    </EncoderSection>
  );
}

function ColorSection({ entries }: { entries: PatchEntry[] }) {
  const color = useAttr("color");
  const cct = num(useAttr("cct"));
  const setLook = useProgrammer((s) => s.setLook);
  const setChannel = useProgrammer((s) => s.setChannel);
  const setCellColor = useProgrammer((s) => s.setCellColor);
  const current =
    typeof color === "string" && color !== "mixed" ? color : typeof cct === "number" ? cctToHex(cct) : undefined;
  const cctNorm = typeof cct === "number" ? (cct - 2000) / 8000 : cct;

  // Multi-cell matrix info for selected fixtures.
  const multiCell = React.useMemo(() => {
    const first = entries.find((e) => (e.cellCount ?? 0) > 1);
    if (!first || !first.cellCount) return null;
    const cols = first.matrix?.cols || first.cellCount;
    const rows = first.matrix?.rows || 1;
    const fixtureIds = entries.filter((e) => (e.cellCount ?? 0) > 1).map((e) => e.id);
    return { first, count: first.cellCount, cols, rows, fixtureIds };
  }, [entries]);

  // Empty array = "All" (whole fixture mode).
  const [selectedCells, setSelectedCells] = React.useState<number[]>([]);
  const [gradStart, setGradStart] = React.useState("#ff1515");
  const [gradEnd, setGradEnd] = React.useState("#1a40ff");

  React.useEffect(() => {
    setSelectedCells([]);
  }, [multiCell?.first.id, multiCell?.count]);

  const applyColor = (hex: string) => {
    if (multiCell && selectedCells.length > 0) {
      setCellColor(selectedCells, hex, multiCell.fixtureIds);
    } else {
      setLook({ color: hex });
    }
  };

  const applyGradient = () => {
    if (!multiCell) return;
    const parse = (h: string) => [
      parseInt(h.slice(1, 3), 16),
      parseInt(h.slice(3, 5), 16),
      parseInt(h.slice(5, 7), 16),
    ];
    const [r1, g1, b1] = parse(gradStart);
    const [r2, g2, b2] = parse(gradEnd);
    const toHex = (r: number, g: number, b: number) =>
      `#${[r, g, b].map((x) => Math.max(0, Math.min(255, Math.round(x))).toString(16).padStart(2, "0")).join("")}`;
    const n = multiCell.count;
    for (let c = 1; c <= n; c++) {
      const t = n > 1 ? (c - 1) / (n - 1) : 0;
      const hex = toHex(r1 + (r2 - r1) * t, g1 + (g2 - g1) * t, b1 + (b2 - b1) * t);
      setCellColor([c], hex, multiCell.fixtureIds);
    }
  };

  const wheelInfo = React.useMemo(() => {
    const fixtureIds: number[] = [];
    let channelName = "";
    let caps: Capability[] = [];
    let firstFixtureId = 0;
    for (const e of entries) {
      const ch = (e.channels ?? []).find((c) => c.type === ChannelType.TypeColorWheel);
      if (ch && (ch.capabilities?.length ?? 0) > 0) {
        fixtureIds.push(e.id);
        if (caps.length === 0) {
          channelName = ch.name;
          caps = ch.capabilities ?? [];
          firstFixtureId = e.id;
        }
      }
    }
    return caps.length > 0 ? { fixtureIds, channelName, caps, firstFixtureId } : null;
  }, [entries]);

  const rawWheel = useProgrammer((s) =>
    wheelInfo ? s.fixtures[wheelInfo.firstFixtureId]?.raw?.[wheelInfo.channelName] : undefined,
  );
  const rawWheelDmx = rawWheel !== undefined ? Math.round(rawWheel * 255) : -1;
  const activeScrollCap = React.useMemo(() => {
    if (!wheelInfo || rawWheelDmx < 0) return null;
    return (
      wheelInfo.caps.find(
        (c) =>
          (c.wheelMode === "scroll_cw" || c.wheelMode === "scroll_ccw") &&
          rawWheelDmx >= c.from &&
          rawWheelDmx <= c.to,
      ) ?? null
    );
  }, [wheelInfo, rawWheelDmx]);

  const savePalette = () => {
    if (!current) return;
    const name = window.prompt("Name of the colour palette", current.toUpperCase());
    if (name === null) return;
    const look: Look = typeof cct === "number" && !color ? { cct } : { color: current };
    void attempt(
      () => PresetService.SavePreset({ id: 0, name, type: PresetType.PresetColor, look, fixtures: [], values: [] }),
      "Palette saved",
    );
  };

  return (
    <EncoderSection
      title="Color"
      modified={color !== undefined || cct !== undefined}
      actions={
        <Button
          size="sm"
          variant="ghost"
          disabled={!current}
          title="Save as a colour palette (works on any fixture)"
          onClick={savePalette}
        >
          <Save /> Palette
        </Button>
      }
    >
      <div className="flex gap-2.5">
        <div className="grid grid-cols-6 gap-1">
          {SWATCHES.map((c) => (
            <button
              key={c}
              title={c}
              onClick={() => applyColor(c)}
              className={cn(
                "size-6 cursor-pointer rounded-sm border transition-transform hover:scale-110",
                current?.toLowerCase() === c ? "border-foreground ring-1 ring-foreground" : "border-black/40",
              )}
              style={{ background: c, boxShadow: `0 0 6px ${c}55` }}
            />
          ))}
        </div>
        <div className="flex flex-1 flex-col gap-2">
          <label className="flex items-center gap-2">
            <input
              type="color"
              value={current ?? "#ffffff"}
              onChange={(e) => applyColor(e.target.value)}
              className="h-10 w-14 cursor-pointer rounded-sm border border-border bg-transparent"
            />
            <span className="font-mono text-[11px] text-muted-foreground">
              {selectedCells.length > 0
                ? `${selectedCells.length} Pixel`
                : color === "mixed"
                  ? "mixed"
                  : (current?.toUpperCase() ?? "—")}
            </span>
          </label>
          <AttrSlider
            label="CCT"
            value={cctNorm}
            onChange={(v) => setLook({ cct: Math.round(2000 + v * 8000) })}
            format={(v) => `${Math.round(2000 + v * 8000)}K`}
            color="linear-gradient(90deg, #ff9329, #fff4e5, #c9e2ff)"
          />
        </div>
      </div>
      {multiCell && (
        <PixelMatrixPanel
          entry={multiCell.first}
          count={multiCell.count}
          cols={multiCell.cols}
          selectedCells={selectedCells}
          onSelectCells={setSelectedCells}
          gradStart={gradStart}
          gradEnd={gradEnd}
          onGradStart={setGradStart}
          onGradEnd={setGradEnd}
          onApplyGradient={applyGradient}
        />
      )}
      {wheelInfo && (
        <div className="mt-2 border-t border-border/70 pt-2">
          <div className="mb-1 text-[9.5px] font-bold uppercase tracking-wider text-muted-foreground">
            Color Wheel
          </div>
          <div className="flex flex-wrap gap-1">
            {wheelInfo.caps.map((cap, idx) => {
              const mode = cap.wheelMode || (cap.color2 ? "split" : cap.color ? "solid" : "scroll_cw");
              const isSolid = mode === "solid" && Boolean(cap.color);
              const isRawActive = rawWheelDmx >= cap.from && rawWheelDmx <= cap.to;
              const isSelected = isSolid
                ? rawWheel === undefined && current?.toLowerCase() === cap.color?.toLowerCase()
                : isRawActive;
              const mid = (cap.from + cap.to) / 2 / 255;
              return (
                <button
                  key={idx}
                  type="button"
                  title={`${cap.description} (DMX ${cap.from}–${cap.to})`}
                  onClick={() => {
                    if (isSolid && cap.color) {
                      setLook({ color: cap.color });
                    } else {
                      setChannel(wheelInfo.channelName, mid, wheelInfo.fixtureIds);
                    }
                  }}
                  className={cn(
                    "flex cursor-pointer items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[10px] transition-colors",
                    isSelected
                      ? "border-primary bg-primary/15 text-foreground"
                      : "border-border bg-background text-muted-foreground hover:border-muted-foreground/60 hover:text-foreground",
                  )}
                >
                  <ColorWheelSwatch cap={cap} size={13} />
                  <span className="max-w-24 truncate">{cap.description || `Slot ${idx + 1}`}</span>
                </button>
              );
            })}
          </div>
          {activeScrollCap && activeScrollCap.to > activeScrollCap.from && (
            <div className="mt-1.5">
              <AttrSlider
                label={activeScrollCap.wheelMode === "scroll_ccw" ? "Scroll CCW" : "Scroll CW"}
                value={(rawWheelDmx - activeScrollCap.from) / (activeScrollCap.to - activeScrollCap.from)}
                onChange={(v) => {
                  const dmx = activeScrollCap.from + v * (activeScrollCap.to - activeScrollCap.from);
                  setChannel(wheelInfo.channelName, dmx / 255, wheelInfo.fixtureIds);
                }}
                format={(v) => `${Math.round(v * 100)}%`}
              />
            </div>
          )}
        </div>
      )}
    </EncoderSection>
  );
}

function PixelMatrixPanel({
  entry,
  count,
  cols,
  selectedCells,
  onSelectCells,
  gradStart,
  gradEnd,
  onGradStart,
  onGradEnd,
  onApplyGradient,
}: {
  entry: PatchEntry;
  count: number;
  cols: number;
  selectedCells: number[];
  onSelectCells: (cells: number[]) => void;
  gradStart: string;
  gradEnd: string;
  onGradStart: (hex: string) => void;
  onGradEnd: (hex: string) => void;
  onApplyGradient: () => void;
}) {
  const dmx = useConsole((s) => s.dmx[entry.universe]);
  const allCells = React.useMemo(() => Array.from({ length: count }, (_, i) => i + 1), [count]);
  const selSet = React.useMemo(() => new Set(selectedCells), [selectedCells]);

  const cellBg = (cell: number): string => {
    if (!dmx) return "#111318";
    let r = 0,
      g = 0,
      b = 0,
      w = 0;
    for (const ch of entry.channels ?? []) {
      if (ch.cell !== cell) continue;
      const v = dmx[entry.address - 1 + ch.offset] ?? 0;
      if (ch.type === ChannelType.TypeRed) r = v;
      else if (ch.type === ChannelType.TypeGreen) g = v;
      else if (ch.type === ChannelType.TypeBlue) b = v;
      else if (ch.type === ChannelType.TypeWhite) w = v;
    }
    const R = Math.min(255, r + w);
    const G = Math.min(255, g + w);
    const B = Math.min(255, b + w);
    return `rgb(${R}, ${G}, ${B})`;
  };

  const toggle = (c: number) => {
    if (selSet.has(c)) onSelectCells(selectedCells.filter((x) => x !== c));
    else onSelectCells([...selectedCells, c].sort((a, b) => a - b));
  };

  return (
    <div className="mt-2 space-y-1.5 border-t border-border/70 pt-2">
      <div className="flex flex-wrap items-center gap-1">
        <span className="mr-1 text-[9.5px] font-bold uppercase tracking-wider text-muted-foreground">
          Pixels ({count})
        </span>
        <Chip active={selectedCells.length === 0} onClick={() => onSelectCells([])}>
          Alle
        </Chip>
        <Chip onClick={() => onSelectCells(allCells.filter((c) => c % 2 === 1))}>Ungerade</Chip>
        <Chip onClick={() => onSelectCells(allCells.filter((c) => c % 2 === 0))}>Gerade</Chip>
        <Chip onClick={() => onSelectCells(allCells.slice(0, Math.ceil(count / 2)))}>1. Hälfte</Chip>
        <Chip onClick={() => onSelectCells(allCells.slice(Math.ceil(count / 2)))}>2. Hälfte</Chip>
        {selectedCells.length > 0 && (
          <Chip onClick={() => onSelectCells(allCells.filter((c) => !selSet.has(c)))}>Invert</Chip>
        )}
      </div>

      <div
        className="grid gap-1"
        style={{ gridTemplateColumns: `repeat(${Math.min(cols, 12)}, minmax(0, 1fr))` }}
      >
        {allCells.map((c) => {
          const active = selSet.has(c);
          return (
            <button
              key={c}
              type="button"
              onClick={() => toggle(c)}
              title={`Pixel ${c} (klicken zum An-/Abwählen)`}
              className={cn(
                "flex h-7 cursor-pointer items-center justify-center rounded-sm border font-mono text-[10px] font-bold transition-transform hover:scale-105",
                active ? "border-primary ring-1 ring-primary" : "border-border",
              )}
              style={{
                background: cellBg(c),
                textShadow: "0 1px 2px rgba(0,0,0,0.85)",
                color: "#fff",
              }}
            >
              {c}
            </button>
          );
        })}
      </div>

      <div className="flex items-center gap-1.5 pt-0.5 text-[10px] text-muted-foreground">
        <span className="font-semibold uppercase tracking-wider">Verlauf</span>
        <input
          type="color"
          value={gradStart}
          onChange={(e) => onGradStart(e.target.value)}
          className="h-5 w-7 cursor-pointer rounded-sm border border-border bg-transparent"
          title="Startfarbe"
        />
        <span>→</span>
        <input
          type="color"
          value={gradEnd}
          onChange={(e) => onGradEnd(e.target.value)}
          className="h-5 w-7 cursor-pointer rounded-sm border border-border bg-transparent"
          title="Endfarbe"
        />
        <Button type="button" size="sm" variant="secondary" className="ml-auto h-5 px-2 text-[10px]" onClick={onApplyGradient}>
          Anwenden
        </Button>
      </div>
    </div>
  );
}

function PositionSection() {
  const pan = num(useAttr("pan"));
  const tilt = num(useAttr("tilt"));
  const target = useAttr("target");
  const setLook = useProgrammer((s) => s.setLook);
  const aimAtPOI = useProgrammer((s) => s.aimAtPOI);
  const pois = useConsole((s) => s.stage?.pois ?? []);
  const aimMode = useVisualizer((s) => s.aimMode);
  const setAimMode = useVisualizer((s) => s.setAimMode);
  const targetName =
    target && target !== "mixed"
      ? target.poi
        ? (pois.find((p) => p.id === target.poi)?.name ?? `POI ${target.poi}`)
        : target.point
          ? `${target.point.x.toFixed(2)}, ${target.point.y.toFixed(2)}, ${target.point.z.toFixed(2)} m`
          : undefined
      : target === "mixed"
        ? "mixed targets"
        : undefined;

  return (
    <EncoderSection
      title="Position"
      modified={pan !== undefined || tilt !== undefined || target !== undefined}
      actions={
        <Button
          size="sm"
          variant={aimMode ? "secondary" : "ghost"}
          className={cn(aimMode && "text-primary")}
          title="Click in 3D to aim: click the stage in the 3D view to point the selection there"
          onClick={() => setAimMode(!aimMode)}
        >
          <Crosshair /> Aim in 3D
        </Button>
      }
    >
      <div className="flex gap-3">
        <PanTiltPad
          pan={typeof pan === "number" ? pan : undefined}
          tilt={typeof tilt === "number" ? tilt : undefined}
          onChange={(p, t) => setLook({ pan: p, tilt: t })}
        />
        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          {targetName && (
            <div className="flex items-center gap-1 rounded-sm border border-info/30 bg-info/10 px-1.5 py-1 text-[10px] text-info">
              <Target className="size-3 shrink-0" />
              <span className="truncate">Aimed at {targetName}</span>
            </div>
          )}
          <AttrSlider
            label="Pan"
            value={pan}
            onChange={(v) => setLook({ pan: v, tilt: typeof tilt === "number" ? tilt : 0.5 })}
          />
          <AttrSlider
            label="Tilt"
            value={tilt}
            onChange={(v) => setLook({ tilt: v, pan: typeof pan === "number" ? pan : 0.5 })}
          />
          <div className="flex flex-wrap gap-1">
            <Chip onClick={() => setLook({ pan: 0.5, tilt: 0.5 })}>Centre</Chip>
            {pois.slice(0, 6).map((p) => (
              <Chip
                key={p.id}
                active={target !== "mixed" && target?.poi === p.id}
                onClick={() => void aimAtPOI(p.id)}
                title={`Aim at ${p.name}`}
              >
                <MapPin className="mr-0.5 inline size-2.5" />
                {p.name}
              </Chip>
            ))}
          </div>
        </div>
      </div>
    </EncoderSection>
  );
}

/** 2D pan/tilt pad. Drag sets both; Shift drags 10× finer (relative). */
function PanTiltPad({
  pan,
  tilt,
  onChange,
}: {
  pan?: number;
  tilt?: number;
  onChange: (pan: number, tilt: number) => void;
}) {
  const ref = React.useRef<HTMLDivElement>(null);
  const drag = React.useRef<{ x: number; y: number; pan: number; tilt: number } | null>(null);
  const [local, setLocal] = React.useState<[number, number] | null>(null);
  const shown = local ?? (pan !== undefined || tilt !== undefined ? [pan ?? 0.5, tilt ?? 0.5] : null);

  const emit = (p: number, t: number) => {
    const c: [number, number] = [Math.max(0, Math.min(1, p)), Math.max(0, Math.min(1, t))];
    setLocal(c);
    onChange(c[0], c[1]);
  };
  const abs = (e: React.PointerEvent) => {
    const r = ref.current!.getBoundingClientRect();
    return [(e.clientX - r.left) / r.width, 1 - (e.clientY - r.top) / r.height] as const;
  };
  return (
    <div
      ref={ref}
      className="relative size-[132px] shrink-0 cursor-crosshair touch-none rounded-md border border-border bg-fader-track"
      onPointerDown={(e) => {
        (e.target as HTMLElement).setPointerCapture(e.pointerId);
        const [p, t] = e.shiftKey && shown ? shown : abs(e);
        drag.current = { x: e.clientX, y: e.clientY, pan: p, tilt: t };
        if (!e.shiftKey) emit(p, t);
      }}
      onPointerMove={(e) => {
        const d = drag.current;
        if (!d) return;
        if (e.shiftKey) {
          const r = ref.current!.getBoundingClientRect();
          emit(d.pan + ((e.clientX - d.x) / r.width) * 0.1, d.tilt - ((e.clientY - d.y) / r.height) * 0.1);
        } else emit(...abs(e));
      }}
      onPointerUp={() => {
        drag.current = null;
        setLocal(null);
      }}
      title="Pan ↔ / Tilt ↕ (Shift: fine)"
    >
      <div className="absolute inset-y-0 left-1/2 w-px bg-border" />
      <div className="absolute inset-x-0 top-1/2 h-px bg-border" />
      {shown && (
        <div
          className="absolute size-3 -translate-x-1/2 translate-y-1/2 rounded-full border-2 border-primary bg-primary/40 shadow-[0_0_8px_var(--primary)]"
          style={{ left: `${shown[0] * 100}%`, bottom: `${shown[1] * 100}%` }}
        />
      )}
      <span className="absolute bottom-0.5 left-1 font-mono text-[8px] text-muted-foreground/60">PAN</span>
      <span className="absolute top-0.5 left-1 font-mono text-[8px] text-muted-foreground/60">TILT</span>
    </div>
  );
}

function BeamSection({ caps, entries }: { caps: Set<Cap>; entries: PatchEntry[] }) {
  const setLook = useProgrammer((s) => s.setLook);
  const setChannel = useProgrammer((s) => s.setChannel);
  const zoom = num(useAttr("zoom"));
  const focus = num(useAttr("focus"));
  const iris = num(useAttr("iris"));
  const frost = num(useAttr("frost"));
  const gobo = num(useAttr("gobo"));
  const strobe = num(useAttr("strobe"));

  const goboCaps = React.useMemo(() => {
    for (const e of entries) {
      const ch = (e.channels ?? []).find((c) => c.type === ChannelType.TypeGobo);
      if (ch && (ch.capabilities?.length ?? 0) > 0) {
        return ch.capabilities ?? [];
      }
    }
    return [];
  }, [entries]);

  const goboRotInfo = React.useMemo(() => {
    const fixtureIds: number[] = [];
    let channelName = "";
    let capsList: Capability[] = [];
    let firstFixtureId = 0;
    for (const e of entries) {
      const ch = (e.channels ?? []).find((c) => c.type === ChannelType.TypeGoboRotation);
      if (ch) {
        fixtureIds.push(e.id);
        if (!channelName) {
          channelName = ch.name;
          capsList = ch.capabilities ?? [];
          firstFixtureId = e.id;
        }
      }
    }
    return fixtureIds.length > 0 ? { fixtureIds, channelName, caps: capsList, firstFixtureId } : null;
  }, [entries]);

  const prismInfo = React.useMemo(() => {
    const fixtureIds: number[] = [];
    let channelName = "";
    let capsList: Capability[] = [];
    let firstFixtureId = 0;
    for (const e of entries) {
      const ch = (e.channels ?? []).find((c) => c.type === ChannelType.TypePrism);
      if (ch) {
        fixtureIds.push(e.id);
        if (!channelName) {
          channelName = ch.name;
          capsList = ch.capabilities ?? [];
          firstFixtureId = e.id;
        }
      }
    }
    return fixtureIds.length > 0 ? { fixtureIds, channelName, caps: capsList, firstFixtureId } : null;
  }, [entries]);

  const prismRotInfo = React.useMemo(() => {
    const fixtureIds: number[] = [];
    let channelName = "";
    let capsList: Capability[] = [];
    let firstFixtureId = 0;
    for (const e of entries) {
      const ch = (e.channels ?? []).find((c) => c.type === ChannelType.TypePrismRotation);
      if (ch) {
        fixtureIds.push(e.id);
        if (!channelName) {
          channelName = ch.name;
          capsList = ch.capabilities ?? [];
          firstFixtureId = e.id;
        }
      }
    }
    return fixtureIds.length > 0 ? { fixtureIds, channelName, caps: capsList, firstFixtureId } : null;
  }, [entries]);

  const rawGoboRot = useProgrammer((s) =>
    goboRotInfo ? s.fixtures[goboRotInfo.firstFixtureId]?.raw?.[goboRotInfo.channelName] : undefined,
  );
  const rawPrism = useProgrammer((s) =>
    prismInfo ? s.fixtures[prismInfo.firstFixtureId]?.raw?.[prismInfo.channelName] : undefined,
  );
  const rawPrismRot = useProgrammer((s) =>
    prismRotInfo ? s.fixtures[prismRotInfo.firstFixtureId]?.raw?.[prismRotInfo.channelName] : undefined,
  );
  const any =
    [zoom, focus, iris, frost, gobo, strobe].some((v) => v !== undefined) ||
    rawGoboRot !== undefined ||
    rawPrism !== undefined ||
    rawPrismRot !== undefined;

  const goboRotDmx = rawGoboRot !== undefined ? Math.round(rawGoboRot * 255) : -1;
  const activeGoboRotCap = React.useMemo(() => {
    if (!goboRotInfo || goboRotDmx < 0) return null;
    return goboRotInfo.caps.find((c) => goboRotDmx >= c.from && goboRotDmx <= c.to) ?? null;
  }, [goboRotInfo, goboRotDmx]);

  const prismRotDmx = rawPrismRot !== undefined ? Math.round(rawPrismRot * 255) : -1;
  const activePrismRotCap = React.useMemo(() => {
    if (!prismRotInfo || prismRotDmx < 0) return null;
    return prismRotInfo.caps.find((c) => prismRotDmx >= c.from && prismRotDmx <= c.to) ?? null;
  }, [prismRotInfo, prismRotDmx]);

  const goboDmx = typeof gobo === "number" ? Math.round(gobo * 255) : -1;
  const activeGoboDynamicCap = React.useMemo(() => {
    if (goboDmx < 0) return null;
    return (
      goboCaps.find(
        (c) =>
          (c.rotationMode === "shake" || c.rotationMode === "cw" || c.rotationMode === "ccw") &&
          goboDmx >= c.from &&
          goboDmx <= c.to,
      ) ?? null
    );
  }, [goboCaps, goboDmx]);

  return (
    <EncoderSection title="Beam" modified={any}>
      <div className="flex flex-col gap-1.5">
        {caps.has("zoom") && <AttrSlider label="Zoom" value={zoom} onChange={(v) => setLook({ zoom: v })} />}
        {caps.has("focus") && <AttrSlider label="Focus" value={focus} onChange={(v) => setLook({ focus: v })} />}
        {caps.has("iris") && <AttrSlider label="Iris" value={iris} onChange={(v) => setLook({ iris: v })} />}
        {caps.has("frost") && <AttrSlider label="Frost" value={frost} onChange={(v) => setLook({ frost: v })} />}
        {caps.has("gobo") && (
          <div className="flex flex-col gap-1.5">
            <AttrSlider label="Gobo" value={gobo} onChange={(v) => setLook({ gobo: v })} />
            {goboCaps.length > 0 && (
              <div className="flex flex-wrap gap-1 pt-0.5">
                {goboCaps.map((cap, idx) => {
                  const mid = (cap.from + cap.to) / 2 / 255;
                  const active = goboDmx >= cap.from && goboDmx <= cap.to;
                  return (
                    <button
                      key={idx}
                      type="button"
                      title={`${cap.description} (DMX ${cap.from}–${cap.to})`}
                      onClick={() => setLook({ gobo: mid })}
                      className={cn(
                        "flex cursor-pointer items-center gap-1.5 rounded-sm border px-1.5 py-1 text-[10px] transition-colors",
                        active
                          ? "border-primary bg-primary/15 text-foreground"
                          : "border-border bg-background text-muted-foreground hover:border-muted-foreground/60 hover:text-foreground",
                      )}
                    >
                      {cap.image ? (
                        <img
                          src={cap.image}
                          alt={cap.description}
                          className="size-5 shrink-0 rounded-xs border border-border/60 bg-black object-contain"
                        />
                      ) : cap.rotationMode ? (
                        <RotationModeIcon mode={cap.rotationMode} />
                      ) : (
                        <span className="flex size-5 shrink-0 items-center justify-center rounded-xs border border-border/60 bg-black/60 font-mono text-[8.5px]">
                          {idx === 0 ? "○" : idx}
                        </span>
                      )}
                      <span className="max-w-20 truncate">{cap.description || `Gobo ${idx + 1}`}</span>
                    </button>
                  );
                })}
              </div>
            )}
            {activeGoboDynamicCap && activeGoboDynamicCap.to > activeGoboDynamicCap.from && (
              <AttrSlider
                label={activeGoboDynamicCap.rotationMode === "shake" ? "Shake Speed" : "Wheel Speed"}
                value={(goboDmx - activeGoboDynamicCap.from) / (activeGoboDynamicCap.to - activeGoboDynamicCap.from)}
                onChange={(v) => {
                  const dmx = activeGoboDynamicCap.from + v * (activeGoboDynamicCap.to - activeGoboDynamicCap.from);
                  setLook({ gobo: dmx / 255 });
                }}
                format={(v) => `${Math.round(v * 100)}%`}
              />
            )}
          </div>
        )}
        {goboRotInfo && (
          <div className="flex flex-col gap-1 border-t border-border/60 pt-1.5">
            <AttrSlider
              label="Gobo Rot"
              value={rawGoboRot}
              onChange={(v) => setChannel(goboRotInfo.channelName, v, goboRotInfo.fixtureIds)}
            />
            {goboRotInfo.caps.length > 0 && (
              <div className="flex flex-wrap gap-1">
                {goboRotInfo.caps.map((cap, idx) => {
                  const mid = (cap.from + cap.to) / 2 / 255;
                  const active = goboRotDmx >= cap.from && goboRotDmx <= cap.to;
                  return (
                    <button
                      key={idx}
                      type="button"
                      title={`${cap.description} (DMX ${cap.from}–${cap.to})`}
                      onClick={() => setChannel(goboRotInfo.channelName, mid, goboRotInfo.fixtureIds)}
                      className={cn(
                        "flex cursor-pointer items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[10px] transition-colors",
                        active
                          ? "border-primary bg-primary/15 text-foreground"
                          : "border-border bg-background text-muted-foreground hover:border-muted-foreground/60 hover:text-foreground",
                      )}
                    >
                      <RotationModeIcon mode={cap.rotationMode} />
                      <span className="max-w-24 truncate">{cap.description || cap.rotationMode || `Rot ${idx + 1}`}</span>
                    </button>
                  );
                })}
              </div>
            )}
            {activeGoboRotCap &&
              activeGoboRotCap.rotationMode !== "stop" &&
              activeGoboRotCap.to > activeGoboRotCap.from && (
                <AttrSlider
                  label={activeGoboRotCap.rotationMode === "index" ? "Winkel" : "Speed"}
                  value={(goboRotDmx - activeGoboRotCap.from) / (activeGoboRotCap.to - activeGoboRotCap.from)}
                  onChange={(v) => {
                    const dmx = activeGoboRotCap.from + v * (activeGoboRotCap.to - activeGoboRotCap.from);
                    setChannel(goboRotInfo.channelName, dmx / 255, goboRotInfo.fixtureIds);
                  }}
                  format={(v) =>
                    activeGoboRotCap.rotationMode === "index"
                      ? `${Math.round(v * 360)}°`
                      : `${Math.round(v * 100)}%`
                  }
                />
              )}
          </div>
        )}
        {prismInfo && (
          <div className="flex flex-col gap-1 border-t border-border/60 pt-1.5">
            <AttrSlider
              label="Prism"
              value={rawPrism}
              onChange={(v) => setChannel(prismInfo.channelName, v, prismInfo.fixtureIds)}
            />
            {prismInfo.caps.length > 0 && (
              <div className="flex flex-wrap gap-1">
                {prismInfo.caps.map((cap, idx) => {
                  const mid = (cap.from + cap.to) / 2 / 255;
                  const prismDmx = rawPrism !== undefined ? Math.round(rawPrism * 255) : -1;
                  const active = prismDmx >= cap.from && prismDmx <= cap.to;
                  return (
                    <button
                      key={idx}
                      type="button"
                      title={`${cap.description} (DMX ${cap.from}–${cap.to})`}
                      onClick={() => setChannel(prismInfo.channelName, mid, prismInfo.fixtureIds)}
                      className={cn(
                        "flex cursor-pointer items-center gap-1.5 rounded-sm border px-1.5 py-1 text-[10px] transition-colors",
                        active
                          ? "border-primary bg-primary/15 text-foreground"
                          : "border-border bg-background text-muted-foreground hover:border-muted-foreground/60 hover:text-foreground",
                      )}
                    >
                      <PrismIcon cap={cap} size={20} />
                      <span className="max-w-24 truncate">
                        {cap.description || (cap.prismFacets ? `${cap.prismFacets}× ${cap.prismKind}` : `Prism ${idx + 1}`)}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        )}
        {prismRotInfo && (
          <div className="flex flex-col gap-1 border-t border-border/60 pt-1.5">
            <AttrSlider
              label="Prism Rot"
              value={rawPrismRot}
              onChange={(v) => setChannel(prismRotInfo.channelName, v, prismRotInfo.fixtureIds)}
            />
            {prismRotInfo.caps.length > 0 && (
              <div className="flex flex-wrap gap-1">
                {prismRotInfo.caps.map((cap, idx) => {
                  const mid = (cap.from + cap.to) / 2 / 255;
                  const active = prismRotDmx >= cap.from && prismRotDmx <= cap.to;
                  return (
                    <button
                      key={idx}
                      type="button"
                      title={`${cap.description} (DMX ${cap.from}–${cap.to})`}
                      onClick={() => setChannel(prismRotInfo.channelName, mid, prismRotInfo.fixtureIds)}
                      className={cn(
                        "flex cursor-pointer items-center gap-1 rounded-sm border px-1.5 py-0.5 text-[10px] transition-colors",
                        active
                          ? "border-primary bg-primary/15 text-foreground"
                          : "border-border bg-background text-muted-foreground hover:border-muted-foreground/60 hover:text-foreground",
                      )}
                    >
                      <RotationModeIcon mode={cap.rotationMode} />
                      <span className="max-w-24 truncate">
                        {cap.description || cap.rotationMode || `Rot ${idx + 1}`}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}
            {activePrismRotCap &&
              activePrismRotCap.rotationMode !== "stop" &&
              activePrismRotCap.to > activePrismRotCap.from && (
                <AttrSlider
                  label={activePrismRotCap.rotationMode === "index" ? "Winkel" : "Speed"}
                  value={(prismRotDmx - activePrismRotCap.from) / (activePrismRotCap.to - activePrismRotCap.from)}
                  onChange={(v) => {
                    const dmx = activePrismRotCap.from + v * (activePrismRotCap.to - activePrismRotCap.from);
                    setChannel(prismRotInfo.channelName, dmx / 255, prismRotInfo.fixtureIds);
                  }}
                  format={(v) =>
                    activePrismRotCap.rotationMode === "index"
                      ? `${Math.round(v * 360)}°`
                      : `${Math.round(v * 100)}%`
                  }
                />
              )}
          </div>
        )}
        {caps.has("strobe") && (
          <div className="flex items-center gap-1.5">
            <div className="flex-1">
              <AttrSlider
                label="Strobe"
                value={strobe}
                onChange={(v) => setLook({ strobe: v })}
                format={(v) => (v <= 0 ? "open" : `${Math.round(v * 100)}%`)}
                color="#f4f5f7"
              />
            </div>
            <Chip active={strobe === 0} onClick={() => setLook({ strobe: 0 })}>
              Open
            </Chip>
          </div>
        )}
      </div>
    </EncoderSection>
  );
}

/* ------------------------------------------------------------ raw channels */

interface RawColumn {
  name: string;
  type: string;
  is16: boolean;
  fixtureIds: number[];
  first: PatchEntry;
  offset: number;
}

/** Raw channel faders for everything without a semantic meaning (or to override). */
export function RawChannels() {
  const { entries } = useSelectionCaps();
  const setChannel = useProgrammer((s) => s.setChannel);
  const columns = React.useMemo(() => {
    const cols = new Map<string, RawColumn>();
    for (const f of entries) {
      for (const ch of f.channels ?? []) {
        const col = cols.get(ch.name);
        if (col) col.fixtureIds.push(f.id);
        else
          cols.set(ch.name, {
            name: ch.name,
            type: ch.type,
            is16: ch.resolution === 2,
            fixtureIds: [f.id],
            first: f,
            offset: ch.offset,
          });
      }
    }
    return [...cols.values()];
  }, [entries]);
  if (entries.length === 0) {
    return (
      <div className="p-6 text-center text-[12px] text-muted-foreground">Select fixtures to see their channels.</div>
    );
  }
  return (
    <div className="flex min-h-0 flex-1 items-start gap-1.5 overflow-x-auto pb-1">
      {columns.map((col) => (
        <RawFader key={col.name} col={col} onChange={(v) => setChannel(col.name, v, col.fixtureIds)} />
      ))}
    </div>
  );
}

function RawFader({ col, onChange }: { col: RawColumn; onChange: (v: number) => void }) {
  const value = useProgrammer((s) => s.fixtures[col.first.id]?.raw?.[col.name]);
  const output = useConsole((s) => s.dmx[col.first.universe]?.[col.first.address - 1 + col.offset] ?? 0);
  return (
    <Fader
      value={value}
      onChange={onChange}
      output={output}
      label={col.name}
      topLabel={channelTypeShort(col.type) + (col.is16 ? " 16" : "")}
      sublabel={col.fixtureIds.length > 1 ? `×${col.fixtureIds.length}` : `ch ${col.offset + 1}`}
      color={channelTypeColor(col.type)}
      fine={col.is16}
      height={200}
      width={58}
    />
  );
}
