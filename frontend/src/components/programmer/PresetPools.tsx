import { Aperture, Circle, Crosshair, Film, MapPin, Palette, Plus, Trash2 } from "lucide-react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PresetService, PresetType, type Look, type Preset } from "@/lib/api";
import { cctToHex } from "@/lib/colors";
import { cn } from "@/lib/utils";
import { attempt, useConsole } from "@/store/console";
import { useProgrammer } from "@/store/programmer";

type Pool = "color" | "position" | "beam" | "scenes";

const POOL_TYPES: Record<Pool, PresetType[]> = {
  color: [PresetType.PresetColor],
  position: [PresetType.PresetPosition],
  beam: [PresetType.PresetBeam],
  scenes: [PresetType.PresetAll, PresetType.PresetIntensity],
};
const RECORD_TYPE: Record<Pool, PresetType> = {
  color: PresetType.PresetColor,
  position: PresetType.PresetPosition,
  beam: PresetType.PresetBeam,
  scenes: PresetType.PresetAll,
};

/** Tabbed preset pools. A click applies to the selection; "+" records it. */
export function PresetPools() {
  return (
    <section className="flex min-h-0 flex-col rounded-lg border border-border bg-panel p-2">
      <Tabs defaultValue="color" className="flex min-h-0 flex-1 flex-col">
        <TabsList className="w-full">
          <TabsTrigger value="color">
            <Palette /> Color
          </TabsTrigger>
          <TabsTrigger value="position">
            <Crosshair /> Position
          </TabsTrigger>
          <TabsTrigger value="beam">
            <Aperture /> Beam
          </TabsTrigger>
          <TabsTrigger value="scenes">
            <Film /> Scenes
          </TabsTrigger>
        </TabsList>
        {(Object.keys(POOL_TYPES) as Pool[]).map((pool) => (
          <TabsContent key={pool} value={pool} className="min-h-0 flex-1 overflow-y-auto pt-1">
            {pool === "position" && <POIPool />}
            <Pool pool={pool} />
          </TabsContent>
        ))}
      </Tabs>
    </section>
  );
}

function Pool({ pool }: { pool: Pool }) {
  const presets = useConsole((s) => s.presets);
  const selected = useConsole((s) => s.selected);
  const items = presets.filter((p) => POOL_TYPES[pool].includes(p.type));

  const record = () =>
    void attempt(
      () => PresetService.RecordPreset("", RECORD_TYPE[pool], selected),
      "Preset recorded from the programmer",
    );

  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(76px,1fr))] gap-1.5">
      {items.map((p) => (
        <PresetTile key={p.id} preset={p} />
      ))}
      <button
        onClick={record}
        title={`Record the programmer's ${RECORD_TYPE[pool]} values${selected.length ? " of the selection" : ""}`}
        className="flex h-[58px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-md border border-dashed border-border text-[10px] text-muted-foreground hover:border-primary hover:text-primary"
      >
        <Plus className="size-4" />
        Record
      </button>
    </div>
  );
}

function PresetTile({ preset }: { preset: Preset }) {
  const selected = useConsole((s) => s.selected);
  const stage = useConsole((s) => s.stage);
  const apply = () => {
    if (
      preset.look &&
      selected.length === 0 &&
      (preset.fixtures ?? []).length === 0 &&
      (preset.values ?? []).length === 0
    ) {
      useConsole.getState().notify("Select fixtures to apply this preset to");
      return;
    }
    void attempt(() => PresetService.ApplyPreset(preset.id, selected));
  };
  return (
    <div
      role="button"
      tabIndex={0}
      onClick={apply}
      onKeyDown={(e) => e.key === "Enter" && apply()}
      className="group relative flex h-[58px] cursor-pointer flex-col justify-between overflow-hidden rounded-md border border-border bg-card p-1.5 transition-colors hover:border-muted-foreground/60"
      title={`${preset.name} (${preset.look ? "generic" : "recorded"} ${preset.type})`}
    >
      <PresetPreview preset={preset} poiName={(id) => stage?.pois?.find((p) => p.id === id)?.name} />
      <span className="truncate text-[10px] font-semibold">{preset.name}</span>
      <button
        className="absolute top-0.5 right-0.5 hidden cursor-pointer rounded-sm bg-background/80 p-0.5 text-muted-foreground group-hover:block hover:text-destructive"
        title="Delete preset"
        onClick={(e) => {
          e.stopPropagation();
          if (window.confirm(`Delete preset “${preset.name}”?`))
            void attempt(() => PresetService.DeletePreset(preset.id));
        }}
      >
        <Trash2 className="size-3" />
      </button>
    </div>
  );
}

