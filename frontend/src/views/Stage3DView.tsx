import * as React from "react";
import { ArrowDownToLine, ArrowUpFromLine, Box, MapPin, Plus, Trash2 } from "lucide-react";
import { NumberField, Section } from "@/components/PanelControls";
import { HazeSlider, Stage3DPanel, useStage3DShortcuts } from "@/components/visualizer/Stage3DPanel";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { RiggingType, type PatchEntry, type POI, type Truss, type Vec3 } from "@/lib/api";
import { Input } from "@/components/ui/input";
import { fixtureKind } from "@/lib/visualizer";
import { useConsole } from "@/store/console";
import { saveTransforms, transformOf, updateStage, type Transform } from "@/store/visualizer";

const STAGE_MIN = 1;
const STAGE_MAX = 200;
const TRUSS_SIZE = 0.3;
const NO_RIGGING = "none"; // Radix Select items can't have an empty value

const RIGGING: { value: RiggingType; label: string }[] = [
  { value: RiggingType.RiggingTruss, label: "Truss (hung)" },
  { value: RiggingType.RiggingFloor, label: "Floor" },
  { value: RiggingType.RiggingStand, label: "Stand" },
];

export function Stage3DView() {
  useStage3DShortcuts();
  return (
    <div className="flex h-full min-h-0 gap-3 p-3">
      <Stage3DPanel />
      <Inspector3D />
    </div>
  );
}

/* -------------------------------------------------------------- inspector */

function Inspector3D() {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const entries = selected.map((id) => patch.find((p) => p.id === id)).filter((p): p is PatchEntry => !!p);

  return (
    <aside className="flex w-[260px] shrink-0 flex-col gap-4 overflow-y-auto rounded-lg border border-border bg-panel p-3">
      {entries.length > 0 ? (
        <FixtureInspector entries={entries} />
      ) : (
        <div className="text-[11px] text-muted-foreground">
          <div className="text-[10px] font-bold uppercase tracking-widest">Nothing selected</div>
          <p className="mt-1">
            Click a fixture in the 3D view (or in the programmer) to edit its position. Turn on <b>Edit rig</b> to drag
            it.
          </p>
        </div>
      )}
      <div className="h-px shrink-0 bg-border" />
      <StageInspector />
    </aside>
  );
}

type Axis = "x" | "y" | "z";
const AXES: Axis[] = ["x", "y", "z"];

