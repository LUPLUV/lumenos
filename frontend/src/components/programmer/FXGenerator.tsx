import * as React from "react";
import { Minus, Play, Plus, Square, Waves } from "lucide-react";
import { Button } from "@/components/ui/button";
import { EffectType, PhaseMode, Waveform, type EffectSpec, type Target } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useConsole } from "@/store/console";
import { useProgrammer, type Cap } from "@/store/programmer";
import { AttrSlider, Chip, EncoderSection } from "./controls";
import { useSelectionCaps } from "./Encoders";

export const EFFECTS: { type: EffectType; label: string; needs: Cap }[] = [
  { type: EffectType.EffectDimmerWave, label: "Dimmer wave", needs: "dimmer" },
  { type: EffectType.EffectColorChase, label: "Color chase", needs: "color" },
  { type: EffectType.EffectPanTiltCircle, label: "Circle", needs: "pantilt" },
  { type: EffectType.EffectPanTiltSweep, label: "Sweep", needs: "pantilt" },
  { type: EffectType.EffectStrobePulse, label: "Strobe pulse", needs: "dimmer" },
];
export const SPEEDS = [0.25, 0.5, 1, 2, 4, 8, 16];
export const WAVEFORMS = [
  Waveform.WaveSine,
  Waveform.WaveSaw,
  Waveform.WaveSquare,
  Waveform.WavePulse,
  Waveform.WaveTriangle,
];
export const PHASE_MODES: { mode: PhaseMode; label: string; title: string }[] = [
  { mode: PhaseMode.PhaseIndex, label: "Order", title: "Group / selection order" },
  { mode: PhaseMode.PhaseX, label: "X", title: "Left → right in 3D" },
  { mode: PhaseMode.PhaseY, label: "Y", title: "Bottom → top" },
  { mode: PhaseMode.PhaseZ, label: "Z", title: "Upstage → downstage" },
  { mode: PhaseMode.PhaseRadial, label: "Radial", title: "From the stage centre outwards" },
];

export const speedLabel = (b: number) => (b < 1 ? `1/${1 / b}` : `${b}`);

/** Default parameters for a new effect. */
export function defaultEffect(type: EffectType = EffectType.EffectDimmerWave): EffectSpec {
  return {
    type,
    fixtures: {},
    speedBeats: 1,
    waveform: Waveform.WaveSine,
    colors: ["#ff0000", "#0040ff"],
    phaseSpread: 1,
    phaseMode: PhaseMode.PhaseX,
    size: 1,
  };
}

/**
 * Parameter editor for an effect spec (shared by the live FX generator and
 * timeline FX clips).
 */
export function EffectEditor({
  spec,
  onChange,
  available,
}: {
  spec: EffectSpec;
  onChange: (s: EffectSpec) => void;
  available?: Set<Cap>;
}) {
  const pois = useConsole((s) => s.stage?.pois ?? []);
  const set = (patch: Partial<EffectSpec>) => onChange({ ...spec, ...patch });
  const isMove = spec.type === EffectType.EffectPanTiltCircle || spec.type === EffectType.EffectPanTiltSweep;
  const colors = spec.colors ?? [];
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-1">
        {EFFECTS.map((e) => (
          <Chip
            key={e.type}
            active={spec.type === e.type}
            disabled={available && !available.has(e.needs)}
            onClick={() => set({ type: e.type })}
          >
            {e.label}
          </Chip>
        ))}
      </div>
      <Row label="Speed">
        {SPEEDS.map((b) => (
          <Chip
            key={b}
            active={spec.speedBeats === b}
            onClick={() => set({ speedBeats: b })}
            title={`${b} beat(s) per cycle`}
          >
            {speedLabel(b)}
          </Chip>
        ))}
        <span className="ml-1 text-[9px] text-muted-foreground">beats</span>
      </Row>
      {!isMove && (
        <Row label="Target">
          <Chip active={!spec.perCell} onClick={() => set({ perCell: false })}>
            Per Fixture
          </Chip>
          <Chip
            active={Boolean(spec.perCell)}
            onClick={() => set({ perCell: true })}
            title="Effekt läuft über die einzelnen Pixel-Zellen von Multi-Cell-Fixtures"
          >
            Per Pixel
          </Chip>
        </Row>
      )}
      {spec.type === EffectType.EffectDimmerWave && (
        <Row label="Wave">
          {WAVEFORMS.map((w) => (
            <Chip key={w} active={(spec.waveform || Waveform.WaveSine) === w} onClick={() => set({ waveform: w })}>
              {w}
            </Chip>
          ))}
        </Row>
      )}
      {spec.type === EffectType.EffectColorChase && (
        <Row label="Colors">
          {colors.map((c, i) => (
            <input
              key={i}
              type="color"
              value={c}
              onChange={(e) => set({ colors: colors.map((x, j) => (j === i ? e.target.value : x)) })}
              className="h-6 w-8 cursor-pointer rounded-sm border border-border bg-transparent"
            />
          ))}
          <Button
            size="icon-sm"
            variant="ghost"
            disabled={colors.length >= 4}
            onClick={() => set({ colors: [...colors, "#00ff00"] })}
          >
            <Plus />
          </Button>
          <Button
            size="icon-sm"
            variant="ghost"
            disabled={colors.length <= 2}
            onClick={() => set({ colors: colors.slice(0, -1) })}
          >
            <Minus />
          </Button>
        </Row>
      )}
      <Row label="Phase">
        {PHASE_MODES.map((p) => (
          <Chip
            key={p.mode}
            active={(spec.phaseMode || PhaseMode.PhaseIndex) === p.mode}
            title={p.title}
            onClick={() => set({ phaseMode: p.mode })}
          >
            {p.label}
          </Chip>
        ))}
      </Row>
      <AttrSlider
        label="Spread"
        value={spec.phaseSpread / 2}
        onChange={(v) => set({ phaseSpread: Math.round(v * 200) / 100 })}
        format={(v) => `${(v * 2).toFixed(2)}×`}
      />
      <AttrSlider
        label={isMove ? "Radius" : spec.type === EffectType.EffectStrobePulse ? "Level" : "Size"}
        value={spec.size}
        onChange={(v) => set({ size: Math.round(v * 100) / 100 })}
        format={(v) => (isMove ? `${Math.round(v * 60)}°` : `${Math.round(v * 100)}%`)}
      />
      {isMove && (
        <Row label="Around">
          <Chip active={!spec.center} onClick={() => set({ center: undefined })} title="Around the current position">
            current
          </Chip>
          {pois.map((p) => (
            <Chip
              key={p.id}
              active={spec.center?.poi === p.id}
              onClick={() => set({ center: { poi: p.id } as Target })}
            >
              {p.name}
            </Chip>
          ))}
        </Row>
      )}
    </div>
  );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-1">
      <span className="w-14 shrink-0 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
        {label}
      </span>
      {children}
    </div>
  );
}

