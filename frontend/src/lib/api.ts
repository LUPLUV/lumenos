// Single entry point for the generated Wails bindings, so views never import
// from deep binding paths directly.
export {
  AIService,
  EngineService,
  OutputService,
  PatchService,
  PresetService,
  ProgrammerService,
  ShowService,
  TempoService,
  TimelineService,
  WindowService,
} from "@bindings/lumenos/internal/app";
export type {
  AddFixturesRequest,
  AIProgress,
  AudioFileData,
  ChannelValue,
  EngineStatus,
  FixtureCaps,
  LayoutUpdate,
  MapFixtureRequest,
  MapFixtureResponse,
  PatchEntry,
  PromptResponse,
  ShowInfo,
  SongShowRequest,
  SongShowResponse,
  StageWindowState,
  TempoInfo,
  TimelineInfo,
  TransformUpdate,
} from "@bindings/lumenos/internal/app";
export { DriverType, State as OutputState } from "@bindings/lumenos/internal/output";
export type {
  ArtNetConfig,
  ArtNetUniverseMap,
  EnttecConfig,
  NetworkInterface,
  OutputConfig,
  OutputStatus,
  SerialPortInfo,
} from "@bindings/lumenos/internal/output";
export { ChannelType, Resolution, Source as FixtureSource } from "@bindings/lumenos/internal/fixture";
export type {
  Capability,
  Channel,
  FixtureDefinition,
  MatrixLayout,
  Mode as FixtureMode,
  Summary as FixtureSummary,
} from "@bindings/lumenos/internal/fixture";
export type { Frame, Stats as EngineStats } from "@bindings/lumenos/internal/engine";
export type {
  Clip,
  EffectSpec,
  FixtureLook,
  FixtureSet,
  Group,
  Look,
  Placement,
  POI,
  Preset,
  Section,
  Stage,
  Target,
  Timeline,
  Track,
  Truss,
  Vec3,
} from "@bindings/lumenos/internal/showfile";
export {
  EffectType,
  PhaseMode,
  PresetType,
  RiggingType,
  TrackKind,
  Waveform,
} from "@bindings/lumenos/internal/showfile";
export type { FixtureState, LiveEffect, State as ProgrammerState } from "@bindings/lumenos/internal/programmer";
export type { Transport } from "@bindings/lumenos/internal/timeline";
export type {
  ProviderConfig,
  ProviderMeta,
  Result as AIResult,
  Settings as AISettings,
  StageContextJSON,
} from "@bindings/lumenos/internal/ai";
export type { Analysis as AudioAnalysis, EnergyPoint } from "@bindings/lumenos/internal/audio";
export {
  AiProgress,
  AppCloseRequested,
  EngineFrame,
  OutputsStatus,
  ProgrammerChanged,
  SelectionChanged,
  ShowChanged,
  TempoChanged,
  TimelineTransport,
  WindowStage,
} from "@bindings/events";
