import * as React from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Fader } from "@/components/Fader";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { fixtureColor } from "@/lib/colors";
import { cn } from "@/lib/utils";
import { useConsole } from "@/store/console";

/* ---------------------------------------------------------- channel bank */

const PAGE = 32;

/** Direct DMX channel faders (test / park without the programmer). */
export function ChannelBank() {
  const show = useConsole((s) => s.show);
  const patch = useConsole((s) => s.patch);
  const setChannelFader = useConsole((s) => s.setChannelFader);
  const [universe, setUniverse] = React.useState(1);
  const [page, setPage] = React.useState(0);
  const universes = show?.universes ?? 4;
  const pages = Math.ceil(512 / PAGE);

  // Owner lookup for labels: channel → "fixture id · channel name"
  const owners = React.useMemo(() => {
    const m = new Map<number, { id: number; name: string }>();
    for (const p of patch) {
      if (p.universe !== universe) continue;
      for (const ch of p.channels ?? []) {
        m.set(p.address + ch.offset, { id: p.id, name: ch.name });
        if (ch.resolution === 2) m.set(p.address + (ch.fineOffset ?? 0), { id: p.id, name: `${ch.name} fine` });
      }
    }
    return m;
  }, [patch, universe]);

  const start = page * PAGE + 1;
  const channels = Array.from({ length: PAGE }, (_, i) => start + i);

  return (
    <section className="flex min-h-0 flex-1 flex-col rounded-lg border border-border bg-panel p-2">
      <div className="mb-2 flex items-center gap-2">
        <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">Channel test</span>
        <Select value={String(universe)} onValueChange={(v) => setUniverse(Number(v))}>
          <SelectTrigger className="h-7 w-36">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {Array.from({ length: universes }, (_, i) => (
              <SelectItem key={i} value={String(i + 1)}>
                Universe {i + 1}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <div className="flex items-center gap-1">
          <Button size="icon-sm" variant="ghost" disabled={page === 0} onClick={() => setPage(page - 1)}>
            <ChevronLeft />
          </Button>
          <span className="w-24 text-center font-mono text-[12px]">
            {start.toString().padStart(3, "0")}–{(start + PAGE - 1).toString().padStart(3, "0")}
          </span>
          <Button size="icon-sm" variant="ghost" disabled={page >= pages - 1} onClick={() => setPage(page + 1)}>
            <ChevronRight />
          </Button>
        </div>
        <div className="flex flex-wrap gap-0.5">
          {Array.from({ length: pages }, (_, i) => (
            <button
              key={i}
              onClick={() => setPage(i)}
              className={cn(
                "h-5 w-6 cursor-pointer rounded-sm font-mono text-[9px]",
                i === page ? "bg-primary text-primary-foreground" : "bg-secondary text-muted-foreground hover:bg-accent",
              )}
            >
              {i + 1}
            </button>
          ))}
        </div>
        <span className="ml-auto text-[10px] text-muted-foreground/70">
          Channel faders merge HTP/LTP with the programmer
        </span>
      </div>
      <div className="flex min-h-0 flex-1 items-start gap-1 overflow-x-auto pb-1">
        {channels.map((ch) => (
          <ChannelFader
            key={`${universe}-${ch}`}
            universe={universe}
            channel={ch}
            owner={owners.get(ch)}
            onChange={(v) => setChannelFader(universe, ch, v)}
          />
        ))}
      </div>
    </section>
  );
}

function ChannelFader({
  universe,
  channel,
  owner,
  onChange,
}: {
  universe: number;
  channel: number;
  owner?: { id: number; name: string };
  onChange: (v: number) => void;
}) {
  const value = useConsole((s) => s.getChannelFader(universe, channel));
  const output = useConsole((s) => s.dmx[universe]?.[channel - 1] ?? 0);
  return (
    <Fader
      value={value}
      onChange={onChange}
      output={output}
      label={channel.toString().padStart(3, "0")}
      sublabel={owner ? `${owner.id}·${owner.name}` : "—"}
      color={owner ? fixtureColor(owner.id) : undefined}
      height={240}
      width={44}
    />
  );
}
