import * as React from "react";
import { Activity, Cable, Network, Plus, RefreshCw, RotateCcw, Save, Trash2, Usb } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import {
  DriverType,
  OutputState,
  type ArtNetUniverseMap,
  type EngineStats,
  type NetworkInterface,
  type OutputConfig,
  type OutputStatus,
  type SerialPortInfo,
} from "@/lib/api";
import { cn } from "@/lib/utils";
import { OutputService, attempt, guarded, useConsole } from "@/store/console";

const ANY = "__any__";
const CUSTOM = "__custom__";

export function OutputsView() {
  const outputs = useConsole((s) => s.outputs);
  const [draft, setDraft] = React.useState<OutputConfig[] | null>(null);
  const [ifaces, setIfaces] = React.useState<NetworkInterface[]>([]);
  const [ports, setPorts] = React.useState<SerialPortInfo[]>([]);
  const [scanning, setScanning] = React.useState(false);

  const configs = React.useMemo(() => outputs.map((o) => o.config), [outputs]);
  const current = draft ?? configs;
  const dirty = draft !== null && JSON.stringify(draft) !== JSON.stringify(configs);

  const scanPorts = React.useCallback(async () => {
    setScanning(true);
    setPorts((await guarded(() => OutputService.ListSerialPorts())) ?? []);
    setScanning(false);
  }, []);

  React.useEffect(() => {
    void guarded(() => OutputService.ListNetworkInterfaces()).then((r) => setIfaces(r ?? []));
    void scanPorts();
  }, [scanPorts]);

  const update = (id: string, fn: (c: OutputConfig) => OutputConfig) =>
    setDraft(current.map((c) => (c.id === id ? fn(structuredClone(c)) : c)));

  const nextId = (prefix: string) => {
    let i = 1;
    while (current.some((c) => c.id === `${prefix}-${i}`)) i++;
    return `${prefix}-${i}`;
  };

  const addArtNet = () =>
    setDraft([
      ...current,
      {
        id: nextId("artnet"),
        name: "Art-Net",
        type: DriverType.DriverArtNet,
        enabled: false,
        artnet: { targetIp: "255.255.255.255", bindIp: "", universes: [{ universe: 1, net: 0, subNet: 0, uni: 0 }] },
      },
    ]);
  const addEnttec = () =>
    setDraft([
      ...current,
      {
        id: nextId("usb"),
        name: "Enttec DMX USB Pro",
        type: DriverType.DriverEnttec,
        enabled: false,
        enttec: { port: ports.find((p) => p.likelyEnttec)?.name ?? ports[0]?.name ?? "", universe: 1 },
      },
    ]);

  const apply = async () => {
    if (!draft) return;
    // The backend keeps outputs that failed to start (they report the error in
    // their status), so the draft is applied either way.
    await attempt(() => OutputService.SetOutputs(draft), "Outputs applied");
    useConsole.getState().setOutputs((await OutputService.GetOutputs()) ?? []);
    setDraft(null);
  };

  const statusById = new Map(outputs.map((o) => [o.config.id, o]));

  return (
    <div className="flex h-full min-h-0 gap-3 p-3">
      <EnginePanel />
      <section className="flex min-w-0 flex-1 flex-col rounded-lg border border-border bg-panel">
        <div className="flex items-center gap-2 border-b border-border px-3 py-2">
          <span className="text-[10px] font-bold uppercase tracking-widest text-muted-foreground">DMX outputs</span>
          <div className="ml-auto flex gap-1.5">
            <Button size="sm" variant="secondary" onClick={addArtNet}>
              <Network /> Add Art-Net
            </Button>
            <Button size="sm" variant="secondary" onClick={addEnttec}>
              <Usb /> Add USB DMX
            </Button>
            <Button size="sm" variant="ghost" disabled={!dirty} onClick={() => setDraft(null)}>
              <RotateCcw /> Revert
            </Button>
            <Button size="sm" disabled={!dirty} onClick={() => void apply()}>
              <Save /> Apply
            </Button>
          </div>
        </div>
        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto p-3">
          {current.length === 0 && (
            <div className="rounded-lg border border-dashed border-border p-8 text-center text-muted-foreground">
              No outputs configured.
            </div>
          )}
          {current.map((cfg) => (
            <OutputCard
              key={cfg.id}
              cfg={cfg}
              status={statusById.get(cfg.id)}
              ifaces={ifaces}
              ports={ports}
              scanning={scanning}
              onScan={() => void scanPorts()}
              onChange={(fn) => update(cfg.id, fn)}
              onRemove={() => setDraft(current.filter((c) => c.id !== cfg.id))}
            />
          ))}
        </div>
      </section>
    </div>
  );
}