function lookColor(l: Look | undefined | null): string | undefined {
  if (!l) return undefined;
  if (l.color) return l.color;
  if (l.cct) return cctToHex(l.cct);
  return undefined;
}

/** Visual hint: colour dots, target / coordinates, beam values, scene size. */
function PresetPreview({ preset, poiName }: { preset: Preset; poiName: (id: number) => string | undefined }) {
  const looks = [preset.look, ...(preset.fixtures ?? []).map((f) => f.look)].filter(Boolean) as Look[];
  switch (preset.type) {
    case PresetType.PresetColor: {
      const colors = [...new Set(looks.map(lookColor).filter(Boolean))].slice(0, 6) as string[];
      return (
        <div className="flex h-4 gap-0.5">
          {colors.length === 0 && <Circle className="size-3.5 text-muted-foreground" />}
          {colors.map((c) => (
            <span key={c} className="h-4 flex-1 rounded-sm" style={{ background: c, boxShadow: `0 0 8px ${c}66` }} />
          ))}
        </div>
      );
    }
    case PresetType.PresetPosition: {
      const l = looks[0];
      const text = l?.target?.poi
        ? (poiName(l.target.poi) ?? `POI ${l.target.poi}`)
        : l?.target?.point
          ? `${l.target.point.x.toFixed(1)}, ${l.target.point.y.toFixed(1)}, ${l.target.point.z.toFixed(1)}`
          : l?.pan != null
            ? `P${Math.round(l.pan * 100)} T${Math.round((l.tilt ?? 0.5) * 100)}`
            : `${(preset.values ?? []).length} values`;
      return (
        <div className="flex items-center gap-1 text-[9px] text-info">
          <Crosshair className="size-3 shrink-0" />
          <span className="truncate font-mono">{text}</span>
        </div>
      );
    }
    case PresetType.PresetBeam: {
      const l = looks[0] ?? {};
      const parts = [
        l.zoom != null && `Z${Math.round(l.zoom * 100)}`,
        l.strobe != null && (l.strobe > 0 ? "STRB" : "OPEN"),
        l.gobo != null && "GOBO",
      ]
        .filter(Boolean)
        .join(" ");
      return <div className="truncate font-mono text-[9px] text-muted-foreground">{parts || "beam"}</div>;
    }
    default: {
      const n = new Set([
        ...(preset.fixtures ?? []).map((f) => f.fixtureId),
        ...(preset.values ?? []).map((v) => v.fixtureId),
      ]).size;
      const colors = [...new Set(looks.map(lookColor).filter(Boolean))].slice(0, 4) as string[];
      return (
        <div className="flex items-center gap-1">
          <span className="rounded-sm bg-secondary px-1 font-mono text-[9px] text-muted-foreground">{n || "∗"} fx</span>
          {colors.map((c) => (
            <span key={c} className="size-2 rounded-full" style={{ background: c }} />
          ))}
        </div>
      );
    }
  }
}

/** Points of interest: aim the selected moving heads in 3D. */
function POIPool() {
  const pois = useConsole((s) => s.stage?.pois ?? []);
  const selected = useConsole((s) => s.selected);
  const aimAtPOI = useProgrammer((s) => s.aimAtPOI);
  const current = useProgrammer((s) => {
    const targets = new Set(selected.map((id) => s.fixtures[id]?.look?.target?.poi).filter(Boolean));
    return targets.size === 1 ? [...targets][0] : undefined;
  });
  if (pois.length === 0) return null;
  return (
    <div className="mb-2">
      <div className="mb-1 text-[9px] font-bold uppercase tracking-widest text-muted-foreground">
        3D points of interest
      </div>
      <div className="flex flex-wrap gap-1">
        {pois.map((p) => (
          <button
            key={p.id}
            disabled={selected.length === 0}
            onClick={() => void aimAtPOI(p.id)}
            title={`Aim the selection at ${p.name} (${p.position.x}, ${p.position.y}, ${p.position.z})`}
            className={cn(
              "flex h-7 cursor-pointer items-center gap-1 rounded-sm border px-2 text-[10px] font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-40",
              current === p.id
                ? "border-primary bg-primary/15 text-primary"
                : "border-info/30 bg-info/5 text-info hover:bg-info/15",
            )}
          >
            <MapPin className="size-3" /> {p.name}
          </button>
        ))}
      </div>
    </div>
  );
}
