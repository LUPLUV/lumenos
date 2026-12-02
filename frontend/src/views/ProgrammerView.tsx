import * as React from "react";
import {
  Eraser,
  Lightbulb,
  PanelRightClose,
  PanelRightOpen,
  Plus,
  SlidersHorizontal,
  Sparkles,
  Waves,
  X,
} from "lucide-react";
import { ChannelBank } from "@/components/ChannelBank";
import { Encoders, RawChannels } from "@/components/programmer/Encoders";
import { FXGenerator } from "@/components/programmer/FXGenerator";
import { GroupPool } from "@/components/programmer/GroupPool";
import { PresetPools } from "@/components/programmer/PresetPools";
import { Stage3DPanel } from "@/components/visualizer/Stage3DPanel";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useConsole } from "@/store/console";
import { useProgrammer } from "@/store/programmer";
import { useVisualizer } from "@/store/visualizer";

/**
 * The main console view:
 *   top-left    group tiles + fixture strip | tabbed preset pools
 *   bottom-left context-dependent encoders, FX generator, raw channels
 *   right       embedded 3D stage (or a placeholder while it is popped out)
 */
export function ProgrammerView() {
  const patchCount = useConsole((s) => s.patch.length);
  const setView = useConsole((s) => s.setView);
  const showPreview = useVisualizer((s) => s.showPreview);

  if (patchCount === 0) {
    return (
      <div className="flex h-full items-center justify-center p-3">
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border px-16 py-12 text-muted-foreground">
          <Lightbulb className="size-8 opacity-50" />
          <div>No fixtures patched yet.</div>
          <Button variant="outline" onClick={() => setView("patch")}>
            <Plus /> Patch fixtures
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 gap-3 p-3">
      <div className="flex min-h-0 min-w-0 flex-1 flex-col gap-3">
        <div className="grid min-h-[230px] grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)] gap-3" style={{ height: "42%" }}>
          <GroupPool />
          <PresetPools />
        </div>
        <ProgrammerPanel />
      </div>
      {showPreview && <Stage3DPanel compact className="max-w-[40%] basis-[36%]" />}
    </div>
  );
}

function ProgrammerPanel() {
  const selected = useConsole((s) => s.selected);
  const patch = useConsole((s) => s.patch);
  const inProgrammer = useProgrammer((s) => Object.keys(s.fixtures).length);
  const effects = useProgrammer((s) => s.effects.length);
  const { clear, release, highlight } = useProgrammer();
  const showPreview = useVisualizer((s) => s.showPreview);
  const setShowPreview = useVisualizer((s) => s.setShowPreview);

  const summary = React.useMemo(() => {
    const byId = new Map(patch.map((p) => [p.id, p]));
    const kinds = new Map<string, number>();
    for (const id of selected) {
      const k = byId.get(id)?.kind ?? "other";
      kinds.set(k, (kinds.get(k) ?? 0) + 1);
    }
    return [...kinds].map(([k, n]) => `${n} ${k}`).join(" · ");
  }, [selected, patch]);

  return (
    <section className="flex min-h-0 flex-1 flex-col rounded-lg border border-border bg-panel p-2">
      <Tabs defaultValue="attributes" className="flex min-h-0 flex-1 flex-col">
        <div className="flex items-center gap-2">
          <TabsList>
            <TabsTrigger value="attributes">
              <SlidersHorizontal /> Attributes
            </TabsTrigger>
            <TabsTrigger value="fx">
              <Waves /> FX
            </TabsTrigger>
            <TabsTrigger value="raw">
              <Sparkles /> Channels
            </TabsTrigger>
            <TabsTrigger value="dmx">DMX test</TabsTrigger>
          </TabsList>
          <div className="min-w-0 truncate text-[11px] text-muted-foreground">
            {selected.length === 0 ? "nothing selected" : `${selected.length} selected · ${summary}`}
          </div>
          <div className="ml-auto flex shrink-0 items-center gap-1">
            <span
              className={
                "rounded-sm border px-1.5 py-0.5 font-mono text-[10px] " +
                (inProgrammer || effects ? "border-primary/50 text-primary" : "border-border text-muted-foreground")
              }
              title="Fixtures with programmer values / live effects"
            >
              PROG {inProgrammer}
              {effects > 0 && ` · FX ${effects}`}
            </span>
            <Button
              size="sm"
              variant="ghost"
              disabled={selected.length === 0}
              onClick={() => void highlight()}
              title="Full white on the selection"
            >
              <Lightbulb /> Highlight
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={selected.length === 0}
              onClick={() => void release(selected)}
              title="Remove the selection from the programmer"
            >
              <X /> Release
            </Button>
            <Button
              size="sm"
              variant={inProgrammer || effects ? "secondary" : "ghost"}
              className={inProgrammer || effects ? "text-primary" : undefined}
              onClick={() => void clear()}
              title="Clear the programmer (all values and live effects)"
            >
              <Eraser /> Clear
            </Button>
            <Button
              size="icon-sm"
              variant="ghost"
              title={showPreview ? "Hide 3D preview" : "Show 3D preview"}
              onClick={() => setShowPreview(!showPreview)}
            >
              {showPreview ? <PanelRightClose /> : <PanelRightOpen />}
            </Button>
          </div>
        </div>
        <TabsContent value="attributes" className="flex min-h-0 flex-1 flex-col pt-2">
          <Encoders />
        </TabsContent>
        <TabsContent value="fx" className="flex min-h-0 flex-1 flex-col pt-2">
          <FXGenerator />
        </TabsContent>
        <TabsContent value="raw" className="flex min-h-0 flex-1 flex-col pt-2">
          <RawChannels />
        </TabsContent>
        <TabsContent value="dmx" className="flex min-h-0 flex-1 flex-col gap-2 pt-2">
          <ChannelBank />
        </TabsContent>
      </Tabs>
    </section>
  );
}