/* ------------------------------------------------------------ engine panel */

function EnginePanel() {
  const fps = useConsole((s) => s.fps);
  const show = useConsole((s) => s.show);
  const [stats, setStats] = React.useState<EngineStats | null>(null);

  React.useEffect(() => {
    const load = () => void OutputService.GetEngineStats().then(setStats).catch(() => {});
    load();
    const t = setInterval(load, 1000);
    return () => clearInterval(t);
  }, []);

  const target = stats?.targetFps ?? 44;
  const healthy = fps >= target * 0.9;

  return (
    <aside className="flex w-[260px] shrink-0 flex-col gap-3 rounded-lg border border-border bg-panel p-3">
      <div className="flex items-center gap-2 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">
        <Activity className="size-3.5" /> DMX engine
      </div>
      <div className="rounded-md border border-border bg-card p-3">
        <div className="text-[10px] uppercase tracking-wider text-muted-foreground">Render rate</div>
        <div className="flex items-baseline gap-1">
          <span className={cn("font-mono text-4xl font-bold", healthy ? "text-success" : "text-warning")}>
            {fps.toFixed(1)}
          </span>
          <span className="font-mono text-sm text-muted-foreground">/ {target} fps</span>
        </div>
        <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-fader-track">
          <div
            className={cn("h-full", healthy ? "bg-success" : "bg-warning")}
            style={{ width: `${Math.min(100, (fps / target) * 100)}%` }}
          />
        </div>
      </div>
      <dl className="grid grid-cols-2 gap-x-3 gap-y-1.5 font-mono text-[12px]">
        <Stat label="Universes" value={show?.universes ?? stats?.universes ?? 0} />
        <Stat label="Frames" value={stats?.frames ?? 0} />
        <Stat label="Grand master" value={`${Math.round((stats?.grandMaster ?? 1) * 100)}%`} />
        <Stat label="Blackout" value={stats?.blackout ? "ON" : "off"} warn={stats?.blackout} />
        <Stat label="Sink errors" value={stats?.sinkErrors ?? 0} warn={(stats?.sinkErrors ?? 0) > 0} />
        <Stat label="Dropped cmds" value={stats?.droppedCommands ?? 0} warn={(stats?.droppedCommands ?? 0) > 0} />
      </dl>
      <p className="mt-auto text-[11px] leading-relaxed text-muted-foreground">
        The engine renders every universe at 44 Hz in its own goroutine, independent of the UI. Each enabled output
        receives the universes routed to it every frame.
      </p>
    </aside>
  );
}

function Stat({ label, value, warn }: { label: string; value: React.ReactNode; warn?: boolean }) {
  return (
    <>
      <dt className="font-sans text-[11px] text-muted-foreground">{label}</dt>
      <dd className={cn("text-right", warn && "text-warning")}>{value}</dd>
    </>
  );
}

/* ------------------------------------------------------------ output card */

function StatusBadge({ status }: { status?: OutputStatus }) {
  const st = status?.status;
  if (!st) return <Badge variant="outline">not applied</Badge>;
  const variant =
    st.state === OutputState.StateRunning
      ? "success"
      : st.state === OutputState.StateError
        ? "destructive"
        : st.state === OutputState.StateConnecting
          ? "warning"
          : "outline";
  return (
    <div className="flex items-center gap-2">
      <Badge variant={variant}>{st.state}</Badge>
      {st.state === OutputState.StateRunning && (
        <span className="font-mono text-[11px] text-muted-foreground">
          {st.fps.toFixed(1)} fps · {st.packetsSent} pkts
        </span>
      )}
    </div>
  );
}

