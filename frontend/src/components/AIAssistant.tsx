import * as React from "react";
import { Events } from "@wailsio/runtime";
import {
  AudioLines,
  Braces,
  Check,
  Copy,
  FileAudio,
  FileJson,
  FolderOpen,
  Loader2,
  Music,
  Play,
  RefreshCw,
  Send,
  Settings2,
  Sparkles,
  Undo2,
  Upload,
  X,
} from "lucide-react";
import { AISettingsDialog } from "@/components/AISettingsDialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  AIService,
  AiProgress,
  type AIProgress,
  type AIResult,
  type AISettings,
  type PromptResponse,
  type ProviderMeta,
  type SongShowResponse,
} from "@/lib/api";
import { cn, errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";
import { useTimeline } from "@/store/timeline";

const QUICK_PROMPTS = [
  "Warmes Lounge-Licht",
  "Techno Drop Rot/Weiß",
  "Alle Spots auf DJ-Booth",
  "Langsame blaue Welle",
  "Blackout Fade",
];

interface ChatItem {
  id: number;
  prompt: string;
  ok: boolean;
  response?: PromptResponse;
  error?: string;
}

interface SelectedAudio {
  name: string;
  filePath?: string;
  audioBase64?: string;
  sizeBytes?: number;
}

export function AIAssistant({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [settingsOpen, setSettingsOpen] = React.useState(false);
  const [settings, setSettings] = React.useState<AISettings | null>(null);
  const [providers, setProviders] = React.useState<ProviderMeta[]>([]);
  const [canUndo, setCanUndo] = React.useState(false);

  const refreshMeta = React.useCallback(() => {
    void Promise.all([AIService.GetSettings(), AIService.ListProviders(), AIService.CanUndo()])
      .then(([s, list, undo]) => {
        setSettings(s);
        setProviders(list ?? []);
        setCanUndo(Boolean(undo));
      })
      .catch(() => {});
  }, []);

  React.useEffect(() => {
    if (open) {
      refreshMeta();
    }
  }, [open, refreshMeta]);

  const activeId = settings?.activeProvider ?? "gemini";
  const activeMeta = providers.find((p) => p.id === activeId);
  const activeCfg = settings?.providers?.[activeId];
  const needsKeyWarning = Boolean(activeMeta?.needsApiKey && !activeCfg?.apiKey?.trim());

  const handleUndo = async () => {
    try {
      await AIService.UndoLastAIAction();
      setCanUndo(await AIService.CanUndo());
      await useTimeline.getState().refresh();
      useConsole.getState().notify("Letzte KI-Aktion rückgängig gemacht", "info");
    } catch (err) {
      useConsole.getState().notify(errorMessage(err), "error");
    }
  };

  return (
    <>
      <div
        className={cn(
          "fixed top-11 right-0 bottom-6 z-50 flex w-[460px] flex-col border-l border-border bg-panel shadow-2xl transition-transform duration-200",
          open ? "translate-x-0" : "pointer-events-none translate-x-full",
        )}
        aria-hidden={!open}
      >
        <div className="flex h-10 shrink-0 items-center gap-2 border-b border-border px-3">
          <Sparkles className="size-4 text-primary" />
          <span className="text-[11px] font-bold uppercase tracking-widest">AI Co-Pilot</span>
          {activeMeta && (
            <Badge variant="outline" className="text-[9px]">
              {activeMeta.name}
            </Badge>
          )}
          {activeMeta?.supportsNativeAudio && (
            <Badge variant="info" className="text-[9px]" title="Unterstützt nativen Audio-Upload">
              <AudioLines /> Native Audio
            </Badge>
          )}
          <Button
            size="icon-sm"
            variant="ghost"
            className="ml-auto"
            title="AI Provider Settings"
            onClick={() => setSettingsOpen(true)}
          >
            <Settings2 />
          </Button>
          <Button size="icon-sm" variant="ghost" title="Close" onClick={onClose}>
            <X />
          </Button>
        </div>

        {open && (
          <AIBody
            activeMeta={activeMeta}
            needsKeyWarning={needsKeyWarning}
            canUndo={canUndo}
            onUndo={() => void handleUndo()}
            onOpenSettings={() => setSettingsOpen(true)}
            onActionApplied={(nextUndo) => setCanUndo(nextUndo)}
          />
        )}
      </div>

      <AISettingsDialog
        open={settingsOpen}
        onOpenChange={setSettingsOpen}
        onSaved={(next, list) => {
          setSettings(next);
          setProviders(list);
        }}
      />
    </>
  );
}

interface AIBodyProps {
  activeMeta?: ProviderMeta;
  needsKeyWarning: boolean;
  canUndo: boolean;
  onUndo: () => void;
  onOpenSettings: () => void;
  onActionApplied: (canUndo: boolean) => void;
}

function AIBody({ activeMeta, needsKeyWarning, canUndo, onUndo, onOpenSettings, onActionApplied }: AIBodyProps) {
  return (
    <Tabs defaultValue="prompt" className="flex min-h-0 flex-1 flex-col p-3">
      <TabsList className="grid w-full grid-cols-4">
        <TabsTrigger value="prompt" className="text-[11px]">
          <Send /> Live
        </TabsTrigger>
        <TabsTrigger value="song" className="text-[11px]">
          <Music /> Song-to-Show
        </TabsTrigger>
        <TabsTrigger value="context" className="text-[11px]">
          <Braces /> Context
        </TabsTrigger>
        <TabsTrigger value="plan" className="text-[11px]">
          <FileJson /> Plan
        </TabsTrigger>
      </TabsList>

      {needsKeyWarning && (
        <button
          type="button"
          onClick={onOpenSettings}
          className="mt-2 flex cursor-pointer items-center justify-between rounded-md border border-warning/40 bg-warning/10 px-2.5 py-1.5 text-left text-[11px] text-warning hover:bg-warning/15"
        >
          <span>Kein API-Key für {activeMeta?.name ?? "den Provider"} hinterlegt.</span>
          <span className="font-semibold underline">Settings öffnen</span>
        </button>
      )}

      <TabsContent value="prompt" className="mt-2 flex min-h-0 flex-1 flex-col gap-2">
        <PromptTab
          activeMeta={activeMeta}
          canUndo={canUndo}
          onUndo={onUndo}
          onActionApplied={onActionApplied}
        />
      </TabsContent>
      <TabsContent value="song" className="mt-2 flex min-h-0 flex-1 flex-col gap-2.5">
        <SongToShowTab
          activeMeta={activeMeta}
          canUndo={canUndo}
          onUndo={onUndo}
          onActionApplied={onActionApplied}
        />
      </TabsContent>
      <TabsContent value="context" className="mt-2 flex min-h-0 flex-1 flex-col gap-2">
        <ContextTab />
      </TabsContent>
      <TabsContent value="plan" className="mt-2 flex min-h-0 flex-1 flex-col gap-2">
        <PlanTab onActionApplied={onActionApplied} />
      </TabsContent>
    </Tabs>
  );
}

let chatSeq = 1;

function PromptTab({
  activeMeta,
  canUndo,
  onUndo,
  onActionApplied,
}: {
  activeMeta?: ProviderMeta;
  canUndo: boolean;
  onUndo: () => void;
  onActionApplied: (canUndo: boolean) => void;
}) {
  const [text, setText] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [history, setHistory] = React.useState<ChatItem[]>([]);
  const endRef = React.useRef<HTMLDivElement>(null);

  React.useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [history.length, busy]);

  const sendPrompt = async (promptText?: string) => {
    const q = (promptText ?? text).trim();
    if (!q || busy) return;
    if (!promptText) setText("");
    setBusy(true);
    try {
      const res = await AIService.RunPrompt(q);
      setHistory((prev) => [...prev, { id: chatSeq++, prompt: q, ok: true, response: res }]);
      onActionApplied(res.canUndo);
      await useTimeline.getState().refresh();
      useConsole.getState().notify(res.result.summary || "AI action applied", "success");
    } catch (err) {
      const msg = errorMessage(err);
      setHistory((prev) => [...prev, { id: chatSeq++, prompt: q, ok: false, error: msg }]);
      useConsole.getState().notify(msg, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="flex flex-wrap gap-1.5">
        {QUICK_PROMPTS.map((chip) => (
          <button
            key={chip}
            type="button"
            disabled={busy}
            onClick={() => void sendPrompt(chip)}
            className="cursor-pointer rounded-full border border-border bg-background px-2.5 py-1 text-[10.5px] text-muted-foreground transition-colors hover:border-primary/60 hover:text-foreground disabled:opacity-50"
          >
            {chip}
          </button>
        ))}
      </div>

      <div className="min-h-0 flex-1 space-y-2 overflow-auto rounded-md border border-border bg-background p-2">
        {history.length === 0 && !busy && (
          <div className="flex h-full flex-col items-center justify-center gap-1.5 px-4 text-center text-[11px] text-muted-foreground">
            <Sparkles className="size-5 opacity-50" />
            <p>Beschreibe einen Look, eine Bewegung oder klicke auf einen Quick-Prompt.</p>
            <p className="text-[10px] opacity-75">
              Aktiver Provider: <span className="font-semibold text-foreground">{activeMeta?.name ?? "—"}</span>
            </p>
          </div>
        )}

        {history.map((item) => (
          <div key={item.id} className="space-y-1.5 rounded-md border border-border/70 bg-panel/60 p-2 text-[11px]">
            <div className="font-medium text-foreground">“{item.prompt}”</div>
            {item.ok && item.response ? (
              <div className="space-y-1 text-success">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold">{item.response.result.summary || "Applied"}</span>
                  <span className="font-mono text-[9px] text-muted-foreground">{item.response.providerName}</span>
                </div>
                {(item.response.result.changes?.length ?? 0) > 0 && (
                  <ul className="space-y-0.5 text-[10.5px] text-muted-foreground">
                    {item.response.result.changes?.map((c, idx) => (
                      <li key={idx}>• {c}</li>
                    ))}
                  </ul>
                )}
              </div>
            ) : (
              <div className="text-[10.5px] whitespace-pre-wrap text-destructive">{item.error}</div>
            )}
          </div>
        ))}

        {busy && (
          <div className="flex items-center gap-2 rounded-md border border-border/60 bg-panel/40 p-2 text-[11px] text-muted-foreground">
            <Loader2 className="size-3.5 animate-spin text-primary" />
            <span>{activeMeta?.name ?? "AI"} generiert Action-Plan...</span>
          </div>
        )}
        <div ref={endRef} />
      </div>

      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
            e.preventDefault();
            void sendPrompt();
          }
        }}
        placeholder="Was sollen die Scheinwerfer machen? (Ctrl/Cmd + Enter)"
        rows={3}
        className="resize-none rounded-md border border-input bg-background p-2 text-[12.5px] outline-none focus-visible:border-ring"
      />

      <div className="flex items-center gap-2">
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={!canUndo || busy}
          onClick={onUndo}
          title="Snapshot vor der letzten KI-Änderung wiederherstellen"
        >
          <Undo2 /> Undo last AI Action
        </Button>
        <Button
          type="button"
          size="sm"
          className="ml-auto shrink-0"
          disabled={busy || text.trim() === ""}
          onClick={() => void sendPrompt()}
        >
          {busy ? <Loader2 className="animate-spin" /> : <Send />} Send
        </Button>
      </div>
    </>
  );
}

