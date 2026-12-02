import * as React from "react";
import { ArrowDownUp, Pencil, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type { Group, PatchEntry } from "@/lib/api";
import { fixtureColor, groupColor } from "@/lib/colors";
import { cn } from "@/lib/utils";
import { PatchService, attempt, useConsole } from "@/store/console";
import { Chip } from "./controls";

/** Well-known group tags (mirrors showfile.GroupTags). */
const TAGS = [
  "wash",
  "spot",
  "beam",
  "blinder",
  "strobe",
  "pixel",
  "front",
  "back",
  "side",
  "top",
  "truss",
  "floor",
  "audience",
];
const GROUP_COLORS = ["", "#ffb020", "#ff4d4f", "#3ddc84", "#3ab8ff", "#a259ff", "#ff6ec7", "#22d3ee"];

const sameSet = (a: number[], b: number[]) => a.length === b.length && a.every((x) => b.includes(x));

/** Group tiles + fixture strip: the selection side of the programmer. */
export function GroupPool() {
  const groups = useConsole((s) => s.groups);
  const selected = useConsole((s) => s.selected);
  const select = useConsole((s) => s.select);
  const patch = useConsole((s) => s.patch);
  const [editing, setEditing] = React.useState<Group | null>(null);

  const pick = (g: Group, e: React.MouseEvent) => {
    const ids = g.fixtureIds ?? [];
    if (e.shiftKey || e.ctrlKey || e.metaKey) select([...selected, ...ids.filter((id) => !selected.includes(id))]);
    else select(ids);
  };

  return (
    <section className="flex min-h-0 flex-col rounded-lg border border-border bg-panel p-2">
      <div className="mb-2 flex items-center gap-2">
        <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Groups</span>
        <span className="text-[10px] text-muted-foreground/60">Shift = add</span>
        <Button
          size="sm"
          variant="ghost"
          className="ml-auto"
          disabled={selected.length === 0}
          title="New group from the selection (keeps the selection order)"
          onClick={() => setEditing({ id: 0, name: "", fixtureIds: selected, tags: [] })}
        >
          <Plus /> Group
        </Button>
      </div>
      <div className="grid min-h-0 grid-cols-[repeat(auto-fill,minmax(104px,1fr))] content-start gap-1.5 overflow-y-auto pr-0.5">
        {groups.length === 0 && (
          <div className="col-span-full rounded-md border border-dashed border-border p-3 text-center text-[11px] text-muted-foreground">
            Select fixtures, then “+ Group”. Tags like <i>wash</i> or <i>front</i> let you (and the AI) address them by
            role.
          </div>
        )}
        {groups.map((g) => {
          const active = selected.length > 0 && sameSet(selected, g.fixtureIds ?? []);
          const color = groupColor(g.id, g.color);
          return (
            <div
              key={g.id}
              role="button"
              tabIndex={0}
              onClick={(e) => pick(g, e)}
              onKeyDown={(e) => e.key === "Enter" && select(g.fixtureIds ?? [])}
              className={cn(
                "group relative flex h-[58px] cursor-pointer flex-col justify-between overflow-hidden rounded-md border px-2 py-1.5 text-left transition-colors",
                active ? "border-primary bg-primary/10" : "border-border bg-card hover:border-muted-foreground/50",
              )}
            >
              <div className="absolute inset-x-0 top-0 h-[3px]" style={{ background: color }} />
              <div className="flex items-start gap-1">
                <span className={cn("truncate text-[12px] font-semibold", active && "text-primary")}>{g.name}</span>
                <span className="ml-auto font-mono text-[10px] text-muted-foreground">{g.fixtureIds?.length ?? 0}</span>
              </div>
              <div className="flex min-w-0 gap-1 overflow-hidden">
                {(g.tags ?? []).slice(0, 3).map((t) => (
                  <span key={t} className="rounded-sm bg-secondary px-1 text-[9px] text-muted-foreground">
                    {t}
                  </span>
                ))}
              </div>
              <button
                className="absolute right-1 bottom-1 hidden cursor-pointer rounded-sm bg-background/80 p-0.5 text-muted-foreground group-hover:block hover:text-foreground"
                title="Edit group"
                onClick={(e) => {
                  e.stopPropagation();
                  setEditing(g);
                }}
              >
                <Pencil className="size-3" />
              </button>
            </div>
          );
        })}
      </div>
      <FixtureStrip patch={patch} />
      <GroupDialog group={editing} onClose={() => setEditing(null)} />
    </section>
  );
}

/** Compact list of all fixtures with intensity feedback. */
function FixtureStrip({ patch }: { patch: PatchEntry[] }) {
  const selected = useConsole((s) => s.selected);
  const select = useConsole((s) => s.select);
  const toggle = useConsole((s) => s.toggleSelect);
  const last = React.useRef<number | null>(null);
  return (
    <div className="mt-2 border-t border-border pt-2">
      <div className="mb-1.5 flex items-center gap-2">
        <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Fixtures</span>
        <span className="font-mono text-[10px] text-muted-foreground">
          {selected.length}/{patch.length}
        </span>
        <div className="ml-auto flex gap-0.5">
          <Button size="sm" variant="ghost" onClick={() => select(patch.map((p) => p.id))}>
            All
          </Button>
          <Button size="sm" variant="ghost" onClick={() => select([])}>
            None
          </Button>
        </div>
      </div>
      <div className="flex max-h-[96px] flex-wrap gap-1 overflow-y-auto">
        {patch.map((p) => (
          <FixtureChip
            key={p.id}
            entry={p}
            selected={selected.includes(p.id)}
            onClick={(e) => {
              if (e.shiftKey && last.current !== null) {
                const ids = patch.map((x) => x.id);
                const a = ids.indexOf(last.current);
                const b = ids.indexOf(p.id);
                select([...new Set([...selected, ...ids.slice(Math.min(a, b), Math.max(a, b) + 1)])]);
              } else toggle(p.id, e.ctrlKey || e.metaKey);
              last.current = p.id;
            }}
          />
        ))}
      </div>
    </div>
  );
}

function FixtureChip({
  entry,
  selected,
  onClick,
}: {
  entry: PatchEntry;
  selected: boolean;
  onClick: (e: React.MouseEvent) => void;
}) {
  const level = useConsole((s) => {
    const u = s.dmx[entry.universe];
    if (!u) return 0;
    let max = 0;
    for (const ch of entry.channels ?? []) {
      if (ch.type === "Dimmer") return u[entry.address - 1 + ch.offset];
      if (["Red", "Green", "Blue", "White"].includes(ch.type)) max = Math.max(max, u[entry.address - 1 + ch.offset]);
    }
    return max;
  });
  return (
    <button
      onClick={onClick}
      title={`${entry.name} · ${entry.manufacturer} ${entry.model} · ${entry.universe}.${entry.address}`}
      className={cn(
        "relative flex h-7 min-w-[38px] cursor-pointer items-center justify-center overflow-hidden rounded-sm border px-1.5 font-mono text-[11px] font-bold transition-colors",
        selected
          ? "border-primary bg-primary/15 text-primary"
          : "border-border bg-card hover:border-muted-foreground/50",
      )}
    >
      <span className="absolute inset-y-0 left-0 w-[2px]" style={{ background: fixtureColor(entry.id) }} />
      {entry.id}
      <span className="absolute inset-x-0 bottom-0 h-[2px] bg-fader-track">
        <span className="block h-full bg-level" style={{ width: `${(level / 255) * 100}%` }} />
      </span>
    </button>
  );
}

/* ---------------------------------------------------------------- dialog */

function GroupDialog({ group, onClose }: { group: Group | null; onClose: () => void }) {
  const patch = useConsole((s) => s.patch);
  const selected = useConsole((s) => s.selected);
  const [name, setName] = React.useState("");
  const [color, setColor] = React.useState("");
  const [tags, setTags] = React.useState<string[]>([]);
  const [ids, setIds] = React.useState<number[]>([]);
  const [tagText, setTagText] = React.useState("");

  React.useEffect(() => {
    if (!group) return;
    setName(group.name);
    setColor(group.color ?? "");
    setTags(group.tags ?? []);
    setIds(group.fixtureIds ?? []);
    setTagText("");
  }, [group]);

  const byId = new Map(patch.map((p) => [p.id, p]));
  const sortBy = (axis: "x" | "y" | "z" | "id") =>
    setIds(
      [...ids].sort((a, b) => {
        const pa = byId.get(a);
        const pb = byId.get(b);
        if (!pa || !pb || axis === "id") return a - b;
        return pa.position[axis] - pb.position[axis] || a - b;
      }),
    );
  const toggleTag = (t: string) => setTags(tags.includes(t) ? tags.filter((x) => x !== t) : [...tags, t]);

  const save = async () => {
    const ok = await attempt(
      () => PatchService.SaveGroup({ id: group!.id, name: name.trim() || "Group", fixtureIds: ids, tags, color }),
      group!.id ? "Group updated" : "Group created",
    );
    if (ok) onClose();
  };

  return (
    <Dialog open={group !== null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{group?.id ? "Edit group" : "New group"}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col gap-3">
          <Input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Name (e.g. Front Washes)"
            autoFocus
          />
          <div>
            <div className="mb-1 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Colour</div>
            <div className="flex gap-1.5">
              {GROUP_COLORS.map((c) => (
                <button
                  key={c || "auto"}
                  title={c || "Automatic"}
                  onClick={() => setColor(c)}
                  className={cn(
                    "size-6 cursor-pointer rounded-sm border-2",
                    color === c ? "border-foreground" : "border-transparent",
                    !c && "bg-[conic-gradient(#ffb020,#3ab8ff,#a259ff,#3ddc84,#ffb020)] opacity-60",
                  )}
                  style={c ? { background: c } : undefined}
                />
              ))}
            </div>
          </div>
          <div>
            <div className="mb-1 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
              Tags / roles
            </div>
            <div className="flex flex-wrap gap-1">
              {[...new Set([...TAGS, ...tags])].map((t) => (
                <Chip key={t} active={tags.includes(t)} onClick={() => toggleTag(t)}>
                  {t}
                </Chip>
              ))}
              <input
                value={tagText}
                onChange={(e) => setTagText(e.target.value)}
                onKeyDown={(e) => {
                  const t = tagText.trim().toLowerCase();
                  if (e.key === "Enter" && t) {
                    if (!tags.includes(t)) setTags([...tags, t]);
                    setTagText("");
                  }
                }}
                placeholder="+ tag"
                className="h-6 w-20 rounded-sm border border-input bg-background px-1.5 text-[11px] outline-none"
              />
            </div>
          </div>
          <div>
            <div className="mb-1 flex items-center gap-1">
              <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
                Fixtures in chase order ({ids.length})
              </span>
              <ArrowDownUp className="ml-auto size-3 text-muted-foreground" />
              {(["x", "y", "z", "id"] as const).map((a) => (
                <Chip
                  key={a}
                  onClick={() => sortBy(a)}
                  title={a === "id" ? "Sort by fixture number" : `Sort along the ${a.toUpperCase()} axis`}
                >
                  {a === "id" ? "#" : a.toUpperCase()}
                </Chip>
              ))}
              <Chip onClick={() => setIds(selected)} disabled={selected.length === 0} title="Use the current selection">
                = sel
              </Chip>
            </div>
            <div className="flex max-h-28 flex-wrap gap-1 overflow-y-auto rounded-md border border-border p-1.5">
              {ids.map((id, i) => (
                <span key={id} className="rounded-sm bg-secondary px-1.5 py-0.5 font-mono text-[10px]">
                  <span className="text-muted-foreground">{i + 1}·</span>
                  {id}
                </span>
              ))}
            </div>
          </div>
        </div>
        <DialogFooter>
          {group?.id ? (
            <Button
              variant="ghost"
              className="mr-auto text-destructive"
              onClick={() =>
                void attempt(() => PatchService.DeleteGroup(group.id), "Group deleted").then((ok) => ok && onClose())
              }
            >
              <Trash2 /> Delete
            </Button>
          ) : null}
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => void save()} disabled={ids.length === 0}>
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