function OutputCard({
  cfg,
  status,
  ifaces,
  ports,
  scanning,
  onScan,
  onChange,
  onRemove,
}: {
  cfg: OutputConfig;
  status?: OutputStatus;
  ifaces: NetworkInterface[];
  ports: SerialPortInfo[];
  scanning: boolean;
  onScan: () => void;
  onChange: (fn: (c: OutputConfig) => OutputConfig) => void;
  onRemove: () => void;
}) {
  const isArtNet = cfg.type === DriverType.DriverArtNet;
  return (
    <div className={cn("rounded-lg border bg-card", cfg.enabled ? "border-border" : "border-border/60 opacity-90")}>
      <div className="flex items-center gap-3 border-b border-border px-3 py-2">
        <Switch checked={cfg.enabled} onCheckedChange={(v) => onChange((c) => ({ ...c, enabled: v }))} />
        {isArtNet ? <Network className="size-4 text-info" /> : <Cable className="size-4 text-primary" />}
        <Input
          value={cfg.name}
          onChange={(e) => onChange((c) => ({ ...c, name: e.target.value }))}
          className="h-7 w-56 bg-transparent font-semibold"
        />
        <Badge variant="secondary">{isArtNet ? "Art-Net" : "Enttec USB Pro"}</Badge>
        <span className="font-mono text-[10px] text-muted-foreground">{cfg.id}</span>
        <div className="ml-auto flex items-center gap-3">
          <StatusBadge status={status} />
          <Button size="icon-sm" variant="ghost" className="text-muted-foreground hover:text-destructive" onClick={onRemove}>
            <Trash2 />
          </Button>
        </div>
      </div>
      {status?.status.state === OutputState.StateError && status.status.message && (
        <div className="border-b border-destructive/30 bg-destructive/10 px-3 py-1.5 font-mono text-[11px] text-destructive">
          {status.status.message}
        </div>
      )}
      <div className="p-3">
        {isArtNet && cfg.artnet ? (
          <ArtNetEditor cfg={cfg} ifaces={ifaces} onChange={onChange} />
        ) : cfg.enttec ? (
          <EnttecEditor cfg={cfg} ports={ports} scanning={scanning} onScan={onScan} onChange={onChange} />
        ) : null}
      </div>
    </div>
  );
}

