import * as React from "react";
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  ImagePlus,
  Layers,
  Library,
  Loader2,
  Lock,
  Plus,
  Search,
  Sparkles,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import { ColorWheelSwatch, PrismIcon } from "@/components/CapabilityIcons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  AIService,
  ChannelType,
  FixtureSource,
  Resolution,
  type AISettings,
  type Capability,
  type Channel,
  type FixtureDefinition,
  type FixtureMode,
  type FixtureSummary,
  type ProviderMeta,
} from "@/lib/api";
import { channelTypeColor } from "@/lib/colors";
import { cn, errorMessage } from "@/lib/utils";
import { PatchService, guarded, useConsole } from "@/store/console";

const ALL_CHANNEL_TYPES: ChannelType[] = [
  ChannelType.TypeDimmer,
  ChannelType.TypeRed,
  ChannelType.TypeGreen,
  ChannelType.TypeBlue,
  ChannelType.TypeWhite,
  ChannelType.TypeAmber,
  ChannelType.TypeUV,
  ChannelType.TypeCyan,
  ChannelType.TypeMagenta,
  ChannelType.TypeYellow,
  ChannelType.TypeCTO,
  ChannelType.TypePan,
  ChannelType.TypeTilt,
  ChannelType.TypeSpeed,
  ChannelType.TypeShutter,
  ChannelType.TypeStrobe,
  ChannelType.TypeColorWheel,
  ChannelType.TypeGobo,
  ChannelType.TypeGoboRotation,
  ChannelType.TypePrism,
  ChannelType.TypePrismRotation,
  ChannelType.TypeZoom,
  ChannelType.TypeFocus,
  ChannelType.TypeIris,
  ChannelType.TypeFrost,
  ChannelType.TypeEffect,
  ChannelType.TypeControl,
  ChannelType.TypeGeneric,
];

const CATEGORIES = ["Moving Head", "Wash", "Par", "Dimmer", "Strobe", "Beam", "Other"];

const DEFAULT_COLOR_WHEEL_CAPS: Capability[] = [
  { from: 0, to: 15, description: "Open / White", wheelMode: "solid", color: "#ffffff" },
  { from: 16, to: 31, description: "Red", wheelMode: "solid", color: "#ff1515" },
  { from: 32, to: 47, description: "Red / Orange", wheelMode: "split", color: "#ff1515", color2: "#ff7a00" },
  { from: 48, to: 63, description: "Orange", wheelMode: "solid", color: "#ff7a00" },
  { from: 64, to: 79, description: "Yellow", wheelMode: "solid", color: "#ffe61a" },
  { from: 80, to: 95, description: "Green", wheelMode: "solid", color: "#15e030" },
  { from: 96, to: 111, description: "Cyan", wheelMode: "solid", color: "#1ad8ff" },
  { from: 112, to: 127, description: "Blue", wheelMode: "solid", color: "#1a40ff" },
  { from: 128, to: 143, description: "Blue / Magenta", wheelMode: "split", color: "#1a40ff", color2: "#ff20b8" },
  { from: 144, to: 159, description: "Magenta", wheelMode: "solid", color: "#ff20b8" },
  { from: 160, to: 175, description: "UV", wheelMode: "solid", color: "#731aff" },
  { from: 176, to: 215, description: "Scroll CW (langsam–schnell)", wheelMode: "scroll_cw" },
  { from: 216, to: 255, description: "Scroll CCW (langsam–schnell)", wheelMode: "scroll_ccw" },
];

const DEFAULT_SHUTTER_CAPS: Capability[] = [
  { from: 0, to: 7, description: "Closed", shutterKind: "closed" },
  { from: 8, to: 15, description: "Open", shutterKind: "open" },
  { from: 16, to: 239, description: "Strobe slow–fast", shutterKind: "strobe" },
  { from: 240, to: 255, description: "Open", shutterKind: "open" },
];

const DEFAULT_GOBO_CAPS: Capability[] = [
  { from: 0, to: 15, description: "Open" },
  { from: 16, to: 31, description: "Gobo 1" },
  { from: 32, to: 47, description: "Gobo 2" },
  { from: 48, to: 63, description: "Gobo 3" },
  { from: 64, to: 127, description: "Gobo 1 Shake", rotationMode: "shake" },
  { from: 128, to: 191, description: "Wheel Scroll CW", rotationMode: "cw" },
  { from: 192, to: 255, description: "Wheel Scroll CCW", rotationMode: "ccw" },
];

const DEFAULT_GOBO_ROT_CAPS: Capability[] = [
  { from: 0, to: 127, description: "Index 0°–360°", rotationMode: "index" },
  { from: 128, to: 189, description: "CW langsam–schnell", rotationMode: "cw" },
  { from: 190, to: 193, description: "Stop", rotationMode: "stop" },
  { from: 194, to: 255, description: "CCW langsam–schnell", rotationMode: "ccw" },
];

const DEFAULT_PRISM_CAPS: Capability[] = [
  { from: 0, to: 15, description: "Open (kein Prisma)", prismKind: "none" },
  { from: 16, to: 95, description: "3-fach Kreis", prismKind: "circular", prismFacets: 3 },
  { from: 96, to: 175, description: "5-fach Linie", prismKind: "linear", prismFacets: 5 },
  { from: 176, to: 255, description: "8-fach Scatter", prismKind: "random", prismFacets: 8 },
];

function recomputeMode(mode: FixtureMode): FixtureMode {
  let slot = 0;
  const channels = (mode.channels ?? []).map((ch) => {
    const is16 = ch.resolution === Resolution.Bit16;
    const offset = slot;
    const fineOffset = is16 ? slot + 1 : 0;
    slot += is16 ? 2 : 1;
    return {
      ...ch,
      resolution: is16 ? Resolution.Bit16 : Resolution.Bit8,
      offset,
      fineOffset: is16 ? fineOffset : undefined,
    };
  });
  return {
    ...mode,
    footprint: Math.max(1, slot),
    channels,
  };
}

function emptyFixtureDefinition(): FixtureDefinition {
  const mode = recomputeMode({
    name: "Standard",
    footprint: 4,
    channels: [
      { name: "Dimmer", type: ChannelType.TypeDimmer, resolution: Resolution.Bit8, offset: 0, default: 0, highlight: 1 },
      { name: "Red", type: ChannelType.TypeRed, resolution: Resolution.Bit8, offset: 1, default: 0, highlight: 1 },
      { name: "Green", type: ChannelType.TypeGreen, resolution: Resolution.Bit8, offset: 2, default: 0, highlight: 1 },
      { name: "Blue", type: ChannelType.TypeBlue, resolution: Resolution.Bit8, offset: 3, default: 0, highlight: 1 },
    ],
  });
  return {
    id: "",
    manufacturer: "Custom",
    name: "New Fixture",
    category: "Par",
    source: FixtureSource.SourceUser,
    modes: [mode],
    panRange: 540,
    tiltRange: 270,
  };
}

/** Scales an uploaded image to max 128×128 PNG data URI (or keeps compact SVG). */
async function readGoboImageAsDataURI(file: File): Promise<string> {
  if (file.type === "image/svg+xml" && file.size <= 32 * 1024) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result ?? ""));
      reader.onerror = () => reject(new Error("Could not read SVG file"));
      reader.readAsDataURL(file);
    });
  }
  const url = URL.createObjectURL(file);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error("Could not decode image"));
      el.src = url;
    });
    const maxDim = 128;
    const scale = Math.min(1, maxDim / Math.max(img.width || 1, img.height || 1));
    const w = Math.max(1, Math.round(img.width * scale));
    const h = Math.max(1, Math.round(img.height * scale));
    const canvas = document.createElement("canvas");
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("Canvas unavailable");
    ctx.drawImage(img, 0, 0, w, h);
    return canvas.toDataURL("image/png");
  } finally {
    URL.revokeObjectURL(url);
  }
}