function FixtureInspector({ entries }: { entries: PatchEntry[] }) {
  const definitions = useConsole((s) => s.definitions);
  const stage = useConsole((s) => s.stage);
  const single = entries.length === 1 ? entries[0] : null;

  const same = (get: (e: PatchEntry) => number) => {
    const v = get(entries[0]);
    return entries.every((e) => get(e) === v) ? v : undefined;
  };
  const sameRigging = entries.every((e) => (e.riggingType ?? "") === (entries[0].riggingType ?? ""))
    ? entries[0].riggingType || NO_RIGGING
    : undefined;

  const apply = (fn: (t: Transform, e: PatchEntry) => Transform) =>
    void saveTransforms(entries.map((e) => ({ id: e.id, transform: fn(transformOf(e), e) })));
  const setAxis = (field: "position" | "rotation", axis: Axis, v: number) =>
    apply((t) => ({ ...t, [field]: { ...t[field], [axis]: v } as Vec3 }));

  const truss = stage?.trusses?.[0];
  const kind = single
    ? fixtureKind(single.channels ?? [], definitions.find((d) => d.id === single.definitionId)?.category)
    : null;

  return (
    <>
      <div>
        <div className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
          {single ? `Fixture ${single.id}` : `${entries.length} fixtures selected`}
        </div>
        {single ? (
          <>
            <div className="mt-1 truncate text-[13px] font-semibold">{single.name}</div>
            <div className="mt-0.5 text-[11px] text-muted-foreground">
              {single.manufacturer} {single.model}
              <span className="font-mono"> · {single.mode}</span>
            </div>
            <div className="font-mono text-[11px] text-muted-foreground">
              DMX {single.universe}.{single.address} · {kind}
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

      <Section title="Position (m)">
        <div className="grid grid-cols-3 gap-1.5">
          {AXES.map((a) => (
            <NumberField
              key={a}
              label={a.toUpperCase()}
              value={same((e) => e.position[a])}
              step={0.05}
              onCommit={(v) => setAxis("position", a, v)}
            />
          ))}
        </div>
      </Section>

      <Section title="Rotation (°)">
        <div className="grid grid-cols-3 gap-1.5">
          {AXES.map((a) => (
            <NumberField
              key={a}
              label={`Rot ${a.toUpperCase()}`}
              value={same((e) => e.rotation[a])}
              step={5}
              onCommit={(v) => setAxis("rotation", a, v)}
            />
          ))}
        </div>
        <div className="mt-1.5 grid grid-cols-2 gap-1">
          <Button
            size="sm"
            variant="secondary"
            title="Hang upside down (beam pointing down)"
            onClick={() => apply((t) => ({ ...t, rotation: { x: 180, y: t.rotation.y, z: 0 } }))}
          >
            <ArrowDownToLine /> Hang
          </Button>
          <Button
            size="sm"
            variant="secondary"
            title="Stand upright (beam pointing up)"
            onClick={() => apply((t) => ({ ...t, rotation: { x: 0, y: t.rotation.y, z: 0 } }))}
          >
            <ArrowUpFromLine /> Upright
          </Button>
        </div>
      </Section>

      <Section title="Rigging">
        <Select
          value={sameRigging}
          onValueChange={(v) =>
            apply((t) => {
              const riggingType = v === NO_RIGGING ? RiggingType.$zero : (v as RiggingType);
              if (riggingType === RiggingType.RiggingFloor)
                return { ...t, riggingType, position: { ...t.position, y: 0 } };
              if (riggingType === RiggingType.RiggingTruss && truss)
                return {
                  ...t,
                  riggingType,
                  position: { ...t.position, y: truss.center.y },
                  rotation: { ...t.rotation, x: 180 },
                };
              return { ...t, riggingType };
            })
          }
        >
          <SelectTrigger className="h-7 w-full text-[12px]">
            <SelectValue placeholder="mixed" />
          </SelectTrigger>
          <SelectContent>
            {RIGGING.map((r) => (
              <SelectItem key={r.value} value={r.value}>
                {r.label}
              </SelectItem>
            ))}
            <SelectItem value={NO_RIGGING}>Unspecified</SelectItem>
          </SelectContent>
        </Select>
        <p className="mt-1 text-[10px] text-muted-foreground">
          Truss puts the fixture at the trim height of the main truss and hangs it; floor puts it on the deck.
        </p>
      </Section>
    </>
  );
}

function StageInspector() {
  const stage = useConsole((s) => s.stage);
  if (!stage) return null;
  const truss = stage.trusses?.[0];
  const setTruss = (patch: Partial<Truss>) =>
    truss && void updateStage({ trusses: [{ ...truss, ...patch }, ...(stage.trusses ?? []).slice(1)] });

  return (
    <>
      <Section title="Stage (m)">
        <div className="grid grid-cols-3 gap-1.5">
          <NumberField
            label="Width"
            value={stage.width}
            step={0.5}
            min={STAGE_MIN}
            max={STAGE_MAX}
            onCommit={(width) => void updateStage({ width })}
          />
          <NumberField
            label="Depth"
            value={stage.depth}
            step={0.5}
            min={STAGE_MIN}
            max={STAGE_MAX}
            onCommit={(depth) => void updateStage({ depth })}
          />
          <NumberField
            label="Height"
            value={stage.height}
            step={0.5}
            min={STAGE_MIN}
            max={STAGE_MAX}
            onCommit={(height) => void updateStage({ height })}
          />
        </div>
      </Section>

      <Section title="Haze / beam visibility">
        <HazeSlider />
      </Section>

      <POIEditor pois={stage.pois ?? []} />

      <Section title="Truss">
        {truss ? (
          <div className="flex flex-col gap-1.5">
            <div className="grid grid-cols-3 gap-1.5">
              <NumberField
                label="Trim"
                value={truss.center.y}
                step={0.1}
                min={TRUSS_SIZE}
                max={STAGE_MAX}
                onCommit={(y) => setTruss({ center: { ...truss.center, y } })}
              />
              <NumberField
                label="Width"
                value={truss.width}
                step={0.5}
                min={TRUSS_SIZE}
                max={STAGE_MAX}
                onCommit={(width) => setTruss({ width })}
              />
              <NumberField
                label="Depth"
                value={truss.depth}
                step={0.5}
                min={TRUSS_SIZE}
                max={STAGE_MAX}
                onCommit={(depth) => setTruss({ depth })}
              />
              <NumberField
                label="Centre X"
                value={truss.center.x}
                step={0.25}
                onCommit={(x) => setTruss({ center: { ...truss.center, x } })}
              />
              <NumberField
                label="Centre Z"
                value={truss.center.z}
                step={0.25}
                onCommit={(z) => setTruss({ center: { ...truss.center, z } })}
              />
            </div>
            <label className="flex items-center justify-between text-[11px] text-muted-foreground">
              Ground-support towers
              <Switch checked={truss.towers} onCheckedChange={(towers) => setTruss({ towers })} />
            </label>
            <Button
              size="sm"
              variant="ghost"
              className="text-destructive hover:text-destructive"
              onClick={() => void updateStage({ trusses: (stage.trusses ?? []).slice(1) })}
            >
              <Trash2 /> Remove truss
            </Button>
            <p className="text-[10px] text-muted-foreground">Fixtures stay where they are when the truss moves.</p>
          </div>
        ) : (
          <Button
            size="sm"
            variant="secondary"
            className="w-full"
            onClick={() =>
              void updateStage({
                trusses: [
                  {
                    id: 0,
                    name: "Main truss",
                    center: { x: 0, y: Math.max(TRUSS_SIZE, stage.height - 0.5), z: -stage.depth / 2 },
                    width: Math.max(TRUSS_SIZE, stage.width - 2),
                    depth: Math.max(TRUSS_SIZE, stage.depth - 2),
                    towers: true,
                  },
                ],
              })
            }
          >
            <Plus /> Add 4-point truss
          </Button>
        )}
      </Section>

      <div className="mt-auto flex items-start gap-1.5 text-[10px] text-muted-foreground">
        <Box className="mt-px size-3 shrink-0" />
        Origin is downstage centre on the deck: X right, Y up, Z towards the audience.
      </div>
    </>
  );
}

/** Points of interest: named 3D targets for moving heads ("Center Stage", "DJ Booth", …). */
function POIEditor({ pois }: { pois: POI[] }) {
  const [open, setOpen] = React.useState<number | null>(null);
  const save = (next: POI[]) => void updateStage({ pois: next });
  const setPOI = (id: number, patch: Partial<POI>) => save(pois.map((p) => (p.id === id ? { ...p, ...patch } : p)));
  return (
    <Section title={`Points of interest (${pois.length})`}>
      <div className="flex flex-col gap-1">
        {pois.map((p) => (
          <div key={p.id} className="rounded-md border border-border">
            <button
              className="flex w-full cursor-pointer items-center gap-1.5 px-2 py-1 text-left text-[11px]"
              onClick={() => setOpen(open === p.id ? null : p.id)}
            >
              <MapPin className="size-3 text-info" />
              <span className="truncate font-semibold">{p.name}</span>
              <span className="ml-auto font-mono text-[10px] text-muted-foreground">
                {p.position.x}, {p.position.y}, {p.position.z}
              </span>
            </button>
            {open === p.id && (
              <div className="flex flex-col gap-1.5 border-t border-border p-2">
                <Input
                  key={p.name}
                  defaultValue={p.name}
                  className="h-7"
                  onBlur={(e) =>
                    e.target.value.trim() && e.target.value !== p.name && setPOI(p.id, { name: e.target.value.trim() })
                  }
                />
                <div className="grid grid-cols-3 gap-1.5">
                  {(["x", "y", "z"] as const).map((a) => (
                    <NumberField
                      key={a}
                      label={a.toUpperCase()}
                      value={p.position[a]}
                      step={0.25}
                      onCommit={(v) => setPOI(p.id, { position: { ...p.position, [a]: v } })}
                    />
                  ))}
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-destructive hover:text-destructive"
                  onClick={() => save(pois.filter((x) => x.id !== p.id))}
                >
                  <Trash2 /> Remove
                </Button>
              </div>
            )}
          </div>
        ))}
        <Button
          size="sm"
          variant="secondary"
          onClick={() => save([...pois, { id: 0, name: `POI ${pois.length + 1}`, position: { x: 0, y: 1, z: -2 } }])}
        >
          <Plus /> Add point
        </Button>
      </div>
    </Section>
  );
}