/** Live FX generator: start effects on the selection, list running ones. */
export function FXGenerator() {
  const { entries, caps } = useSelectionCaps();
  const effects = useProgrammer((s) => s.effects);
  const startEffect = useProgrammer((s) => s.startEffect);
  const stopEffect = useProgrammer((s) => s.stopEffect);
  const bpm = useConsole((s) => s.bpm);
  const [spec, setSpec] = React.useState<EffectSpec>(() => defaultEffect());

  // Fall back to an effect the selection can do.
  React.useEffect(() => {
    const cur = EFFECTS.find((e) => e.type === spec.type);
    if (entries.length && cur && !caps.has(cur.needs)) {
      const next = EFFECTS.find((e) => caps.has(e.needs));
      if (next) setSpec((s) => ({ ...s, type: next.type }));
    }
  }, [caps, entries.length, spec.type]);

  return (
    <div className="grid min-h-0 grid-cols-1 content-start gap-2 overflow-y-auto lg:grid-cols-[1fr_260px]">
      <EncoderSection
        title="FX generator"
        actions={<span className="font-mono text-[10px] text-muted-foreground">{bpm} BPM</span>}
      >
        <EffectEditor spec={spec} onChange={setSpec} available={entries.length ? caps : undefined} />
        <Button
          className="mt-3 w-full"
          disabled={entries.length === 0}
          onClick={() => void startEffect({ ...spec, fixtures: { fixtureIds: entries.map((e) => e.id) } })}
        >
          <Play /> Run on {entries.length || "no"} fixture{entries.length === 1 ? "" : "s"}
        </Button>
      </EncoderSection>
      <EncoderSection
        title="Running"
        modified={effects.length > 0}
        actions={
          effects.length > 0 && (
            <Button size="sm" variant="ghost" onClick={() => void stopEffect(0)}>
              <Square /> All
            </Button>
          )
        }
      >
        {effects.length === 0 && <div className="text-[11px] text-muted-foreground">No live effects.</div>}
        <div className="flex flex-col gap-1">
          {effects.map((fx) => (
            <div
              key={fx.id}
              className={cn("flex items-center gap-2 rounded-sm border border-primary/30 bg-primary/5 px-2 py-1")}
            >
              <Waves className="size-3.5 animate-pulse text-primary" />
              <div className="min-w-0 flex-1">
                <div className="truncate text-[11px] font-semibold">
                  {EFFECTS.find((e) => e.type === fx.spec.type)?.label ?? fx.spec.type}
                </div>
                <div className="truncate font-mono text-[9px] text-muted-foreground">
                  {speedLabel(fx.spec.speedBeats)} beat · {fx.fixtureIds?.length ?? 0} fx ·{" "}
                  {fx.spec.phaseMode || "index"}
                </div>
              </div>
              <Button
                size="icon-sm"
                variant="ghost"
                title="Stop (restores the values it took over)"
                onClick={() => void stopEffect(fx.id)}
              >
                <Square />
              </Button>
            </div>
          ))}
        </div>
      </EncoderSection>
    </div>
  );
}