export function FixtureLibraryDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const definitions = useConsole((s) => s.definitions);
  const refreshDefinitions = useConsole((s) => s.refreshDefinitions);
  const refreshPatch = useConsole((s) => s.refreshPatch);
  const notify = useConsole((s) => s.notify);

  const [query, setQuery] = React.useState("");
  const [filter, setFilter] = React.useState<"all" | "custom" | "builtin">("all");
  const [selectedId, setSelectedId] = React.useState<string | null>(null);
  const [draft, setDraft] = React.useState<FixtureDefinition | null>(null);
  const [modeIdx, setModeIdx] = React.useState(0);
  const [expandedCh, setExpandedCh] = React.useState<Record<number, boolean>>({});
  const [dirty, setDirty] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [aiMapOpen, setAiMapOpen] = React.useState(false);
  const [matrixOpen, setMatrixOpen] = React.useState(false);
  const [matCols, setMatCols] = React.useState(4);
  const [matRows, setMatRows] = React.useState(1);
  const [matTpl, setMatTpl] = React.useState<"rgb" | "rgbw" | "drgbw">("rgbw");
  const [matOrder, setMatOrder] = React.useState<"perPixel" | "perChannel">("perPixel");

  const loadDefinition = React.useCallback(async (id: string) => {
    const def = await guarded(() => PatchService.GetDefinition(id));
    if (!def) return;
    setSelectedId(def.id);
    setDraft(structuredClone(def));
    setModeIdx(0);
    setExpandedCh({});
    setDirty(false);
  }, []);

  React.useEffect(() => {
    if (!open) return;
    void refreshDefinitions();
  }, [open, refreshDefinitions]);

  React.useEffect(() => {
    if (open && !draft && definitions.length > 0) {
      const preferred = definitions.find((d) => d.source !== FixtureSource.SourceBuiltin) ?? definitions[0];
      if (preferred) void loadDefinition(preferred.id);
    }
  }, [open, draft, definitions, loadDefinition]);

  const filtered = React.useMemo(() => {
    const q = query.trim().toLowerCase();
    return definitions.filter((d) => {
      if (filter === "builtin" && d.source !== FixtureSource.SourceBuiltin) return false;
      if (filter === "custom" && d.source === FixtureSource.SourceBuiltin) return false;
      if (!q) return true;
      return `${d.manufacturer} ${d.name} ${d.category}`.toLowerCase().includes(q);
    });
  }, [definitions, query, filter]);

  const confirmDiscard = () => !dirty || window.confirm("Ungespeicherte Änderungen verwerfen?");

  const handleSelect = (item: FixtureSummary) => {
    if (item.id === selectedId && draft) return;
    if (!confirmDiscard()) return;
    void loadDefinition(item.id);
  };

  const handleNew = () => {
    if (!confirmDiscard()) return;
    setSelectedId(null);
    setDraft(emptyFixtureDefinition());
    setModeIdx(0);
    setExpandedCh({});
    setDirty(true);
  };

  const handleImport = async () => {
    const res = await guarded(() => PatchService.ImportFixture());
    if (!res) return;
    await refreshDefinitions();
    notify(`Importiert: ${res.manufacturer} ${res.name}`, "success");
    await loadDefinition(res.id);
  };

  const handleDuplicate = async (sourceId?: string) => {
    const id = sourceId ?? draft?.id;
    if (!id) return;
    const dup = await guarded(() => PatchService.DuplicateDefinition(id, ""));
    if (!dup) return;
    await refreshDefinitions();
    setSelectedId(dup.id);
    setDraft(structuredClone(dup));
    setModeIdx(0);
    setExpandedCh({});
    setDirty(false);
    notify(`Dupliziert als "${dup.name}"`, "success");
  };

  const handleDelete = async () => {
    if (!draft?.id) return;
    if (!window.confirm(`Fixture "${draft.manufacturer} ${draft.name}" wirklich löschen?`)) return;
    const ok = await guarded(async () => {
      await PatchService.DeleteDefinition(draft.id);
      return true;
    });
    if (!ok) return;
    await refreshDefinitions();
    setDraft(null);
    setSelectedId(null);
    setDirty(false);
    notify(`"${draft.name}" gelöscht`, "info");
  };

  const handleSave = async () => {
    if (!draft) return;
    setSaving(true);
    try {
      const normalized: FixtureDefinition = {
        ...draft,
        modes: (draft.modes ?? []).map(recomputeMode),
      };
      const saved = await PatchService.SaveDefinition(normalized);
      if (saved) {
        await Promise.all([refreshDefinitions(), refreshPatch()]);
        setSelectedId(saved.id);
        setDraft(structuredClone(saved));
        setDirty(false);
        notify(`Fixture "${saved.manufacturer} ${saved.name}" gespeichert`, "success");
      }
    } catch (err) {
      notify(errorMessage(err), "error");
    } finally {
      setSaving(false);
    }
  };

  const updateDraft = (fn: (prev: FixtureDefinition) => FixtureDefinition) => {
    setDraft((prev) => (prev ? fn(prev) : prev));
    setDirty(true);
  };

  const modes = draft?.modes ?? [];
  const activeMode = modes[modeIdx] ?? modes[0];
  const isReadOnly = draft?.source === FixtureSource.SourceBuiltin;

  const updateActiveMode = (fn: (m: FixtureMode) => FixtureMode) => {
    updateDraft((prev) => {
      const nextModes = (prev.modes ?? []).map((m, i) => (i === modeIdx ? recomputeMode(fn(m)) : m));
      return { ...prev, modes: nextModes };
    });
  };

  const addChannels = (toAdd: Omit<Channel, "offset">[], autoExpandLast = false) => {
    if (isReadOnly || !activeMode) return;
    const prevLen = activeMode.channels?.length ?? 0;
    updateActiveMode((m) => ({
      ...m,
      channels: [
        ...(m.channels ?? []),
        ...toAdd.map((c) => ({ ...c, offset: 0 })),
      ],
    }));
    if (autoExpandLast) {
      setExpandedCh((prev) => ({ ...prev, [prevLen + toAdd.length - 1]: true }));
    }
  };

  return (
    <Dialog open={open} onOpenChange={(next) => (next || confirmDiscard()) && onOpenChange(next)}>
      <DialogContent className="flex h-[84vh] w-[94vw] max-w-6xl flex-col gap-0 overflow-hidden p-0">
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-border bg-panel px-4 pr-10">
          <Library className="size-4 text-primary" />
          <DialogTitle>Fixture Library</DialogTitle>
          <Badge variant="outline" className="font-mono text-[10px]">
            {definitions.length} Typen
          </Badge>
          {dirty && <Badge variant="warning">Ungespeichert</Badge>}
        </div>

        <div className="flex min-h-0 flex-1">
          {/* Left sidebar: list of fixtures */}
          <aside className="flex w-72 shrink-0 flex-col border-r border-border bg-panel/60">
            <div className="flex flex-col gap-2 border-b border-border p-2.5">
              <div className="relative">
                <Search className="pointer-events-none absolute top-2 left-2 size-3.5 text-muted-foreground" />
                <Input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Suchen..."
                  className="h-7 pl-7 text-[12px]"
                />
              </div>
              <div className="grid grid-cols-3 gap-1">
                {(
                  [
                    ["all", "Alle"],
                    ["custom", "Eigene"],
                    ["builtin", "Built-in"],
                  ] as const
                ).map(([k, label]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setFilter(k)}
                    className={cn(
                      "cursor-pointer rounded-sm border py-1 text-[10px] font-semibold transition-colors",
                      filter === k
                        ? "border-primary bg-primary/15 text-primary"
                        : "border-border bg-background text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {label}
                  </button>
                ))}
              </div>
              <div className="flex gap-1.5">
                <Button size="sm" className="flex-1" onClick={handleNew}>
                  <Plus /> Neu
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  className="flex-1"
                  onClick={() => void handleImport()}
                  title="OFL (.json) oder GDTF (.gdtf) importieren"
                >
                  <Upload /> Import
                </Button>
              </div>
            </div>

            <div className="min-h-0 flex-1 overflow-y-auto p-1.5">
              {filtered.length === 0 ? (
                <div className="p-4 text-center text-[11px] text-muted-foreground">Keine Fixtures gefunden.</div>
              ) : (
                <div className="flex flex-col gap-1">
                  {filtered.map((item) => {
                    const active = item.id === selectedId && draft?.id === item.id;
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => handleSelect(item)}
                        className={cn(
                          "flex cursor-pointer flex-col gap-0.5 rounded-md border px-2.5 py-2 text-left transition-colors",
                          active
                            ? "border-primary bg-primary/12"
                            : "border-transparent bg-background/50 hover:border-border hover:bg-accent/40",
                        )}
                      >
                        <div className="flex items-center justify-between gap-1.5">
                          <span className="truncate text-[12px] font-semibold text-foreground">{item.name}</span>
                          <Badge
                            variant={
                              item.source === FixtureSource.SourceBuiltin
                                ? "outline"
                                : item.source === FixtureSource.SourceUser
                                  ? "info"
                                  : "secondary"
                            }
                            className="shrink-0 text-[8.5px]"
                          >
                            {item.source}
                          </Badge>
                        </div>
                        <div className="flex items-center justify-between text-[10px] text-muted-foreground">
                          <span className="truncate">{item.manufacturer}</span>
                          <span className="font-mono">
                            {(item.modes ?? []).map((m) => `${m.footprint}ch`).join(" / ")}
                          </span>
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </aside>

          {/* Right pane: multi-mode fixture editor */}
          <section className="flex min-w-0 flex-1 flex-col bg-background">
            {!draft ? (
              <div className="flex flex-1 flex-col items-center justify-center gap-3 p-8 text-center text-muted-foreground">
                <Library className="size-8 opacity-40" />
                <div className="text-[12px]">Wähle ein Fixture links aus oder erstelle ein eigenes Profil.</div>
                <Button size="sm" onClick={handleNew}>
                  <Plus /> Neues Fixture erstellen
                </Button>
              </div>
            ) : (
              <>
                {isReadOnly && (
                  <div className="flex items-center justify-between gap-3 border-b border-border bg-panel/80 px-4 py-2 text-[11px]">
                    <span className="flex items-center gap-1.5 text-muted-foreground">
                      <Lock className="size-3.5 text-warning" />
                      Built-in Fixture ist schreibgeschützt. Dupliziere es, um Kanäle, Farbrad oder Gobos anzupassen.
                    </span>
                    <Button size="sm" onClick={() => void handleDuplicate(draft.id)}>
                      <Copy /> Duplizieren & Bearbeiten
                    </Button>
                  </div>
                )}

                {/* Metadata */}
                <div className="grid grid-cols-12 gap-2 border-b border-border bg-panel/30 p-3">
                  <div className="col-span-3 flex flex-col gap-1">
                    <Label className="text-[10px]">Hersteller</Label>
                    <Input
                      value={draft.manufacturer}
                      disabled={isReadOnly}
                      onChange={(e) => updateDraft((p) => ({ ...p, manufacturer: e.target.value }))}
                      className="h-7 text-[12px]"
                    />
                  </div>
                  <div className="col-span-4 flex flex-col gap-1">
                    <Label className="text-[10px]">Fixture Name</Label>
                    <Input
                      value={draft.name}
                      disabled={isReadOnly}
                      onChange={(e) => updateDraft((p) => ({ ...p, name: e.target.value }))}
                      className="h-7 text-[12px]"
                    />
                  </div>
                  <div className="col-span-3 flex flex-col gap-1">
                    <Label className="text-[10px]">Kategorie</Label>
                    <Select
                      value={draft.category || "Other"}
                      disabled={isReadOnly}
                      onValueChange={(v) => updateDraft((p) => ({ ...p, category: v }))}
                    >
                      <SelectTrigger className="h-7 text-[12px]">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {CATEGORIES.map((c) => (
                          <SelectItem key={c} value={c}>
                            {c}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="col-span-1 flex flex-col gap-1">
                    <Label className="text-[10px]" title="Pan-Bereich in Grad">
                      Pan °
                    </Label>
                    <Input
                      type="number"
                      min={0}
                      max={1080}
                      disabled={isReadOnly}
                      value={draft.panRange || 540}
                      onChange={(e) => updateDraft((p) => ({ ...p, panRange: Number(e.target.value) || 0 }))}
                      className="h-7 font-mono text-[11px]"
                    />
                  </div>
                  <div className="col-span-1 flex flex-col gap-1">
                    <Label className="text-[10px]" title="Tilt-Bereich in Grad">
                      Tilt °
                    </Label>
                    <Input
                      type="number"
                      min={0}
                      max={540}
                      disabled={isReadOnly}
                      value={draft.tiltRange || 270}
                      onChange={(e) => updateDraft((p) => ({ ...p, tiltRange: Number(e.target.value) || 0 }))}
                      className="h-7 font-mono text-[11px]"
                    />
                  </div>
                </div>

                {/* Mode tabs */}
                <div className="flex flex-wrap items-center gap-1.5 border-b border-border bg-panel/20 px-3 py-2">
                  <span className="flex items-center gap-1 text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                    <Layers className="size-3" /> Modi:
                  </span>
                  {modes.map((m, idx) => (
                    <button
                      key={idx}
                      type="button"
                      onClick={() => {
                        setModeIdx(idx);
                        setExpandedCh({});
                      }}
                      className={cn(
                        "cursor-pointer rounded-sm border px-2 py-0.5 text-[11px] font-medium transition-colors",
                        idx === modeIdx
                          ? "border-primary bg-primary/15 text-primary"
                          : "border-border bg-background text-muted-foreground hover:text-foreground",
                      )}
                    >
                      {m.name} <span className="font-mono text-[10px] opacity-75">({m.footprint}ch)</span>
                    </button>
                  ))}
                  {!isReadOnly && (
                    <>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="h-6 px-1.5 text-[10px]"
                        onClick={() => {
                          const newMode = recomputeMode({
                            name: `Mode ${modes.length + 1}`,
                            footprint: 1,
                            channels: [
                              {
                                name: "Dimmer",
                                type: ChannelType.TypeDimmer,
                                resolution: Resolution.Bit8,
                                offset: 0,
                                default: 0,
                                highlight: 1,
                              },
                            ],
                          });
                          updateDraft((p) => ({ ...p, modes: [...(p.modes ?? []), newMode] }));
                          setModeIdx(modes.length);
                          setExpandedCh({});
                        }}
                      >
                        <Plus /> Modus
                      </Button>
                      {activeMode && (
                        <div className="ml-auto flex items-center gap-1.5">
                          <Input
                            value={activeMode.name}
                            onChange={(e) => updateActiveMode((m) => ({ ...m, name: e.target.value }))}
                            className="h-6 w-32 text-[11px]"
                            title="Modus-Name"
                          />
                          <Button
                            size="icon-sm"
                            variant="ghost"
                            title="Modus duplizieren"
                            onClick={() => {
                              const copy = structuredClone(activeMode);
                              copy.name = `${activeMode.name} Copy`;
                              updateDraft((p) => ({ ...p, modes: [...(p.modes ?? []), copy] }));
                              setModeIdx(modes.length);
                            }}
                          >
                            <Copy />
                          </Button>
                          <Button
                            size="icon-sm"
                            variant="ghost"
                            disabled={modes.length <= 1}
                            title="Modus löschen"
                            onClick={() => {
                              updateDraft((p) => ({
                                ...p,
                                modes: (p.modes ?? []).filter((_, i) => i !== modeIdx),
                              }));
                              setModeIdx(Math.max(0, modeIdx - 1));
                            }}
                          >
                            <Trash2 />
                          </Button>
                        </div>
                      )}
                    </>
                  )}
                </div>

                {/* Quick-add channel blocks */}
                {!isReadOnly && activeMode && (
                  <div className="flex flex-wrap items-center gap-1 border-b border-border px-3 py-1.5 text-[10px]">
                    <span className="mr-1 font-semibold uppercase tracking-wider text-muted-foreground">
                      Quick-Add:
                    </span>
                    <QuickBtn
                      label="+ Dimmer"
                      onClick={() =>
                        addChannels([
                          { name: "Dimmer", type: ChannelType.TypeDimmer, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                        ])
                      }
                    />
                    <QuickBtn
                      label="+ RGB"
                      onClick={() =>
                        addChannels([
                          { name: "Red", type: ChannelType.TypeRed, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                          { name: "Green", type: ChannelType.TypeGreen, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                          { name: "Blue", type: ChannelType.TypeBlue, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                        ])
                      }
                    />
                    <QuickBtn
                      label="+ RGBW"
                      onClick={() =>
                        addChannels([
                          { name: "Red", type: ChannelType.TypeRed, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                          { name: "Green", type: ChannelType.TypeGreen, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                          { name: "Blue", type: ChannelType.TypeBlue, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                          { name: "White", type: ChannelType.TypeWhite, resolution: Resolution.Bit8, default: 0, highlight: 1 },
                        ])
                      }
                    />
                    <QuickBtn
                      label="+ Pan/Tilt 16-bit"
                      onClick={() =>
                        addChannels([
                          { name: "Pan", type: ChannelType.TypePan, resolution: Resolution.Bit16, default: 0.5, highlight: 0.5 },
                          { name: "Tilt", type: ChannelType.TypeTilt, resolution: Resolution.Bit16, default: 0.5, highlight: 0.5 },
                        ])
                      }
                    />
                    <QuickBtn
                      label="+ Shutter / Strobe"
                      onClick={() =>
                        addChannels(
                          [
                            {
                              name: "Shutter",
                              type: ChannelType.TypeShutter,
                              resolution: Resolution.Bit8,
                              default: 1,
                              highlight: 1,
                              capabilities: structuredClone(DEFAULT_SHUTTER_CAPS),
                            },
                          ],
                          true,
                        )
                      }
                    />
                    <QuickBtn
                      label="+ Color Wheel"
                      onClick={() =>
                        addChannels(
                          [
                            {
                              name: "Color Wheel",
                              type: ChannelType.TypeColorWheel,
                              resolution: Resolution.Bit8,
                              default: 0,
                              highlight: 0,
                              capabilities: structuredClone(DEFAULT_COLOR_WHEEL_CAPS),
                            },
                          ],
                          true,
                        )
                      }
                    />
                    <QuickBtn
                      label="+ Gobo"
                      onClick={() =>
                        addChannels(
                          [
                            {
                              name: "Gobo",
                              type: ChannelType.TypeGobo,
                              resolution: Resolution.Bit8,
                              default: 0,
                              highlight: 0,
                              capabilities: structuredClone(DEFAULT_GOBO_CAPS),
                            },
                          ],
                          true,
                        )
                      }
                    />
                    <QuickBtn
                      label="+ Gobo Rotation"
                      onClick={() =>
                        addChannels(
                          [
                            {
                              name: "Gobo Rotation",
                              type: ChannelType.TypeGoboRotation,
                              resolution: Resolution.Bit8,
                              default: 0,
                              highlight: 0,
                              capabilities: structuredClone(DEFAULT_GOBO_ROT_CAPS),
                            },
                          ],
                          true,
                        )
                      }
                    />
                    <QuickBtn
                      label="+ Prism"
                      onClick={() =>
                        addChannels(
                          [
                            {
                              name: "Prism",
                              type: ChannelType.TypePrism,
                              resolution: Resolution.Bit8,
                              default: 0,
                              highlight: 0,
                              capabilities: structuredClone(DEFAULT_PRISM_CAPS),
                            },
                          ],
                          true,
                        )
                      }
                    />
                    <QuickBtn
                      label="+ Prism Rotation"
                      onClick={() =>
                        addChannels(
                          [
                            {
                              name: "Prism Rotation",
                              type: ChannelType.TypePrismRotation,
                              resolution: Resolution.Bit8,
                              default: 0,
                              highlight: 0,
                              capabilities: structuredClone(DEFAULT_GOBO_ROT_CAPS),
                            },
                          ],
                          true,
                        )
                      }
                    />
                    <QuickBtn
                      label="+ Pixel / Matrix"
                      onClick={() => setMatrixOpen((v) => !v)}
                    />
                    <QuickBtn
                      label="+ Kanal"
                      onClick={() =>
                        addChannels([
                          {
                            name: `Channel ${(activeMode.channels?.length ?? 0) + 1}`,
                            type: ChannelType.TypeGeneric,
                            resolution: Resolution.Bit8,
                            default: 0,
                            highlight: 0,
                          },
                        ])
                      }
                    />
                  </div>
                )}

                {!isReadOnly && activeMode && matrixOpen && (
                  <div className="flex flex-wrap items-center gap-2 border-b border-border bg-primary/5 px-3 py-2 text-[11px]">
                    <span className="font-semibold text-primary">Pixel / Matrix hinzufügen:</span>
                    <label className="flex items-center gap-1 text-[10px] text-muted-foreground">
                      Spalten
                      <Input
                        type="number"
                        min={1}
                        max={32}
                        value={matCols}
                        onChange={(e) => setMatCols(Math.max(1, Math.min(32, Number(e.target.value) || 1)))}
                        className="h-6 w-12 font-mono text-[11px]"
                      />
                    </label>
                    <span className="text-muted-foreground">×</span>
                    <label className="flex items-center gap-1 text-[10px] text-muted-foreground">
                      Zeilen
                      <Input
                        type="number"
                        min={1}
                        max={32}
                        value={matRows}
                        onChange={(e) => setMatRows(Math.max(1, Math.min(32, Number(e.target.value) || 1)))}
                        className="h-6 w-12 font-mono text-[11px]"
                      />
                    </label>
                    <Select value={matTpl} onValueChange={(v) => setMatTpl(v as "rgb" | "rgbw" | "drgbw")}>
                      <SelectTrigger className="h-6 w-32 text-[10.5px]">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="rgb">RGB</SelectItem>
                        <SelectItem value="rgbw">RGBW</SelectItem>
                        <SelectItem value="drgbw">Dimmer + RGBW</SelectItem>
                      </SelectContent>
                    </Select>
                    <Select value={matOrder} onValueChange={(v) => setMatOrder(v as "perPixel" | "perChannel")}>
                      <SelectTrigger className="h-6 w-28 text-[10.5px]">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="perPixel">Per Pixel</SelectItem>
                        <SelectItem value="perChannel">Per Kanal</SelectItem>
                      </SelectContent>
                    </Select>
                    <Button
                      type="button"
                      size="sm"
                      className="h-6 px-2.5 text-[10.5px]"
                      onClick={() => {
                        const count = matCols * matRows;
                        const tpl: { label: string; type: ChannelType }[] =
                          matTpl === "rgb"
                            ? [
                                { label: "Red", type: ChannelType.TypeRed },
                                { label: "Green", type: ChannelType.TypeGreen },
                                { label: "Blue", type: ChannelType.TypeBlue },
                              ]
                            : matTpl === "rgbw"
                              ? [
                                  { label: "Red", type: ChannelType.TypeRed },
                                  { label: "Green", type: ChannelType.TypeGreen },
                                  { label: "Blue", type: ChannelType.TypeBlue },
                                  { label: "White", type: ChannelType.TypeWhite },
                                ]
                              : [
                                  { label: "Dimmer", type: ChannelType.TypeDimmer },
                                  { label: "Red", type: ChannelType.TypeRed },
                                  { label: "Green", type: ChannelType.TypeGreen },
                                  { label: "Blue", type: ChannelType.TypeBlue },
                                  { label: "White", type: ChannelType.TypeWhite },
                                ];
                        const existingMax = (activeMode.channels ?? []).reduce((mx, c) => Math.max(mx, c.cell ?? 0), 0);
                        const generated: Omit<Channel, "offset">[] = [];
                        if (matOrder === "perPixel") {
                          for (let p = 1; p <= count; p++) {
                            const cell = existingMax + p;
                            for (const t of tpl) {
                              generated.push({
                                name: `${t.label} ${cell}`,
                                type: t.type,
                                resolution: Resolution.Bit8,
                                default: 0,
                                highlight: 1,
                                cell,
                              });
                            }
                          }
                        } else {
                          for (const t of tpl) {
                            for (let p = 1; p <= count; p++) {
                              const cell = existingMax + p;
                              generated.push({
                                name: `${t.label} ${cell}`,
                                type: t.type,
                                resolution: Resolution.Bit8,
                                default: 0,
                                highlight: 1,
                                cell,
                              });
                            }
                          }
                        }
                        updateActiveMode((m) => ({
                          ...m,
                          matrix: { cols: matCols, rows: matRows },
                          channels: [...(m.channels ?? []), ...generated.map((c) => ({ ...c, offset: 0 }))],
                        }));
                        setMatrixOpen(false);
                      }}
                    >
                      <Plus /> {matCols * matRows} Pixel erzeugen
                    </Button>
                    <Button type="button" size="icon-sm" variant="ghost" className="ml-auto size-6" onClick={() => setMatrixOpen(false)}>
                      <X className="size-3" />
                    </Button>
                  </div>
                )}

                {/* Channel list */}
                <div className="min-h-0 flex-1 overflow-y-auto p-3">
                  {!activeMode || (activeMode.channels?.length ?? 0) === 0 ? (
                    <div className="rounded-md border border-dashed border-border p-8 text-center text-[12px] text-muted-foreground">
                      Noch keine Kanäle in diesem Modus. Nutze die Quick-Add-Buttons oben.
                    </div>
                  ) : (
                    <div className="flex flex-col gap-1.5">
                      {(activeMode.channels ?? []).map((ch, idx) => (
                        <ChannelRow
                          key={`${modeIdx}-${idx}`}
                          channel={ch}
                          index={idx}
                          total={activeMode.channels?.length ?? 0}
                          readOnly={isReadOnly}
                          expanded={Boolean(expandedCh[idx])}
                          onToggleExpand={() => setExpandedCh((p) => ({ ...p, [idx]: !p[idx] }))}
                          onChange={(next) =>
                            updateActiveMode((m) => ({
                              ...m,
                              channels: (m.channels ?? []).map((c, i) => (i === idx ? next : c)),
                            }))
                          }
                          onMove={(dir) => {
                            const target = idx + dir;
                            if (target < 0 || target >= (activeMode.channels?.length ?? 0)) return;
                            updateActiveMode((m) => {
                              const arr = [...(m.channels ?? [])];
                              const [item] = arr.splice(idx, 1);
                              arr.splice(target, 0, item);
                              return { ...m, channels: arr };
                            });
                            setExpandedCh((p) => ({ ...p, [idx]: p[target], [target]: p[idx] }));
                          }}
                          onDelete={() => {
                            updateActiveMode((m) => ({
                              ...m,
                              channels: (m.channels ?? []).filter((_, i) => i !== idx),
                            }));
                            setExpandedCh({});
                          }}
                        />
                      ))}
                    </div>
                  )}
                </div>

                {/* Footer */}
                <div className="flex shrink-0 items-center gap-2 border-t border-border bg-panel px-4 py-2.5">
                  {draft.id && (
                    <span className="font-mono text-[10px] text-muted-foreground">ID: {draft.id}</span>
                  )}
                  <div className="ml-auto flex items-center gap-2">
                    {!isReadOnly && (
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => setAiMapOpen(true)}
                        title="Kanäle & Stufen (Farbrad, Split, Rotation, Prisma, Shutter) mit KI verfeinern"
                      >
                        <Sparkles /> Mit KI mappen
                      </Button>
                    )}
                    {!isReadOnly && draft.id && (
                      <>
                        <Button size="sm" variant="outline" onClick={() => void handleDuplicate(draft.id)}>
                          <Copy /> Duplizieren
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          className="text-destructive hover:text-destructive"
                          onClick={() => void handleDelete()}
                        >
                          <Trash2 /> Löschen
                        </Button>
                      </>
                    )}
                    <Button size="sm" variant="ghost" onClick={() => confirmDiscard() && onOpenChange(false)}>
                      Schließen
                    </Button>
                    {!isReadOnly && (
                      <Button size="sm" disabled={saving || !draft.name.trim()} onClick={() => void handleSave()}>
                        <Check /> Speichern
                      </Button>
                    )}
                  </div>
                </div>
              </>
            )}
          </section>
        </div>
      </DialogContent>
      {draft && !isReadOnly && (
        <AIMapFixtureDialog
          open={aiMapOpen}
          onOpenChange={setAiMapOpen}
          fixture={draft}
          onMapped={(mapped, info) => {
            setDraft(structuredClone(mapped));
            setModeIdx(0);
            setExpandedCh({});
            setDirty(true);
            notify(`KI-Mapping fertig (${info.providerName} · ${info.model}) — bitte prüfen und speichern`, "success");
          }}
        />
      )}
    </Dialog>
  );
}

function AIMapFixtureDialog({
  open,
  onOpenChange,
  fixture,
  onMapped,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  fixture: FixtureDefinition;
  onMapped: (mapped: FixtureDefinition, info: { providerName: string; model: string }) => void;
}) {
  const [providers, setProviders] = React.useState<ProviderMeta[]>([]);
  const [settings, setSettings] = React.useState<AISettings | null>(null);
  const [providerId, setProviderId] = React.useState("gemini");
  const [model, setModel] = React.useState("");
  const [notes, setNotes] = React.useState("");
  const [hasRawOfl, setHasRawOfl] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!open) return;
    setError(null);
    void Promise.all([
      AIService.ListProviders(),
      AIService.GetSettings(),
      fixture.id ? AIService.HasRawOFL(fixture.id) : Promise.resolve(false),
    ])
      .then(([list, s, raw]) => {
        setProviders(list ?? []);
        setSettings(s);
        const active = s.activeProvider || "gemini";
        setProviderId(active);
        setModel(s.providers?.[active]?.model ?? list?.find((p) => p.id === active)?.defaultModel ?? "");
        setHasRawOfl(Boolean(raw));
      })
      .catch((err) => setError(errorMessage(err)));
  }, [open, fixture.id]);

  const activeMeta = providers.find((p) => p.id === providerId);
  const activeCfg = settings?.providers?.[providerId];
  const missingKey = Boolean(activeMeta?.needsApiKey && !activeCfg?.apiKey?.trim());

  const handleProviderChange = (id: string) => {
    setProviderId(id);
    const meta = providers.find((p) => p.id === id);
    setModel(settings?.providers?.[id]?.model ?? meta?.defaultModel ?? "");
    setError(null);
  };

  const handleRun = async () => {
    setBusy(true);
    setError(null);
    try {
      const normalized: FixtureDefinition = {
        ...fixture,
        modes: (fixture.modes ?? []).map(recomputeMode),
      };
      const res = await AIService.MapFixtureWithAI({
        providerId,
        model: model.trim(),
        fixture: normalized,
        notes: notes.trim(),
      });
      onMapped(res.fixture, { providerName: res.providerName, model: res.model });
      onOpenChange(false);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(next) => !busy && onOpenChange(next)}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-1.5">
            <Sparkles className="size-4 text-primary" /> Mit KI mappen / verfeinern
          </DialogTitle>
          <DialogDescription>
            Sendet das Fixture an das gewählte KI-Modell und ordnet Kanaltypen, Farbrad-Farben/Splits, Shutter,
            Rotationen und Prisma-Facetten unserem Format zu. Das Ergebnis wird als Entwurf geöffnet.
          </DialogDescription>
        </DialogHeader>

        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-2">
            {hasRawOfl ? (
              <Badge variant="success">OFL-Quelldatei wird automatisch mitgesendet</Badge>
            ) : (
              <Badge variant="outline">Aktuelle Fixture-Definition als Basis</Badge>
            )}
          </div>

          <div className="flex flex-col gap-1.5">
            <Label>Provider</Label>
            <Select value={providerId} disabled={busy} onValueChange={handleProviderChange}>
              <SelectTrigger className="h-8 text-[12px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {providers.map((p) => (
                  <SelectItem key={p.id} value={p.id}>
                    {p.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {missingKey && (
              <span className="text-[10.5px] text-warning">
                Hinweis: Für {activeMeta?.name} ist in den AI Settings noch kein API-Key gespeichert.
              </span>
            )}
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="ai-map-model">Modell</Label>
            <Input
              id="ai-map-model"
              value={model}
              disabled={busy}
              onChange={(e) => setModel(e.target.value)}
              placeholder={activeMeta?.defaultModel}
              className="h-8 font-mono text-[12px]"
            />
            {(activeMeta?.suggestedModels?.length ?? 0) > 0 && (
              <div className="flex flex-wrap gap-1">
                {activeMeta?.suggestedModels?.map((m) => (
                  <button
                    key={m}
                    type="button"
                    disabled={busy}
                    onClick={() => setModel(m)}
                    className={cn(
                      "cursor-pointer rounded-sm border px-1.5 py-0.5 font-mono text-[10px] transition-colors",
                      model === m
                        ? "border-primary bg-primary/15 text-primary"
                        : "border-border bg-background text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {m}
                  </button>
                ))}
              </div>
            )}
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="ai-map-notes">Zusatzhinweise / DMX-Tabelle aus Handbuch (optional)</Label>
            <textarea
              id="ai-map-notes"
              value={notes}
              disabled={busy}
              onChange={(e) => setNotes(e.target.value)}
              rows={3}
              placeholder="z.B. Kanal 7 ist ein 5-fach Linear-Prisma, Kanal 5 hat ab DMX 180 Rainbow-Scroll..."
              className="resize-none rounded-md border border-input bg-background p-2 text-[12px] outline-none focus-visible:border-ring"
            />
          </div>

          {error && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 p-2 text-[11px] whitespace-pre-wrap text-destructive">
              {error}
            </div>
          )}
        </div>

        <DialogFooter>
          <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => onOpenChange(false)}>
            Abbrechen
          </Button>
          <Button type="button" size="sm" disabled={busy || missingKey} onClick={() => void handleRun()}>
            {busy ? <Loader2 className="animate-spin" /> : <Sparkles />}
            {busy ? "KI mappt Fixture..." : "Mapping starten"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function QuickBtn({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="cursor-pointer rounded-sm border border-border bg-panel px-2 py-0.5 text-[10.5px] font-medium text-foreground transition-colors hover:border-primary/60 hover:bg-primary/10 hover:text-primary"
    >
      {label}
    </button>
  );
}

interface ChannelRowProps {
  channel: Channel;
  index: number;
  total: number;
  readOnly: boolean;
  expanded: boolean;
  onToggleExpand: () => void;
  onChange: (next: Channel) => void;
  onMove: (dir: -1 | 1) => void;
  onDelete: () => void;
}

function ChannelRow({
  channel,
  index,
  total,
  readOnly,
  expanded,
  onToggleExpand,
  onChange,
  onMove,
  onDelete,
}: ChannelRowProps) {
  const is16 = channel.resolution === Resolution.Bit16;
  const caps = channel.capabilities ?? [];
  const dmxLabel = is16
    ? `Ch ${channel.offset + 1}–${(channel.fineOffset ?? channel.offset + 1) + 1}`
    : `Ch ${channel.offset + 1}`;
  const isWheel = channel.type === ChannelType.TypeColorWheel;
  const isGobo = channel.type === ChannelType.TypeGobo;
  const isGoboRot = channel.type === ChannelType.TypeGoboRotation || channel.type === ChannelType.TypePrismRotation;
  const isPrism = channel.type === ChannelType.TypePrism;
  const isShutter = channel.type === ChannelType.TypeShutter || channel.type === ChannelType.TypeStrobe;
  const emphasizeCaps = isWheel || isGobo || isGoboRot || isPrism || isShutter || caps.length > 0;

  return (
    <div className="rounded-md border border-border bg-panel/50">
      <div className="flex flex-wrap items-center gap-1.5 p-1.5">
        <div className="flex items-center gap-0.5">
          {!readOnly && (
            <div className="flex flex-col">
              <button
                type="button"
                disabled={index === 0}
                onClick={() => onMove(-1)}
                className="cursor-pointer text-muted-foreground hover:text-foreground disabled:opacity-25"
                title="Nach oben"
              >
                <ArrowUp className="size-3" />
              </button>
              <button
                type="button"
                disabled={index === total - 1}
                onClick={() => onMove(1)}
                className="cursor-pointer text-muted-foreground hover:text-foreground disabled:opacity-25"
                title="Nach unten"
              >
                <ArrowDown className="size-3" />
              </button>
            </div>
          )}
          <span
            className="w-14 shrink-0 rounded-sm border border-border bg-background px-1.5 py-0.5 text-center font-mono text-[10px] font-bold"
            style={{ borderLeftWidth: 3, borderLeftColor: channelTypeColor(channel.type) }}
          >
            {dmxLabel}
          </span>
        </div>

        <Input
          value={channel.name}
          disabled={readOnly}
          onChange={(e) => onChange({ ...channel, name: e.target.value })}
          className="h-7 min-w-[120px] flex-1 text-[12px]"
          placeholder="Kanalname"
        />

        <Select
          value={channel.type}
          disabled={readOnly}
          onValueChange={(v) => onChange({ ...channel, type: v as ChannelType })}
        >
          <SelectTrigger className="h-7 w-36 text-[11px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {ALL_CHANNEL_TYPES.map((t) => (
              <SelectItem key={t} value={t}>
                {t}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <button
          type="button"
          disabled={readOnly}
          onClick={() =>
            onChange({
              ...channel,
              resolution: is16 ? Resolution.Bit8 : Resolution.Bit16,
            })
          }
          className={cn(
            "h-7 w-12 shrink-0 cursor-pointer rounded-sm border font-mono text-[10px] font-semibold transition-colors disabled:opacity-60",
            is16 ? "border-primary bg-primary/15 text-primary" : "border-border bg-background text-muted-foreground",
          )}
          title="8-Bit (1 DMX-Kanal) oder 16-Bit (2 DMX-Kanäle Coarse + Fine)"
        >
          {is16 ? "16-bit" : "8-bit"}
        </button>

        <label className="flex items-center gap-1 text-[10px] text-muted-foreground" title="Pixel-Zelle (0 = Master, 1..N = Pixel)">
          Cell
          <Input
            type="number"
            min={0}
            max={512}
            disabled={readOnly}
            value={channel.cell ?? 0}
            onChange={(e) => {
              const v = Math.max(0, Math.min(512, Number(e.target.value) || 0));
              onChange({ ...channel, cell: v || undefined });
            }}
            className="h-7 w-12 font-mono text-[11px]"
          />
        </label>

        <label className="flex items-center gap-1 text-[10px] text-muted-foreground" title="Default DMX (0–255)">
          Def
          <Input
            type="number"
            min={0}
            max={255}
            disabled={readOnly}
            value={Math.round((channel.default ?? 0) * 255)}
            onChange={(e) => {
              const v = Math.max(0, Math.min(255, Number(e.target.value) || 0));
              onChange({ ...channel, default: v / 255 });
            }}
            className="h-7 w-14 font-mono text-[11px]"
          />
        </label>

        <label className="flex items-center gap-1 text-[10px] text-muted-foreground" title="Highlight DMX (0–255)">
          HL
          <Input
            type="number"
            min={0}
            max={255}
            disabled={readOnly}
            value={Math.round((channel.highlight ?? 0) * 255)}
            onChange={(e) => {
              const v = Math.max(0, Math.min(255, Number(e.target.value) || 0));
              onChange({ ...channel, highlight: v / 255 });
            }}
            className="h-7 w-14 font-mono text-[11px]"
          />
        </label>

        <Button
          type="button"
          size="sm"
          variant={expanded ? "secondary" : "ghost"}
          className={cn("h-7 gap-1 px-2 text-[10.5px]", emphasizeCaps && "text-foreground")}
          onClick={onToggleExpand}
        >
          {expanded ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
          Stufen ({caps.length})
        </Button>

        {!readOnly && (
          <Button size="icon-sm" variant="ghost" title="Kanal entfernen" onClick={onDelete}>
            <Trash2 />
          </Button>
        )}
      </div>

      {expanded && (
        <CapabilitiesEditor
          channel={channel}
          readOnly={readOnly}
          onChange={(nextCaps) => onChange({ ...channel, capabilities: nextCaps })}
        />
      )}
    </div>
  );
}

function CapabilitiesEditor({
  channel,
  readOnly,
  onChange,
}: {
  channel: Channel;
  readOnly: boolean;
  onChange: (caps: Capability[]) => void;
}) {
  const caps = channel.capabilities ?? [];
  const isWheel = channel.type === ChannelType.TypeColorWheel;
  const isGobo = channel.type === ChannelType.TypeGobo;
  const isGoboRot = channel.type === ChannelType.TypeGoboRotation || channel.type === ChannelType.TypePrismRotation;
  const isPrism = channel.type === ChannelType.TypePrism;
  const isShutter = channel.type === ChannelType.TypeShutter || channel.type === ChannelType.TypeStrobe;
  const notify = useConsole((s) => s.notify);

  const addStep = () => {
    const prev = caps[caps.length - 1];
    const from = prev ? Math.min(255, prev.to + 1) : 0;
    const to = Math.min(255, from + 15);
    const next: Capability = {
      from,
      to,
      description: isGobo
        ? `Gobo ${caps.length + 1}`
        : isWheel
          ? `Color ${caps.length + 1}`
          : isGoboRot
            ? `Rotation ${caps.length + 1}`
            : isPrism
              ? `Prism ${caps.length + 1}`
              : `Step ${caps.length + 1}`,
      ...(isWheel ? { wheelMode: "solid", color: "#ffffff" } : {}),
      ...(isShutter ? { shutterKind: "open" } : {}),
      ...(isGoboRot ? { rotationMode: "cw" } : {}),
      ...(isPrism ? { prismKind: "circular", prismFacets: 3 } : {}),
    };
    onChange([...caps, next]);
  };

  const updateCap = (idx: number, patch: Partial<Capability>) => {
    onChange(caps.map((c, i) => (i === idx ? { ...c, ...patch } : c)));
  };

  const handleUploadImage = async (idx: number, file: File) => {
    try {
      const dataUri = await readGoboImageAsDataURI(file);
      updateCap(idx, { image: dataUri });
    } catch (err) {
      notify(errorMessage(err), "error");
    }
  };

  return (
    <div className="border-t border-border/70 bg-background/70 p-2.5">
      <div className="mb-2 flex items-center gap-2 text-[10.5px] text-muted-foreground">
        <span className="font-semibold uppercase tracking-wider">
          DMX-Stufen{" "}
          {isWheel
            ? "(Farbe / Split / Scroll)"
            : isGobo
              ? "(Gobos, Shake & Bild)"
              : isGoboRot
                ? "(Index / CW / CCW / Stop)"
                : isPrism
                  ? "(Prisma-Muster, Facetten oder Bild)"
                  : isShutter
                    ? "(Shutter / Strobe)"
                    : ""}
        </span>
        {!readOnly && (
          <div className="ml-auto flex items-center gap-1.5">
            {isWheel && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="h-6 px-2 text-[10px]"
                onClick={() => onChange(structuredClone(DEFAULT_COLOR_WHEEL_CAPS))}
              >
                <Sparkles /> Standard-Farbrad
              </Button>
            )}
            {isGoboRot && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="h-6 px-2 text-[10px]"
                onClick={() => onChange(structuredClone(DEFAULT_GOBO_ROT_CAPS))}
              >
                <Sparkles /> Standard-Rotation
              </Button>
            )}
            {isPrism && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="h-6 px-2 text-[10px]"
                onClick={() => onChange(structuredClone(DEFAULT_PRISM_CAPS))}
              >
                <Sparkles /> Standard-Prisma
              </Button>
            )}
            {isShutter && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="h-6 px-2 text-[10px]"
                onClick={() => onChange(structuredClone(DEFAULT_SHUTTER_CAPS))}
              >
                <Sparkles /> Standard-Shutter
              </Button>
            )}
            <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[10px]" onClick={addStep}>
              <Plus /> Stufe
            </Button>
          </div>
        )}
      </div>

      {caps.length === 0 ? (
        <div className="rounded-sm border border-dashed border-border/70 p-3 text-center text-[11px] text-muted-foreground">
          Keine Stufen definiert.
        </div>
      ) : (
        <div className="flex flex-col gap-1.5">
          {caps.map((cap, idx) => {
            const wheelMode = cap.wheelMode || (cap.color2 ? "split" : cap.color ? "solid" : "solid");
            const prismKind = cap.prismKind || "none";
            return (
              <div
                key={idx}
                className="flex flex-wrap items-center gap-1.5 rounded-sm border border-border/60 bg-panel/40 p-1.5"
              >
                <div className="flex items-center gap-1">
                  <Input
                    type="number"
                    min={0}
                    max={255}
                    disabled={readOnly}
                    value={cap.from}
                    onChange={(e) =>
                      updateCap(idx, { from: Math.max(0, Math.min(255, Number(e.target.value) || 0)) })
                    }
                    className="h-6 w-14 font-mono text-[11px]"
                    title="DMX Von (0–255)"
                  />
                  <span className="text-[10px] text-muted-foreground">–</span>
                  <Input
                    type="number"
                    min={0}
                    max={255}
                    disabled={readOnly}
                    value={cap.to}
                    onChange={(e) => updateCap(idx, { to: Math.max(0, Math.min(255, Number(e.target.value) || 0)) })}
                    className="h-6 w-14 font-mono text-[11px]"
                    title="DMX Bis (0–255)"
                  />
                </div>

                <Input
                  value={cap.description}
                  disabled={readOnly}
                  onChange={(e) => updateCap(idx, { description: e.target.value })}
                  placeholder="Bezeichnung"
                  className="h-6 min-w-[130px] flex-1 text-[11.5px]"
                />

                {isWheel && (
                  <div className="flex items-center gap-1.5">
                    <ColorWheelSwatch cap={{ ...cap, wheelMode }} size={18} />
                    <Select
                      value={wheelMode}
                      disabled={readOnly}
                      onValueChange={(v) => {
                        if (v === "solid") {
                          updateCap(idx, { wheelMode: v, color: cap.color || "#ffffff", color2: "" });
                        } else if (v === "split") {
                          updateCap(idx, {
                            wheelMode: v,
                            color: cap.color || "#ff2020",
                            color2: cap.color2 || "#2060ff",
                          });
                        } else {
                          updateCap(idx, { wheelMode: v, color: "", color2: "" });
                        }
                      }}
                    >
                      <SelectTrigger className="h-6 w-28 text-[10.5px]">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="solid">Farbe</SelectItem>
                        <SelectItem value="split">Split (2 Farben)</SelectItem>
                        <SelectItem value="scroll_cw">Scroll CW</SelectItem>
                        <SelectItem value="scroll_ccw">Scroll CCW</SelectItem>
                      </SelectContent>
                    </Select>

                    {(wheelMode === "solid" || wheelMode === "split") && (
                      <input
                        type="color"
                        disabled={readOnly}
                        value={cap.color || "#ffffff"}
                        onChange={(e) => updateCap(idx, { color: e.target.value })}
                        className="h-6 w-7 cursor-pointer rounded-sm border border-border bg-transparent disabled:cursor-default"
                        title="Farbe 1 (#rrggbb)"
                      />
                    )}
                    {wheelMode === "split" && (
                      <input
                        type="color"
                        disabled={readOnly}
                        value={cap.color2 || "#2060ff"}
                        onChange={(e) => updateCap(idx, { color2: e.target.value })}
                        className="h-6 w-7 cursor-pointer rounded-sm border border-border bg-transparent disabled:cursor-default"
                        title="Farbe 2 (#rrggbb)"
                      />
                    )}
                  </div>
                )}

                {isGobo && (
                  <div className="flex items-center gap-1.5">
                    <Select
                      value={cap.rotationMode || "stop"}
                      disabled={readOnly}
                      onValueChange={(v) => updateCap(idx, { rotationMode: v === "stop" ? "" : v })}
                    >
                      <SelectTrigger className="h-6 w-24 text-[10.5px]">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="stop">Statisch</SelectItem>
                        <SelectItem value="shake">Shake</SelectItem>
                        <SelectItem value="cw">Scroll CW</SelectItem>
                        <SelectItem value="ccw">Scroll CCW</SelectItem>
                      </SelectContent>
                    </Select>
                    <div className="flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-sm border border-border bg-black">
                      {cap.image ? (
                        <img src={cap.image} alt={cap.description} className="size-full object-contain" />
                      ) : (
                        <span className="text-[8px] text-muted-foreground">—</span>
                      )}
                    </div>
                    {!readOnly && (
                      <>
                        <label className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-sm border border-border bg-background px-2 text-[10px] text-foreground hover:border-primary/60">
                          <ImagePlus className="size-3" />
                          Bild
                          <input
                            type="file"
                            accept="image/png,image/jpeg,image/svg+xml,image/webp"
                            className="hidden"
                            onChange={(e) => {
                              const f = e.target.files?.[0];
                              if (f) void handleUploadImage(idx, f);
                              e.target.value = "";
                            }}
                          />
                        </label>
                        {cap.image && (
                          <button
                            type="button"
                            onClick={() => updateCap(idx, { image: "" })}
                            className="cursor-pointer text-muted-foreground hover:text-foreground"
                            title="Gobo-Bild entfernen"
                          >
                            <X className="size-3" />
                          </button>
                        )}
                      </>
                    )}
                  </div>
                )}

                {isGoboRot && (
                  <Select
                    value={cap.rotationMode || "stop"}
                    disabled={readOnly}
                    onValueChange={(v) => updateCap(idx, { rotationMode: v })}
                  >
                    <SelectTrigger className="h-6 w-32 text-[10.5px]">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="stop">Stop</SelectItem>
                      <SelectItem value="index">Index (Winkel)</SelectItem>
                      <SelectItem value="cw">Rotation CW</SelectItem>
                      <SelectItem value="ccw">Rotation CCW</SelectItem>
                    </SelectContent>
                  </Select>
                )}

                {isPrism && (
                  <div className="flex items-center gap-1.5">
                    <PrismIcon cap={cap} size={24} />
                    <Select
                      value={prismKind}
                      disabled={readOnly}
                      onValueChange={(v) =>
                        updateCap(idx, {
                          prismKind: v,
                          prismFacets: v === "none" ? 0 : cap.prismFacets || (v === "linear" ? 5 : v === "random" ? 8 : 3),
                        })
                      }
                    >
                      <SelectTrigger className="h-6 w-28 text-[10.5px]">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="none">Kein Prisma</SelectItem>
                        <SelectItem value="circular">Kreis (Radial)</SelectItem>
                        <SelectItem value="linear">Linie</SelectItem>
                        <SelectItem value="random">Scatter (Random)</SelectItem>
                      </SelectContent>
                    </Select>
                    {prismKind !== "none" && (
                      <label className="flex items-center gap-1 text-[10px] text-muted-foreground" title="Anzahl Spots/Facetten">
                        Spots
                        <Input
                          type="number"
                          min={2}
                          max={32}
                          disabled={readOnly}
                          value={cap.prismFacets || 3}
                          onChange={(e) =>
                            updateCap(idx, { prismFacets: Math.max(2, Math.min(32, Number(e.target.value) || 3)) })
                          }
                          className="h-6 w-12 font-mono text-[11px]"
                        />
                      </label>
                    )}
                    {!readOnly && (
                      <>
                        <label
                          className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-sm border border-border bg-background px-1.5 text-[10px] text-foreground hover:border-primary/60"
                          title="Optional eigenes Prisma-Muster als Bild laden"
                        >
                          <ImagePlus className="size-3" />
                          Bild
                          <input
                            type="file"
                            accept="image/png,image/jpeg,image/svg+xml,image/webp"
                            className="hidden"
                            onChange={(e) => {
                              const f = e.target.files?.[0];
                              if (f) void handleUploadImage(idx, f);
                              e.target.value = "";
                            }}
                          />
                        </label>
                        {cap.image && (
                          <button
                            type="button"
                            onClick={() => updateCap(idx, { image: "" })}
                            className="cursor-pointer text-muted-foreground hover:text-foreground"
                            title="Bild entfernen"
                          >
                            <X className="size-3" />
                          </button>
                        )}
                      </>
                    )}
                  </div>
                )}

                {isShutter && (
                  <Select
                    value={cap.shutterKind || "open"}
                    disabled={readOnly}
                    onValueChange={(v) => updateCap(idx, { shutterKind: v })}
                  >
                    <SelectTrigger className="h-6 w-24 text-[10.5px]">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="open">Open</SelectItem>
                      <SelectItem value="closed">Closed</SelectItem>
                      <SelectItem value="strobe">Strobe</SelectItem>
                    </SelectContent>
                  </Select>
                )}

                {!readOnly && (
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    className="size-6"
                    title="Stufe entfernen"
                    onClick={() => onChange(caps.filter((_, i) => i !== idx))}
                  >
                    <Trash2 className="size-3" />
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
