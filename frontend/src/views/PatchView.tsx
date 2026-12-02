import * as React from "react";
import { Library, Minus, Pencil, Plus, Trash2, Upload, Wand2 } from "lucide-react";
import { FixtureLibraryDialog } from "@/components/FixtureLibraryDialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { FixtureSummary, PatchEntry } from "@/lib/api";
import { fixtureColor } from "@/lib/colors";
import { cn } from "@/lib/utils";
import { PatchService, attempt, guarded, useConsole } from "@/store/console";

export function PatchView() {
  const show = useConsole((s) => s.show);
  const [universe, setUniverse] = React.useState(1);
  const [addOpen, setAddOpen] = React.useState(false);
  const [libraryOpen, setLibraryOpen] = React.useState(false);
  const [editing, setEditing] = React.useState<PatchEntry | null>(null);
  const universes = show?.universes ?? 4;

  React.useEffect(() => {
    if (universe > universes) setUniverse(universes);
  }, [universe, universes]);

  return (
    <div className="flex h-full min-h-0 gap-3 p-3">
      <section className="flex min-w-0 flex-1 flex-col gap-2 rounded-lg border border-border bg-panel p-2">
        <div className="flex items-center gap-2">
          <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Universe</span>
          <div className="flex gap-1">
            {Array.from({ length: universes }, (_, i) => (
              <UniverseTab key={i} universe={i + 1} active={universe === i + 1} onClick={() => setUniverse(i + 1)} />
            ))}
          </div>
          <div className="flex items-center gap-0.5">
            <Button
              size="icon-sm"
              variant="ghost"
              title="Remove last universe"
              disabled={universes <= 1}
              onClick={() => void guarded(() => PatchService.SetUniverseCount(universes - 1))}
            >
              <Minus />
            </Button>
            <Button
              size="icon-sm"
              variant="ghost"
              title="Add universe"
              onClick={() => void guarded(() => PatchService.SetUniverseCount(universes + 1))}
            >
              <Plus />
            </Button>
          </div>
          <div className="ml-auto flex gap-1.5">
            <Button size="sm" variant="secondary" onClick={() => setLibraryOpen(true)}>
              <Library /> Fixture Library
            </Button>
            <Button size="sm" onClick={() => setAddOpen(true)}>
              <Plus /> Add fixture
            </Button>
          </div>
        </div>
        <UniverseGrid universe={universe} onEdit={setEditing} />
      </section>

      <FixtureList onEdit={setEditing} />

      <AddFixtureDialog open={addOpen} onOpenChange={setAddOpen} defaultUniverse={universe} />
      <FixtureLibraryDialog open={libraryOpen} onOpenChange={setLibraryOpen} />
      <EditFixtureDialog entry={editing} onClose={() => setEditing(null)} />
    </div>
  );
}

function UniverseTab({ universe, active, onClick }: { universe: number; active: boolean; onClick: () => void }) {
  const used = useConsole((s) =>
    s.patch.filter((p) => p.universe === universe).reduce((n, p) => n + p.footprint, 0),
  );
  return (
    <button
      onClick={onClick}
      className={cn(
        "flex h-8 min-w-14 cursor-pointer flex-col items-center justify-center rounded-md border px-2 leading-none",
        active ? "border-primary bg-primary/15 text-primary" : "border-border bg-card text-foreground hover:bg-accent",
      )}
    >
      <span className="font-mono text-[12px] font-bold">U{universe}</span>
      <span className="font-mono text-[9px] text-muted-foreground">{used}/512</span>
    </button>
  );
}