function SongToShowTab({
  activeMeta,
  canUndo,
  onUndo,
  onActionApplied,
}: {
  activeMeta?: ProviderMeta;
  canUndo: boolean;
  onUndo: () => void;
  onActionApplied: (canUndo: boolean) => void;
}) {
  const [audioFile, setAudioFile] = React.useState<SelectedAudio | null>(null);
  const [vibe, setVibe] = React.useState("");
  const [dragActive, setDragActive] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [progress, setProgress] = React.useState<AIProgress | null>(null);
  const [result, setResult] = React.useState<SongShowResponse | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    const off = Events.On(AiProgress, (ev) => {
      setProgress(ev.data);
    });
    return () => off();
  }, []);

  const readDroppedFile = (file: File) => {
    const reader = new FileReader();
    reader.onload = () => {
      const dataUrl = typeof reader.result === "string" ? reader.result : "";
      const base64 = dataUrl.includes(",") ? dataUrl.split(",")[1] : dataUrl;
      setAudioFile({ name: file.name, audioBase64: base64, sizeBytes: file.size });
      setError(null);
      setResult(null);
    };
    reader.onerror = () => {
      setError(`Datei ${file.name} konnte nicht gelesen werden.`);
    };
    reader.readAsDataURL(file);
  };

  const handleBrowse = async () => {
    try {
      const picked = await AIService.PickAudioFile();
      if (!picked) return;
      const parts = picked.split(/[\\/]/);
      setAudioFile({ name: parts[parts.length - 1] || picked, filePath: picked });
      setError(null);
      setResult(null);
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  const handleGenerate = async () => {
    if (!audioFile || busy) return;
    setBusy(true);
    setError(null);
    setResult(null);
    setProgress({ stage: "analyzing", message: "Analysiere Beats & Energie...", percent: 15 });

    try {
      const res = await AIService.GenerateSongShow({
        filePath: audioFile.filePath ?? "",
        fileName: audioFile.name,
        audioBase64: audioFile.audioBase64 ?? "",
        vibePrompt: vibe,
      });
      setResult(res);
      onActionApplied(res.canUndo);

      await useTimeline.getState().refresh();
      if (res.timelineId) {
        await useTimeline.getState().select(res.timelineId);
      }
      useConsole.getState().setView("timeline");
      useConsole.getState().notify(`Timeline "${res.timelineName}" generiert (${res.analysis.bpm} BPM)`, "success");
    } catch (err) {
      const msg = errorMessage(err);
      setError(msg);
      useConsole.getState().notify(msg, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-auto">
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDragActive(true);
        }}
        onDragLeave={() => setDragActive(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragActive(false);
          const f = e.dataTransfer.files?.[0];
          if (f) readDroppedFile(f);
        }}
        className={cn(
          "flex flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed p-5 text-center transition-colors",
          dragActive
            ? "border-primary bg-primary/10"
            : "border-border bg-background hover:border-muted-foreground/50",
        )}
      >
        {audioFile ? (
          <div className="flex w-full items-center gap-2 rounded-md border border-border bg-panel px-2.5 py-2 text-left">
            <FileAudio className="size-4 shrink-0 text-primary" />
            <div className="min-w-0 flex-1">
              <div className="truncate text-[12px] font-semibold text-foreground">{audioFile.name}</div>
              <div className="text-[10px] text-muted-foreground">
                {audioFile.filePath
                  ? "Lokaler Pfad"
                  : audioFile.sizeBytes
                    ? `${(audioFile.sizeBytes / (1024 * 1024)).toFixed(2)} MB`
                    : "Geladen"}
              </div>
            </div>
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              disabled={busy}
              onClick={() => setAudioFile(null)}
              title="Entfernen"
            >
              <X />
            </Button>
          </div>
        ) : (
          <>
            <Upload className="size-6 text-muted-foreground" />
            <div className="text-[11.5px] font-medium text-foreground">Audio-Datei hierher ziehen</div>
            <div className="text-[10px] text-muted-foreground">MP3, WAV, FLAC, OGG, M4A, AAC</div>
            <Button type="button" size="sm" variant="outline" onClick={() => void handleBrowse()}>
              <FolderOpen /> Datei wählen
            </Button>
          </>
        )}
      </div>

      <div className="flex flex-col gap-1">
        <span className="text-[10.5px] font-medium text-muted-foreground">Stil / Vibe (optional)</span>
        <textarea
          value={vibe}
          onChange={(e) => setVibe(e.target.value)}
          rows={2}
          disabled={busy}
          placeholder="z.B. Energetischer Club-Techno, harte Drops in Rot/Weiß, ruhige blaue Breakdowns..."
          className="resize-none rounded-md border border-input bg-background p-2 text-[12px] outline-none focus-visible:border-ring"
        />
      </div>

      <div className="flex items-center gap-2 rounded-md border border-border bg-background px-2.5 py-1.5 text-[10.5px] text-muted-foreground">
        <AudioLines className="size-3.5 shrink-0 text-primary" />
        <span>
          {activeMeta?.supportsNativeAudio ? (
            <>
              <strong className="text-foreground">{activeMeta.name}</strong> erhält das{" "}
              <strong className="text-foreground">Audio direkt</strong> + lokale Beat-/Energie-Analyse.
            </>
          ) : (
            <>
              <strong className="text-foreground">{activeMeta?.name ?? "Provider"}</strong> erhält die{" "}
              <strong className="text-foreground">lokale Beat- & 500ms-Energie-Analyse</strong> für taktsynchrone Cues.
            </>
          )}
        </span>
      </div>

      {busy && progress && (
        <div className="space-y-1.5 rounded-md border border-primary/30 bg-primary/5 p-2.5">
          <div className="flex items-center justify-between text-[11px]">
            <span className="flex items-center gap-1.5 font-medium text-foreground">
              <Loader2 className="size-3.5 animate-spin text-primary" />
              {progress.message}
            </span>
            <span className="font-mono text-[10px] text-muted-foreground">{progress.percent}%</span>
          </div>
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-secondary">
            <div
              className="h-full bg-primary transition-all duration-300"
              style={{ width: `${Math.max(5, Math.min(100, progress.percent))}%` }}
            />
          </div>
        </div>
      )}

      {error && (
        <div className="rounded-md border border-destructive/40 bg-destructive/10 p-2 text-[11px] whitespace-pre-wrap text-destructive">
          {error}
        </div>
      )}

      {result && (
        <div className="space-y-1.5 rounded-md border border-success/40 bg-success/10 p-2.5 text-[11px]">
          <div className="flex items-center justify-between font-semibold text-success">
            <span>{result.timelineName}</span>
            <span className="font-mono text-[10px]">
              {result.analysis.bpm} BPM · {result.analysis.beatTimestampsMs?.length ?? 0} Beats
            </span>
          </div>
          <p className="text-foreground">{result.result.summary}</p>
          {(result.result.changes?.length ?? 0) > 0 && (
            <ul className="space-y-0.5 text-[10px] text-muted-foreground">
              {result.result.changes?.map((c, idx) => (
                <li key={idx}>• {c}</li>
              ))}
            </ul>
          )}
        </div>
      )}

      <div className="mt-auto flex items-center gap-2 pt-1">
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={!canUndo || busy}
          onClick={onUndo}
          title="Letzte KI-Show rückgängig machen"
        >
          <Undo2 /> Undo
        </Button>
        <Button
          type="button"
          size="sm"
          className="ml-auto"
          disabled={!audioFile || busy}
          onClick={() => void handleGenerate()}
        >
          {busy ? <Loader2 className="animate-spin" /> : <Sparkles />} Generate 3D Show
        </Button>
      </div>
    </div>
  );
}

function ContextTab() {
  const show = useConsole((s) => s.show);
  const patchLen = useConsole((s) => s.patch.length);
  const [json, setJson] = React.useState("");
  const [copied, setCopied] = React.useState(false);

  const load = React.useCallback(async () => {
    try {
      setJson(await AIService.StageContextText());
    } catch (err) {
      setJson(`// ${errorMessage(err)}`);
    }
  }, []);
  React.useEffect(() => {
    void load();
  }, [load, show, patchLen]);

  const pretty = React.useMemo(() => {
    try {
      return JSON.stringify(JSON.parse(json), null, 1).replace(/\[\s*([-\d.,\s]+?)\s*\]/g, (_, inner: string) =>
        `[${inner.split(",").map((x) => x.trim()).join(", ")}]`,
      );
    } catch {
      return json;
    }
  }, [json]);

  return (
    <>
      <div className="flex items-center gap-2 text-[10px] text-muted-foreground">
        <span className="font-mono">
          {json.length.toLocaleString()} bytes · ≈ {Math.ceil(json.length / 4).toLocaleString()} tokens
        </span>
        <Button size="sm" variant="ghost" className="ml-auto" onClick={() => void load()}>
          <RefreshCw /> Refresh
        </Button>
        <Button
          size="sm"
          variant="secondary"
          onClick={() => {
            void navigator.clipboard?.writeText(json).then(() => {
              setCopied(true);
              setTimeout(() => setCopied(false), 1200);
            });
          }}
        >
          {copied ? <Check /> : <Copy />} Copy
        </Button>
      </div>
      <pre className="min-h-0 flex-1 overflow-auto rounded-md border border-border bg-background p-2 font-mono text-[10.5px] leading-[1.45] text-muted-foreground select-text">
        {pretty}
      </pre>
    </>
  );
}

function PlanTab({ onActionApplied }: { onActionApplied: (canUndo: boolean) => void }) {
  const [plan, setPlan] = React.useState("");
  const [result, setResult] = React.useState<{ ok: true; res: AIResult } | { ok: false; error: string } | null>(null);
  const [busy, setBusy] = React.useState(false);

  const apply = async () => {
    setBusy(true);
    try {
      const res = await AIService.ApplyActionPlan(plan);
      setResult({ ok: true, res });
      onActionApplied(await AIService.CanUndo());
      await useTimeline.getState().refresh();
      useConsole.getState().notify("Action plan applied", "success");
    } catch (err) {
      setResult({ ok: false, error: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="flex items-center gap-2 text-[10px] text-muted-foreground">
        <span>Paste a raw JSON plan. It is validated and applied atomically.</span>
        <Button
          size="sm"
          variant="ghost"
          className="ml-auto shrink-0"
          onClick={() => void AIService.ExamplePlan().then(setPlan)}
        >
          Example
        </Button>
      </div>
      <textarea
        value={plan}
        onChange={(e) => setPlan(e.target.value)}
        spellCheck={false}
        placeholder='{ "presets": [...], "programmer": {...}, "timeline": {...} }'
        className="min-h-0 flex-1 resize-none rounded-md border border-input bg-background p-2 font-mono text-[11px] outline-none focus-visible:border-ring"
      />
      {result && (
        <div
          className={cn(
            "max-h-40 overflow-auto rounded-md border p-2 text-[11px] whitespace-pre-wrap select-text",
            result.ok ? "border-success/40 text-success" : "border-destructive/50 text-destructive",
          )}
        >
          {result.ok
            ? [result.res.summary, ...(result.res.changes ?? []).map((c) => `• ${c}`)].filter(Boolean).join("\n")
            : result.error}
        </div>
      )}
      <Button size="sm" disabled={busy || plan.trim() === ""} onClick={() => void apply()}>
        <Play /> Apply plan
      </Button>
    </>
  );
}
