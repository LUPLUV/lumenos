import { useEffect } from "react";
import { Events } from "@wailsio/runtime";
import {
  EngineFrame,
  OutputsStatus,
  ProgrammerChanged,
  SelectionChanged,
  ShowChanged,
  TempoChanged,
  TimelineTransport,
  WindowService,
  WindowStage,
} from "@/lib/api";
import { useConsole } from "@/store/console";
import { useProgrammer } from "@/store/programmer";
import { useTimeline } from "@/store/timeline";
import { useVisualizer } from "@/store/visualizer";

/**
 * Subscribes to backend events once per window. Both the console and the
 * detached 3D window run this, so they share live DMX, selection, programmer,
 * stage and show changes through the Go backend:
 *  - engine:frame        throttled DMX output (~30 FPS, only on change)
 *  - outputs:status      per-output connection status (1 Hz)
 *  - show:changed        show structure changed (patch, stage, presets, …)
 *  - programmer:changed  programmer values / live effects
 *  - selection:changed   shared fixture selection
 *  - timeline:transport  playback state (the UI extrapolates the playhead)
 *  - tempo:changed       global BPM
 *  - window:stage        3D view detached / docked
 */
export function useEngineEvents() {
  useEffect(() => {
    const cs = useConsole.getState();
    void cs.loadAll();
    void useProgrammer.getState().sync();
    void useTimeline.getState().refresh();
    void WindowService.GetStageWindow().then((s) => useVisualizer.getState().setDetached(s.open));

    const offs = [
      Events.On(EngineFrame, (ev) => useConsole.getState().applyFrame(ev.data)),
      Events.On(OutputsStatus, (ev) => useConsole.getState().setOutputs(ev.data ?? [])),
      Events.On(ShowChanged, (ev) => {
        const s = useConsole.getState();
        s.setShow(ev.data);
        void s.refreshShowData();
        void useTimeline.getState().refresh();
      }),
      Events.On(ProgrammerChanged, (ev) => useProgrammer.getState().receive(ev.data)),
      Events.On(SelectionChanged, (ev) => useConsole.getState().receiveSelection(ev.data ?? [])),
      Events.On(TimelineTransport, (ev) => useTimeline.getState().receiveTransport(ev.data)),
      Events.On(TempoChanged, (ev) => useConsole.setState({ bpm: ev.data.bpm })),
      Events.On(WindowStage, (ev) => useVisualizer.getState().setDetached(ev.data.open)),
    ];
    return () => offs.forEach((off) => off());
  }, []);
}