export function ImportButton({ onImported }: { onImported?: (s: FixtureSummary) => void }) {
  const refreshDefinitions = useConsole((s) => s.refreshDefinitions);
  const notify = useConsole((s) => s.notify);
  const doImport = async () => {
    const res = await guarded(() => PatchService.ImportFixture());
    if (res) {
      await refreshDefinitions();
      notify(`Imported ${res.manufacturer} ${res.name} (${res.modes?.length ?? 0} modes)`, "success");
      onImported?.(res);
    }
  };
  return (
    <Button size="sm" variant="secondary" onClick={() => void doImport()} title="Import OFL (.json) or GDTF (.gdtf)">
      <Upload /> Import OFL / GDTF
    </Button>
  );
}

/* --------------------------------------------------------- universe grid */

const COLS = 32;

function UniverseGrid({ universe, onEdit }: { universe: number; onEdit: (p: PatchEntry) => void }) {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const toggleSelect = useConsole((s) => s.toggleSelect);
  const dmx = useConsole((s) => s.dmx[universe]);
  const [hover, setHover] = React.useState<number | null>(null);

  // slot (1-based) → owning fixture
  const owners = React.useMemo(() => {
    const arr: (PatchEntry | undefined)[] = new Array(513);
    for (const p of patch) {
      if (p.universe !== universe) continue;
      for (let a = p.address; a < p.address + p.footprint && a <= 512; a++) {
        arr[a] = arr[a] ? arr[a] : p;
      }
    }
    return arr;
  }, [patch, universe]);

  const hovered = hover !== null ? owners[hover] : undefined;
  const hoverChannel = hovered && hover !== null ? channelAt(hovered, hover) : undefined;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2">
      <div
        className="grid min-h-0 flex-1 gap-px rounded-md bg-border p-px"
        style={{ gridTemplateColumns: `repeat(${COLS}, minmax(0, 1fr))`, gridAutoRows: "minmax(0, 1fr)" }}
        onMouseLeave={() => setHover(null)}
      >
        {Array.from({ length: 512 }, (_, i) => {
          const addr = i + 1;
          const owner = owners[addr];
          const isStart = owner?.address === addr;
          const level = dmx?.[i] ?? 0;
          const sel = owner && selected.includes(owner.id);
          return (
            <div
              key={addr}
              onMouseEnter={() => setHover(addr)}
              onClick={(e) => owner && toggleSelect(owner.id, e.ctrlKey || e.metaKey)}
              onDoubleClick={() => owner && onEdit(owner)}
              className={cn(
                "relative flex min-h-[22px] cursor-default flex-col justify-between overflow-hidden px-[3px] py-[2px]",
                owner ? "cursor-pointer" : "bg-card",
                sel && "outline outline-1 -outline-offset-1 outline-primary",
              )}
              style={owner ? { background: fixtureColor(owner.id, sel ? 0.42 : 0.22) } : undefined}
            >
              {isStart && <div className="absolute top-0 bottom-0 left-0 w-[2px]" style={{ background: fixtureColor(owner.id) }} />}
              <span
                className={cn(
                  "font-mono text-[9px] leading-none",
                  owner ? "text-foreground/80" : "text-muted-foreground/40",
                )}
              >
                {addr}
              </span>
              {isStart && (
                <span className="truncate font-mono text-[10px] leading-none font-bold text-foreground">{owner.id}</span>
              )}
              <div className="absolute right-0 bottom-0 left-0 h-[2px]">
                <div className="h-full bg-level" style={{ width: `${(level / 255) * 100}%`, opacity: level ? 1 : 0 }} />
              </div>
            </div>
          );
        })}
      </div>
      <div className="flex h-6 items-center gap-3 font-mono text-[11px] text-muted-foreground">
        {hover !== null ? (
          <>
            <span className="text-foreground">
              {universe}.{hover.toString().padStart(3, "0")}
            </span>
            <span>
              DMX <span className="text-level">{(dmx?.[hover - 1] ?? 0).toString().padStart(3, "0")}</span>
            </span>
            {hovered ? (
              <span>
                <span style={{ color: fixtureColor(hovered.id) }}>■</span> {hovered.id} · {hovered.name} ·{" "}
                {hovered.manufacturer} {hovered.model} ({hovered.mode}) · {hoverChannel ?? "unused"}
              </span>
            ) : (
              <span>free</span>
            )}
          </>
        ) : (
          <span>Click to select · Ctrl+click to add · Double-click to edit</span>
        )}
      </div>
    </div>
  );
}

