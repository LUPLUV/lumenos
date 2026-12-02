import * as React from "react";
import { AudioLines, CheckCircle2, Eye, EyeOff, Loader2, PlugZap, ShieldCheck, XCircle } from "lucide-react";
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
import { AIService, type AISettings, type ProviderConfig, type ProviderMeta } from "@/lib/api";
import { cn, errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";

interface AISettingsDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved?: (settings: AISettings, providers: ProviderMeta[]) => void;
}

const CUSTOM_URL_PRESETS = [
  { label: "Ollama Local", baseUrl: "http://localhost:11434/v1", model: "llama3.1" },
  { label: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", model: "openai/gpt-6.2-astra" },
  { label: "LM Studio", baseUrl: "http://localhost:1234/v1", model: "local-model" },
];

export function AISettingsDialog({ open, onOpenChange, onSaved }: AISettingsDialogProps) {
  const [providers, setProviders] = React.useState<ProviderMeta[]>([]);
  const [draft, setDraft] = React.useState<AISettings | null>(null);
  const [showKey, setShowKey] = React.useState(false);
  const [testing, setTesting] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [testResult, setTestResult] = React.useState<{ ok: boolean; msg: string } | null>(null);

  React.useEffect(() => {
    if (!open) return;
    setTestResult(null);
    setShowKey(false);
    void Promise.all([AIService.ListProviders(), AIService.GetSettings()])
      .then(([list, settings]) => {
        setProviders(list ?? []);
        setDraft(settings);
      })
      .catch((err) => useConsole.getState().notify(errorMessage(err), "error"));
  }, [open]);

  const activeId = draft?.activeProvider ?? "gemini";
  const activeMeta = providers.find((p) => p.id === activeId);
  const activeCfg: ProviderConfig = draft?.providers?.[activeId] ?? {
    apiKey: "",
    model: activeMeta?.defaultModel ?? "",
    audioModel: activeMeta?.defaultAudioModel ?? "",
    baseUrl: "",
  };

  const updateCfg = (patch: Partial<ProviderConfig>) => {
    setTestResult(null);
    setDraft((prev) => {
      if (!prev) return prev;
      return {
        ...prev,
        providers: {
          ...(prev.providers ?? {}),
          [activeId]: {
            ...activeCfg,
            ...patch,
          },
        },
      };
    });
  };

  const handleTest = async () => {
    setTesting(true);
    setTestResult(null);
    try {
      await AIService.TestConnection(activeId, activeCfg);
      setTestResult({ ok: true, msg: `Verbunden mit ${activeMeta?.name ?? activeId} (${activeCfg.model})` });
    } catch (err) {
      setTestResult({ ok: false, msg: errorMessage(err) });
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    if (!draft) return;
    setSaving(true);
    try {
      await AIService.SaveSettings(draft);
      const fresh = await AIService.GetSettings();
      onSaved?.(fresh, providers);
      useConsole.getState().notify("AI settings saved", "success");
      onOpenChange(false);
    } catch (err) {
      useConsole.getState().notify(errorMessage(err), "error");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader>
          <DialogTitle>AI Engine Settings</DialogTitle>
          <DialogDescription>
            Configure the active LLM provider, API key, and models. Stored locally in your LumenOS data folder, never in
            showfiles.
          </DialogDescription>
        </DialogHeader>

        {draft && (
          <div className="flex flex-col gap-4">
            <div className="flex flex-col gap-1.5">
              <Label>Provider</Label>
              <div className="grid grid-cols-2 gap-2">
                {providers.map((p) => {
                  const selected = p.id === activeId;
                  return (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => {
                        setTestResult(null);
                        setDraft((prev) => (prev ? { ...prev, activeProvider: p.id } : prev));
                      }}
                      className={cn(
                        "flex cursor-pointer flex-col items-start gap-1 rounded-md border p-2.5 text-left transition-colors",
                        selected
                          ? "border-primary bg-primary/10"
                          : "border-border bg-background hover:border-muted-foreground/40",
                      )}
                    >
                      <div className="flex w-full items-center justify-between gap-2">
                        <span className="text-[12px] font-semibold text-foreground">{p.name}</span>
                        {p.supportsNativeAudio ? (
                          <Badge variant="info" className="text-[9px]">
                            <AudioLines /> Native Audio
                          </Badge>
                        ) : (
                          <Badge variant="outline" className="text-[9px]">
                            Beat-Analyse
                          </Badge>
                        )}
                      </div>
                      <span className="font-mono text-[10px] text-muted-foreground">{p.defaultModel}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <div className="flex items-center justify-between">
                <Label htmlFor="ai-api-key">API Key {!activeMeta?.needsApiKey && "(optional for local Ollama)"}</Label>
                <span className="flex items-center gap-1 text-[10px] text-muted-foreground">
                  <ShieldCheck className="size-3 text-success" /> Local config only
                </span>
              </div>
              <div className="flex gap-1.5">
                <Input
                  id="ai-api-key"
                  type={showKey ? "text" : "password"}
                  value={activeCfg.apiKey}
                  onChange={(e) => updateCfg({ apiKey: e.target.value })}
                  placeholder={activeMeta?.needsApiKey ? "Enter API key..." : "Optional (e.g. sk-or-... for OpenRouter)"}
                  className="font-mono"
                />
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  title={showKey ? "Hide key" : "Show key"}
                  onClick={() => setShowKey((v) => !v)}
                >
                  {showKey ? <EyeOff /> : <Eye />}
                </Button>
              </div>
            </div>

            <div className="flex flex-col gap-1.5">
              <Label htmlFor="ai-model">Model</Label>
              <Input
                id="ai-model"
                value={activeCfg.model}
                onChange={(e) => updateCfg({ model: e.target.value })}
                placeholder={activeMeta?.defaultModel}
                className="font-mono"
              />
              {(activeMeta?.suggestedModels?.length ?? 0) > 0 && (
                <div className="flex flex-wrap gap-1">
                  {activeMeta?.suggestedModels?.map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => updateCfg({ model: m })}
                      className={cn(
                        "cursor-pointer rounded-sm border px-1.5 py-0.5 font-mono text-[10px] transition-colors",
                        activeCfg.model === m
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

            {activeMeta?.supportsNativeAudio && (
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="ai-audio-model">Audio Model (Song-to-Show native audio)</Label>
                <Input
                  id="ai-audio-model"
                  value={activeCfg.audioModel ?? ""}
                  onChange={(e) => updateCfg({ audioModel: e.target.value })}
                  placeholder={activeMeta.defaultAudioModel || "gemini-4-neon"}
                  className="font-mono"
                />
                <span className="text-[10px] text-muted-foreground">
                  Used when sending audio files directly to {activeMeta.name} alongside local beat & energy analysis.
                </span>
              </div>
            )}

            {activeMeta?.needsBaseUrl && (
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="ai-base-url">
                  Base URL {activeId === "openai" && "(optional, leave blank for api.openai.com)"}
                </Label>
                <Input
                  id="ai-base-url"
                  value={activeCfg.baseUrl ?? ""}
                  onChange={(e) => updateCfg({ baseUrl: e.target.value })}
                  placeholder={activeId === "custom" ? "http://localhost:11434/v1" : "https://api.openai.com/v1"}
                  className="font-mono"
                />
                {activeId === "custom" && (
                  <div className="flex flex-wrap gap-1">
                    {CUSTOM_URL_PRESETS.map((preset) => (
                      <button
                        key={preset.label}
                        type="button"
                        onClick={() => updateCfg({ baseUrl: preset.baseUrl, model: preset.model })}
                        className="cursor-pointer rounded-sm border border-border bg-background px-1.5 py-0.5 text-[10px] text-muted-foreground hover:border-primary/50 hover:text-foreground"
                      >
                        {preset.label}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}

            {testResult && (
              <div
                className={cn(
                  "flex items-start gap-2 rounded-md border p-2.5 text-[11px]",
                  testResult.ok
                    ? "border-success/40 bg-success/10 text-success"
                    : "border-destructive/40 bg-destructive/10 text-destructive",
                )}
              >
                {testResult.ok ? (
                  <CheckCircle2 className="mt-0.5 size-3.5 shrink-0" />
                ) : (
                  <XCircle className="mt-0.5 size-3.5 shrink-0" />
                )}
                <span className="min-w-0 break-words">{testResult.msg}</span>
              </div>
            )}
          </div>
        )}

        <DialogFooter className="items-center">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!draft || testing}
            onClick={() => void handleTest()}
            className="mr-auto"
          >
            {testing ? <Loader2 className="animate-spin" /> : <PlugZap />}
            Test Connection
          </Button>
          <Button type="button" variant="ghost" size="sm" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button type="button" size="sm" disabled={!draft || saving} onClick={() => void handleSave()}>
            {saving && <Loader2 className="animate-spin" />}
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
