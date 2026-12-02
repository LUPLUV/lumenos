# LumenOS

Lighting control console — Wails v3 (Go) backend, React + TypeScript + Tailwind + shadcn/ui frontend.

## Run

```sh
wails3 dev          # development (hot reload)
wails3 build        # production binary in bin/
go test ./...       # backend unit tests
```

## Layout

| Path | Purpose |
|---|---|
| `internal/engine` | 44 Hz DMX render loop, command bus, HTP/LTP merge with source priorities, 16-bit, generators (effects/timeline run inside the loop), ~30 FPS UI broadcasts |
| `internal/output` | `OutputDriver` interface, Art-Net (UDP 6454), Enttec DMX USB Pro, `Manager` routing |
| `internal/fixture` | Canonical fixture model (incl. pan/tilt ranges), built-ins, OFL JSON importer, GDTF importer |
| `internal/showfile` | The data model and `.lshow` JSON (schemaVersion 3; v1/v2 are migrated on load): patch with 3D transforms, stage + trusses + points of interest, tagged groups, typed presets (semantic looks), timelines, effect specs |
| `internal/kinematics` | `CalculatePanTilt` (3D target → pan/tilt, exact for any mounting rotation), forward kinematics, spatial sorting / phases |
| `internal/programmer` | Semantic attribute layer: per-fixture profiles (RGB/RGBW/CMY/wheel/CCT, shutter, pan/tilt), the rig (groups, tags, POIs), the live programmer (looks, raw channels, live effects, shared selection) |
| `internal/fx` | BPM-synchronised parametric effects (dimmer wave, colour chase, pan/tilt circle & sweep, strobe pulse), tap tempo |
| `internal/timeline` | Timeline compiler and player: cue / FX / master tracks, fades, beat-aligned clips, play/pause/stop/seek/loop |
| `internal/ai` | `BuildStageContext` (compact JSON for LLM prompts) and `ApplyAIActionPlan` (validated, all-or-nothing) |
| `internal/appdir` | Per-user data folder (`~/lumenos`) |
| `internal/app` | Console core + Wails services: Engine, Patch, Programmer, Preset, Tempo, Timeline, AI, Window, Output, Show |
| `frontend/src` | Views (Programmer, Timeline, Stage 3D, Stage plot, Patch, Outputs), Zustand stores, shadcn/ui components |
| `frontend/src/components/visualizer` | 3D visualizer (three.js / React Three Fiber, lazy-loaded) |

Bindings are generated into `frontend/bindings` (`wails3 generate bindings -clean=true -ts -i`); the frontend imports them via `src/lib/api.ts`.

## Console

| Key | View |
|---|---|
| F1 | Programmer: group tiles, preset pools (colour, position + 3D points of interest, beam, scenes), context-dependent encoders, FX generator, 3D preview |
| F2 | Timeline editor: tracks for cues, effects and master fades; drag clips, edges and fade handles; scrub the ruler to preview on stage |
| F3 | Stage 3D: rig editing, stage, trusses, points of interest |
| F4 / F5 / F6 | Stage plot (2D) / Patch / Outputs |

Engine sources, highest LTP priority first: channel test faders, live effects, programmer, timeline. Intensity is HTP across all of them.

**Pop out 3D** (top bar) moves the 3D stage into its own window, e.g. on a second monitor; the console then stops rendering its own canvas. Closing that window docks the view again. Selection, programmer values, DMX and show changes reach both windows through backend events.

```sh
lumenos [--stage-window] [show.lshow]   # open a show, optionally with the 3D window detached
```

## AI interface

The AI drawer (top bar) shows the live stage context a model would receive and applies action plans (JSON) — the model connection itself is not wired up yet. A plan can create/update tagged groups (optionally sorted spatially), generic presets, a live programmer state with effects, and a timeline with sections and beat-timed events. Plans are validated completely before anything changes. See `internal/ai/plan.go` for the schema and “Example” in the drawer.

## Data folder

LumenOS keeps its data in `~/lumenos` (created on first start):

| Folder | Contents |
|---|---|
| `projects/` | Show files (`.lshow`); the open/save dialogs start here until a show has been saved elsewhere |
| `fixtures/` | Imported fixture types (OFL/GDTF, stored as JSON), loaded at every start |

Set `LUMENOS_HOME` to use another folder (e.g. `LUMENOS_HOME=/tmp/lumenos wails3 dev`).

## 3D visualizer

Coordinates are metres with the origin at downstage centre on the deck: X to the right (seen from the audience), Y up, Z towards the audience. Fixture rotations are Euler XYZ in degrees; at zero rotation the beam points straight up, so hung fixtures have `rotation.x = 180`.

The scene reads live DMX from a mutable per-universe buffer (`src/lib/liveDmx.ts`) inside `useFrame`, so intensity, colour, pan/tilt (16-bit), zoom and strobe animate at display rate without React re-renders. Moving heads use each fixture's pan/tilt range and the same head geometry as `internal/kinematics`, so aiming in Go lands exactly in the view. Only the first 16 fixtures get real spot lights; all fixtures get lens glow and haze beams. With **Aim** on, clicking the stage points the selected heads there; clicking a point of interest aims at it.