function ArtNetEditor({
  cfg,
  ifaces,
  onChange,
}: {
  cfg: OutputConfig;
  ifaces: NetworkInterface[];
  onChange: (fn: (c: OutputConfig) => OutputConfig) => void;
}) {
  const show = useConsole((s) => s.show);
  const art = cfg.artnet!;
  const universes = art.universes ?? [];
  const known = ifaces.map((i) => i.broadcast);
  const [custom, setCustom] = React.useState(!known.includes(art.targetIp));

  React.useEffect(() => {
    if (known.includes(art.targetIp)) setCustom(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ifaces.length]);

  const setArt = (patch: Partial<typeof art>) => onChange((c) => ({ ...c, artnet: { ...c.artnet!, ...patch } }));
  const setRow = (i: number, patch: Partial<ArtNetUniverseMap>) =>
    setArt({ universes: universes.map((u, j) => (j === i ? { ...u, ...patch } : u)) });

  const addRow = async () => {
    const used = new Set(universes.map((u) => u.universe));
    let next = 1;
    while (used.has(next)) next++;
    const m = await OutputService.DefaultArtNetMapping(next);
    setArt({ universes: [...universes, m] });
  };

  return (
    <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] gap-4">
      <div className="flex flex-col gap-3">
        <div className="flex flex-col gap-1.5">
          <Label>Destination (broadcast / unicast)</Label>
          <Select
            value={custom ? CUSTOM : art.targetIp}
            onValueChange={(v) => {
              if (v === CUSTOM) setCustom(true);
              else {
                setCustom(false);
                setArt({ targetIp: v });
              }
            }}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {ifaces.map((i) => (
                <SelectItem key={`${i.name}-${i.broadcast}`} value={i.broadcast}>
                  <span className="font-mono">{i.broadcast}</span>
                  <span className="ml-2 text-muted-foreground">
                    {i.name}
                    {i.ip && ` (${i.ip})`}
                  </span>
                </SelectItem>
              ))}
              <SelectItem value={CUSTOM}>Unicast / custom IP…</SelectItem>
            </SelectContent>
          </Select>
          {custom && (
            <Input
              className="font-mono"
              value={art.targetIp}
              placeholder="e.g. 2.0.0.10"
              onChange={(e) => setArt({ targetIp: e.target.value.trim() })}
            />
          )}
        </div>
        <div className="flex flex-col gap-1.5">
          <Label>Send from interface</Label>
          <Select value={art.bindIp || ANY} onValueChange={(v) => setArt({ bindIp: v === ANY ? "" : v })}>
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ANY}>Any (OS routing)</SelectItem>
              {ifaces
                .filter((i) => i.ip)
                .map((i) => (
                  <SelectItem key={`${i.name}-${i.ip}`} value={i.ip}>
                    <span className="font-mono">{i.ip}</span>
                    <span className="ml-2 text-muted-foreground">{i.name}</span>
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
        </div>
        <p className="text-[11px] text-muted-foreground">UDP port 6454 · ArtDmx (OpCode 0x5000) · protocol rev. 14</p>
      </div>

      <div className="flex flex-col gap-1.5">
        <div className="flex items-center">
          <Label>Universe mapping</Label>
          <Button size="sm" variant="ghost" className="ml-auto" onClick={() => void addRow()}>
            <Plus /> Map universe
          </Button>
        </div>
        <table className="w-full text-[12px]">
          <thead className="text-[10px] uppercase tracking-wider text-muted-foreground">
            <tr className="[&>th]:px-1 [&>th]:py-1 [&>th]:text-left [&>th]:font-bold">
              <th>Internal</th>
              <th>Net</th>
              <th>SubNet</th>
              <th>Uni</th>
              <th>Port addr.</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {universes.map((u, i) => (
              <tr key={i} className="[&>td]:px-1 [&>td]:py-0.5">
                <td>
                  <Select value={String(u.universe)} onValueChange={(v) => setRow(i, { universe: Number(v) })}>
                    <SelectTrigger className="h-7">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {Array.from({ length: show?.universes ?? 4 }, (_, k) => (
                        <SelectItem key={k} value={String(k + 1)}>
                          U{k + 1}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </td>
                <td>
                  <SmallNum value={u.net} max={127} onChange={(v) => setRow(i, { net: v })} />
                </td>
                <td>
                  <SmallNum value={u.subNet} max={15} onChange={(v) => setRow(i, { subNet: v })} />
                </td>
                <td>
                  <SmallNum value={u.uni} max={15} onChange={(v) => setRow(i, { uni: v })} />
                </td>
                <td className="font-mono text-muted-foreground">
                  {(u.net << 8) | (u.subNet << 4) | u.uni}
                </td>
                <td>
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    className="text-muted-foreground hover:text-destructive"
                    onClick={() => setArt({ universes: universes.filter((_, j) => j !== i) })}
                  >
                    <Trash2 />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {universes.length === 0 && <div className="text-[11px] text-muted-foreground">No universes routed.</div>}
      </div>
    </div>
  );
}

function SmallNum({ value, max, onChange }: { value: number; max: number; onChange: (v: number) => void }) {
  return (
    <Input
      type="number"
      className="h-7 w-16"
      min={0}
      max={max}
      value={value}
      onChange={(e) => onChange(Math.max(0, Math.min(max, Number(e.target.value) || 0)))}
    />
  );
}

function EnttecEditor({
  cfg,
  ports,
  scanning,
  onScan,
  onChange,
}: {
  cfg: OutputConfig;
  ports: SerialPortInfo[];
  scanning: boolean;
  onScan: () => void;
  onChange: (fn: (c: OutputConfig) => OutputConfig) => void;
}) {
  const show = useConsole((s) => s.show);
  const ent = cfg.enttec!;
  const setEnt = (patch: Partial<typeof ent>) => onChange((c) => ({ ...c, enttec: { ...c.enttec!, ...patch } }));
  const listed = ports.some((p) => p.name === ent.port);

  return (
    <div className="grid grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)] gap-4">
      <div className="flex flex-col gap-1.5">
        <Label>Serial port (COM / tty)</Label>
        <div className="flex gap-1.5">
          <Select value={ent.port || undefined} onValueChange={(v) => setEnt({ port: v })}>
            <SelectTrigger>
              <SelectValue placeholder={ports.length ? "Select port…" : "No serial ports found"} />
            </SelectTrigger>
            <SelectContent>
              {!listed && ent.port && (
                <SelectItem value={ent.port}>
                  <span className="font-mono">{ent.port}</span>
                  <span className="ml-2 text-destructive">not connected</span>
                </SelectItem>
              )}
              {ports.map((p) => (
                <SelectItem key={p.name} value={p.name}>
                  <span className="font-mono">{p.name}</span>
                  {p.description && <span className="ml-2 text-muted-foreground">{p.description}</span>}
                  {p.likelyEnttec && <span className="ml-2 text-[10px] font-bold text-success">FTDI · DMX</span>}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button size="icon" variant="secondary" title="Rescan ports" onClick={onScan}>
            <RefreshCw className={cn(scanning && "animate-spin")} />
          </Button>
        </div>
        {ent.port && (
          <p className="font-mono text-[11px] text-muted-foreground">
            {(() => {
              const p = ports.find((x) => x.name === ent.port);
              return p?.isUsb ? `USB ${p.vid}:${p.pid}${p.serialNumber ? ` · S/N ${p.serialNumber}` : ""}` : "";
            })()}
          </p>
        )}
      </div>
      <div className="flex flex-col gap-1.5">
        <Label>Universe</Label>
        <Select value={String(ent.universe)} onValueChange={(v) => setEnt({ universe: Number(v) })}>
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {Array.from({ length: show?.universes ?? 4 }, (_, k) => (
              <SelectItem key={k} value={String(k + 1)}>
                Universe {k + 1}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p className="text-[11px] text-muted-foreground">Label 6 · 513-byte frames · auto-reconnect</p>
      </div>
    </div>
  );
}