function channelAt(p: PatchEntry, addr: number): string | undefined {
  const off = addr - p.address;
  for (const ch of p.channels ?? []) {
    if (ch.offset === off) return ch.resolution === 2 ? `${ch.name} (coarse)` : ch.name;
    if (ch.resolution === 2 && ch.fineOffset === off) return `${ch.name} (fine)`;
  }
  return undefined;
}

/* ------------------------------------------------------------ fixture list */

function FixtureList({ onEdit }: { onEdit: (p: PatchEntry) => void }) {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const toggleSelect = useConsole((s) => s.toggleSelect);

  return (
    <section className="flex w-[420px] shrink-0 flex-col rounded-lg border border-border bg-panel">
      <div className="flex items-center gap-2 border-b border-border px-3 py-2">
        <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Patch</span>
        <span className="font-mono text-[10px] text-muted-foreground">{patch.length} fixtures</span>
        {selected.length > 0 && (
          <Button
            size="sm"
            variant="ghost"
            className="ml-auto text-destructive"
            onClick={() => void guarded(() => PatchService.RemoveFixtures(selected), `Removed ${selected.length} fixture(s)`)}
          >
            <Trash2 /> Remove {selected.length}
          </Button>
        )}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <table className="w-full text-[12px]">
          <thead className="sticky top-0 bg-panel text-[10px] uppercase tracking-wider text-muted-foreground">
            <tr className="[&>th]:px-2 [&>th]:py-1.5 [&>th]:text-left [&>th]:font-bold">
              <th className="w-10">#</th>
              <th>Name</th>
              <th>Type</th>
              <th className="w-16">Addr</th>
              <th className="w-8" />
            </tr>
          </thead>
          <tbody>
            {patch.map((p) => (
              <tr
                key={p.id}
                onClick={(e) => toggleSelect(p.id, e.ctrlKey || e.metaKey)}
                onDoubleClick={() => onEdit(p)}
                className={cn(
                  "cursor-pointer border-t border-border/60 [&>td]:px-2 [&>td]:py-1",
                  selected.includes(p.id) ? "bg-primary/10" : "hover:bg-accent/50",
                )}
              >
                <td className="font-mono font-bold">
                  <span className="mr-1" style={{ color: fixtureColor(p.id) }}>
                    ■
                  </span>
                  {p.id}
                </td>
                <td className="max-w-[120px] truncate">{p.name}</td>
                <td className="max-w-[140px] truncate text-muted-foreground">
                  {p.missing ? (
                    <Badge variant="destructive">missing type</Badge>
                  ) : (
                    <>
                      {p.model} <span className="font-mono text-[10px]">{p.mode}</span>
                    </>
                  )}
                </td>
                <td className="font-mono">
                  {p.universe}.{p.address.toString().padStart(3, "0")}
                </td>
                <td>
                  <button
                    className="cursor-pointer text-muted-foreground hover:text-foreground"
                    onClick={(e) => {
                      e.stopPropagation();
                      onEdit(p);
                    }}
                  >
                    <Pencil className="size-3.5" />
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {patch.length === 0 && (
          <div className="p-6 text-center text-muted-foreground">Nothing patched. Use “Add fixture”.</div>
        )}
      </div>
    </section>
  );
}

/* ----------------------------------------------------------- add dialog */

function AddFixtureDialog({
  open,
  onOpenChange,
  defaultUniverse,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  defaultUniverse: number;
}) {
  const definitions = useConsole((s) => s.definitions);
  const show = useConsole((s) => s.show);
  const [defId, setDefId] = React.useState("");
  const [mode, setMode] = React.useState("");
  const [count, setCount] = React.useState(1);
  const [name, setName] = React.useState("");
  const [firstId, setFirstId] = React.useState(0);
  const [universe, setUniverse] = React.useState(defaultUniverse);
  const [address, setAddress] = React.useState(0);
  const [gap, setGap] = React.useState(0);
  const [busy, setBusy] = React.useState(false);

  const def = definitions.find((d) => d.id === defId);
  const footprint = def?.modes?.find((m) => m.name === mode)?.footprint ?? 0;

  React.useEffect(() => {
    if (open) {
      setUniverse(defaultUniverse);
      setAddress(0);
      if (!defId && definitions.length) selectDef(definitions[0].id);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const selectDef = (id: string) => {
    setDefId(id);
    const d = definitions.find((x) => x.id === id);
    setMode(d?.modes?.[0]?.name ?? "");
  };

  const byManufacturer = React.useMemo(() => {
    const m = new Map<string, FixtureSummary[]>();
    for (const d of definitions) m.set(d.manufacturer, [...(m.get(d.manufacturer) ?? []), d]);
    return [...m];
  }, [definitions]);

  const autoAddress = async () => {
    const a = await guarded(() => PatchService.FindFreeAddress(universe, footprint * count + gap * (count - 1)));
    if (a) setAddress(a);
    else if (a === 0) useConsole.getState().notify("No free range large enough in this universe", "error");
  };

  const submit = async () => {
    setBusy(true);
    const res = await guarded(
      () =>
        PatchService.AddFixtures({ definitionId: defId, mode, count, name, firstId, universe, address, gap }),
      undefined,
    );
    setBusy(false);
    if (res) {
      useConsole.getState().notify(`Patched ${res.length} × ${def?.name}`, "success");
      onOpenChange(false);
    }
  };

  const end = address > 0 ? address + footprint * count + gap * (count - 1) - 1 : 0;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>Add fixtures</DialogTitle>
          <DialogDescription>Patch one or more fixtures of the same type consecutively.</DialogDescription>
        </DialogHeader>

        <div className="grid grid-cols-6 gap-3">
          <div className="col-span-4 flex flex-col gap-1.5">
            <Label>Fixture type</Label>
            <Select value={defId} onValueChange={selectDef}>
              <SelectTrigger>
                <SelectValue placeholder="Choose…" />
              </SelectTrigger>
              <SelectContent>
                {byManufacturer.map(([mf, defs]) => (
                  <SelectGroup key={mf}>
                    <SelectLabel>{mf}</SelectLabel>
                    {defs.map((d) => (
                      <SelectItem key={d.id} value={d.id}>
                        {d.name}
                        <span className="ml-2 text-[10px] uppercase text-muted-foreground">{d.source}</span>
                      </SelectItem>
                    ))}
                  </SelectGroup>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="col-span-2 flex flex-col gap-1.5">
            <Label>&nbsp;</Label>
            <ImportButton onImported={(s) => selectDef(s.id)} />
          </div>

          <div className="col-span-4 flex flex-col gap-1.5">
            <Label>Mode</Label>
            <Select value={mode} onValueChange={setMode} disabled={!def}>
              <SelectTrigger>
                <SelectValue placeholder="Mode" />
              </SelectTrigger>
              <SelectContent>
                {def?.modes?.map((m) => (
                  <SelectItem key={m.name} value={m.name}>
                    {m.name} <span className="font-mono text-muted-foreground">· {m.footprint} ch</span>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <NumberField className="col-span-2" label="Quantity" value={count} min={1} max={512} onChange={setCount} />

          <div className="col-span-4 flex flex-col gap-1.5">
            <Label>Name</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={def?.name ?? "Name"} />
          </div>
          <NumberField
            className="col-span-2"
            label="First fixture #"
            value={firstId}
            min={0}
            onChange={setFirstId}
            placeholder="auto"
          />

          <div className="col-span-2 flex flex-col gap-1.5">
            <Label>Universe</Label>
            <Select value={String(universe)} onValueChange={(v) => setUniverse(Number(v))}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {Array.from({ length: show?.universes ?? 4 }, (_, i) => (
                  <SelectItem key={i} value={String(i + 1)}>
                    Universe {i + 1}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="col-span-2 flex flex-col gap-1.5">
            <Label>Start address</Label>
            <div className="flex gap-1">
              <Input
                type="number"
                min={0}
                max={512}
                value={address || ""}
                placeholder="auto"
                onChange={(e) => setAddress(Math.max(0, Math.min(512, Number(e.target.value) || 0)))}
              />
              <Button size="icon" variant="secondary" title="Find free address" onClick={() => void autoAddress()}>
                <Wand2 />
              </Button>
            </div>
          </div>
          <NumberField className="col-span-2" label="Gap" value={gap} min={0} max={511} onChange={setGap} />
        </div>

        <div className="rounded-md border border-border bg-panel px-3 py-2 font-mono text-[11px] text-muted-foreground">
          Footprint <span className="text-foreground">{footprint}</span> ch × {count} · Range{" "}
          <span className={cn("text-foreground", end > 512 && "text-destructive")}>
            {address > 0 ? `${universe}.${address} – ${universe}.${end}` : "auto (first free)"}
          </span>
        </div>

        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button disabled={!def || !mode || busy || end > 512} onClick={() => void submit()}>
            <Plus /> Patch
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function NumberField({
  label,
  value,
  onChange,
  min,
  max,
  placeholder,
  className,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
  min?: number;
  max?: number;
  placeholder?: string;
  className?: string;
}) {
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <Label>{label}</Label>
      <Input
        type="number"
        min={min}
        max={max}
        value={placeholder && value === 0 ? "" : value}
        placeholder={placeholder}
        onChange={(e) => {
          let v = Number(e.target.value) || 0;
          if (min !== undefined) v = Math.max(min, v);
          if (max !== undefined) v = Math.min(max, v);
          onChange(v);
        }}
      />
    </div>
  );
}

/* ----------------------------------------------------------- edit dialog */

function EditFixtureDialog({ entry, onClose }: { entry: PatchEntry | null; onClose: () => void }) {
  const show = useConsole((s) => s.show);
  const [name, setName] = React.useState("");
  const [universe, setUniverse] = React.useState(1);
  const [address, setAddress] = React.useState(1);

  React.useEffect(() => {
    if (entry) {
      setName(entry.name);
      setUniverse(entry.universe);
      setAddress(entry.address);
    }
  }, [entry]);

  const save = async () => {
    if (!entry) return;
    if (await attempt(() => PatchService.UpdateFixture(entry.id, name, universe, address), "Fixture updated")) onClose();
  };
  const remove = async () => {
    if (!entry) return;
    await guarded(() => PatchService.RemoveFixtures([entry.id]), `Removed fixture ${entry.id}`);
    onClose();
  };

  return (
    <Dialog open={entry !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>Fixture {entry?.id}</DialogTitle>
          <DialogDescription>
            {entry?.manufacturer} {entry?.model} · {entry?.mode} · {entry?.footprint} channels
          </DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-4 gap-3">
          <div className="col-span-4 flex flex-col gap-1.5">
            <Label>Name</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="col-span-2 flex flex-col gap-1.5">
            <Label>Universe</Label>
            <Select value={String(universe)} onValueChange={(v) => setUniverse(Number(v))}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {Array.from({ length: show?.universes ?? 4 }, (_, i) => (
                  <SelectItem key={i} value={String(i + 1)}>
                    Universe {i + 1}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <NumberField className="col-span-2" label="Address" value={address} min={1} max={512} onChange={setAddress} />
        </div>
        <DialogFooter className="justify-between">
          <Button variant="ghost" className="mr-auto text-destructive" onClick={() => void remove()}>
            <Trash2 /> Unpatch
          </Button>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => void save()}>Save</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
