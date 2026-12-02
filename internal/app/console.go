// Package app wires the engine, outputs, fixture library, programmer,
// effects, timeline and show persistence together and exposes them to the
// frontend as Wails services.
package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lumenos/internal/appdir"
	"lumenos/internal/engine"
	"lumenos/internal/fixture"
	"lumenos/internal/fx"
	"lumenos/internal/output"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
	"lumenos/internal/timeline"
)

// Event names emitted to the frontend (all windows). They are registered
// with typed payloads in main.go so the binding generator emits TypeScript
// types for them.
const (
	EventFrame         = "engine:frame"
	EventShowChanged   = "show:changed"
	EventOutputsStatus = "outputs:status"
	// EventCloseRequested asks the frontend to confirm closing a show with
	// unsaved changes (save / discard / cancel).
	EventCloseRequested = "app:close-requested"
	EventProgrammer     = "programmer:changed"
	EventSelection      = "selection:changed"
	EventTransport      = "timeline:transport"
	EventTempo          = "tempo:changed"
	EventStageWindow    = "window:stage"
	EventAIProgress     = "ai:progress"
)

// Engine sources. LTP priority (highest wins on position, colour, beam):
// channel test faders > live effects > programmer > timeline. Intensity is
// HTP across all of them.
const (
	SourceTimeline   = "timeline"
	SourceProgrammer = "programmer"
	SourceFX         = "fx"
	SourceChannels   = "channels"
)

var sourcePriorities = map[string]int{SourceTimeline: 10, SourceProgrammer: 20, SourceFX: 30, SourceChannels: 40}

// ShowInfo summarises the open show for the UI.
type ShowInfo struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Dirty        bool   `json:"dirty"`
	FixtureCount int    `json:"fixtureCount"`
	Universes    int    `json:"universes"`
}

// TempoInfo is the global tempo.
type TempoInfo struct {
	BPM float64 `json:"bpm"`
}

// AIProgress reports Song-to-Show progress to the frontend.
type AIProgress struct {
	Stage   string `json:"stage"`
	Message string `json:"message"`
	Percent int    `json:"percent"`
}

type aiSnapshot struct {
	show *showfile.Show
	prog programmer.Snapshot
}

// Console is the application core shared by all services.
type Console struct {
	Engine     *engine.Engine
	Outputs    *output.Manager
	Library    *fixture.Library
	Programmer *programmer.Programmer
	FX         *fx.Runner
	Player     *timeline.Player
	Tapper     fx.Tapper
	// Dirs is the per-user data folder (~/lumenos); zero until UseDataDirs.
	Dirs appdir.Dirs

	mu    sync.RWMutex
	show  *showfile.Show
	path  string
	dirty bool

	rig atomic.Pointer[programmer.Rig]
	// timelineProblems are clips that could not be compiled, per timeline.
	timelineProblems map[int][]string
	aiUndo           *aiSnapshot

	emitMu sync.RWMutex
	emit   func(name string, data any)
}

// NewConsole creates a console with an empty show and a default (disabled)
// Art-Net output.
func NewConsole() *Console {
	return newConsole(nil)
}

// newConsole lets tests drive time (engine, effects and timeline share it).
func newConsole(now func() time.Time) *Console {
	c := &Console{
		Outputs: output.NewManager(nil),
		Library: fixture.NewLibrary(),
	}
	opts := engine.Options{Universes: 4, Sink: c.Outputs}
	if now != nil {
		opts.Now = now
	}
	c.Engine = engine.New(opts)
	c.Programmer = programmer.New(SourceProgrammer, func(cmd engine.Command) { c.Engine.Dispatch(cmd) })
	c.FX = fx.NewRunner(showfile.DefaultBPM)
	c.Player = timeline.NewPlayer(opts.Now)

	cmds := engine.Batch{}
	for src, prio := range sourcePriorities {
		cmds = append(cmds, engine.SetSourcePriority{Source: src, Priority: prio})
	}
	cmds = append(cmds,
		engine.AddGenerator{Source: SourceTimeline, Generator: c.Player},
		engine.AddGenerator{Source: SourceFX, Generator: c.FX},
	)
	c.Engine.Dispatch(cmds)

	c.Programmer.OnEffects(func(runs []programmer.EffectRun) { c.FX.SetEffects(runs, c.Rig()) })
	c.Programmer.OnChange(func() { c.emitEvent(EventProgrammer, c.Programmer.State()) })
	c.Programmer.OnSelection(func(ids []int) { c.emitEvent(EventSelection, ids) })
	c.Player.OnChange(func(t timeline.Transport) { c.emitEvent(EventTransport, t) })

	c.show = defaultShow()
	c.mu.Lock()
	_ = c.applyShowLocked()
	c.mu.Unlock()
	return c
}

// UseDataDirs makes the console use the per-user data folder: imported
// fixture types are saved to and loaded from Dirs.Fixtures, and the show
// dialogs start in Dirs.Projects. Errors from unreadable fixture files are
// returned, but the folder is still used.
func (c *Console) UseDataDirs(d appdir.Dirs) error {
	c.mu.Lock()
	c.Dirs = d
	c.mu.Unlock()
	err := c.Library.UseStore(d.Fixtures)
	c.mu.Lock()
	c.rebuildLocked() // imported types may complete the patch
	c.mu.Unlock()
	return err
}

// dialogDir is where the open/save dialogs start: the folder of the current
// show if it has been saved, else the projects folder.
func (c *Console) dialogDir() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.path != "" {
		return filepath.Dir(c.path)
	}
	return c.Dirs.Projects
}

func defaultShow() *showfile.Show {
	s := showfile.New("Untitled")
	mapping := make([]output.ArtNetUniverseMap, 0, s.Universes)
	for u := 1; u <= s.Universes; u++ {
		mapping = append(mapping, output.DefaultArtNetMapping(u))
	}
	s.Outputs = []output.OutputConfig{{
		ID:      "artnet-1",
		Name:    "Art-Net",
		Type:    output.DriverArtNet,
		Enabled: false,
		ArtNet:  &output.ArtNetConfig{TargetIP: "255.255.255.255", Universes: mapping},
	}}
	return s
}

// SetEmitter installs the function used to emit frontend events.
func (c *Console) SetEmitter(fn func(name string, data any)) {
	c.emitMu.Lock()
	c.emit = fn
	c.emitMu.Unlock()
}

func (c *Console) emitEvent(name string, data any) {
	c.emitMu.RLock()
	fn := c.emit
	c.emitMu.RUnlock()
	if fn != nil {
		fn(name, data)
	}
}

func (c *Console) infoLocked() ShowInfo {
	return ShowInfo{
		Name:         c.show.Name,
		Path:         c.path,
		Dirty:        c.dirty,
		FixtureCount: len(c.show.Patch),
		Universes:    c.show.Universes,
	}
}

// Info returns a summary of the open show.
func (c *Console) Info() ShowInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.infoLocked()
}

// Rig returns the resolved rig of the current show.
func (c *Console) Rig() *programmer.Rig {
	if r := c.rig.Load(); r != nil {
		return r
	}
	return &programmer.Rig{Profiles: map[int]*programmer.Profile{}}
}

func (c *Console) notifyShowChanged() {
	c.emitEvent(EventShowChanged, c.Info())
}

// markDirtyLocked records a show change and refreshes everything derived
// from the show (rig, programmer, effects, timelines). c.mu must be held.
func (c *Console) markDirtyLocked() {
	c.dirty = true
	c.rebuildLocked()
}

// rebuildLocked derives the real-time state from the show.
func (c *Console) rebuildLocked() {
	c.applyLayoutLocked()
	rig := programmer.NewRig(c.show, c.Library)
	c.rig.Store(rig)
	c.Programmer.SetRig(rig) // re-aims targets, re-runs live effects
	c.FX.SetBPM(c.show.BPM)

	compiled := make([]*timeline.Compiled, 0, len(c.show.Timelines))
	c.timelineProblems = map[int][]string{}
	for i := range c.show.Timelines {
		ct := timeline.Compile(&c.show.Timelines[i], c.show.Presets, rig)
		compiled = append(compiled, ct)
		if len(ct.Problems) > 0 {
			c.timelineProblems[ct.ID] = ct.Problems
		}
	}
	c.Player.Load(compiled)
}

// applyShowLocked pushes the complete show state into engine and outputs.
func (c *Console) applyShowLocked() error {
	for i := range c.show.Fixtures {
		def := c.show.Fixtures[i]
		if _, exists := c.Library.Get(def.ID); !exists {
			_ = c.Library.Add(&def)
		}
	}
	c.Engine.Dispatch(engine.SetUniverseCount{Count: c.show.Universes})
	c.rebuildLocked()
	return c.Outputs.Apply(c.show.Outputs)
}

// applyLayoutLocked derives the per-slot engine behaviour from the patch.
func (c *Console) applyLayoutLocked() {
	n := c.show.Universes
	layouts := make([][]engine.ChannelInfo, n)
	for u := range layouts {
		layouts[u] = make([]engine.ChannelInfo, engine.ChannelsPerUniverse)
		for i := range layouts[u] {
			layouts[u][i] = engine.DefaultChannelInfo()
		}
	}
	for _, p := range c.show.Patch {
		mode, ok := c.modeOf(p)
		if !ok || p.Universe < 1 || p.Universe > n {
			continue
		}
		lay := layouts[p.Universe-1]
		base := p.Address - 1
		// Slots of the footprint not covered by a channel are plain LTP, non-intensity.
		for i := 0; i < mode.Footprint && base+i < engine.ChannelsPerUniverse; i++ {
			lay[base+i] = engine.ChannelInfo{Merge: engine.MergeLTP}
		}
		for _, ch := range mode.Channels {
			idx := base + ch.Offset
			if idx >= engine.ChannelsPerUniverse {
				continue
			}
			info := engine.ChannelInfo{Merge: engine.MergeLTP, Default: ch.Default}
			if mode.IsIntensity(ch) {
				info.Merge, info.Intensity = engine.MergeHTP, true
			}
			if ch.Is16Bit() {
				if fine := base + ch.FineOffset; fine < engine.ChannelsPerUniverse {
					info.FineOffset = ch.FineOffset - ch.Offset
					lay[fine] = engine.ChannelInfo{IsFine: true}
				}
			}
			lay[idx] = info
		}
	}
	cmds := make(engine.Batch, 0, n)
	for u := range layouts {
		cmds = append(cmds, engine.SetChannelLayout{Universe: u + 1, Infos: layouts[u]})
	}
	c.Engine.Dispatch(cmds)
}

func (c *Console) modeOf(p showfile.PatchedFixture) (fixture.Mode, bool) {
	def, ok := c.Library.Get(p.DefinitionID)
	if !ok {
		return fixture.Mode{}, false
	}
	return def.Mode(p.Mode)
}

// fixtureLocked finds a patched fixture by ID.
func (c *Console) fixtureLocked(id int) (showfile.PatchedFixture, bool) {
	for _, p := range c.show.Patch {
		if p.ID == id {
			return p, true
		}
	}
	return showfile.PatchedFixture{}, false
}

// embedDefinitionsLocked stores every non-builtin definition used by the patch
// in the show so the file is self-contained.
func (c *Console) embedDefinitionsLocked() {
	used := map[string]bool{}
	for _, p := range c.show.Patch {
		used[p.DefinitionID] = true
	}
	defs := []fixture.FixtureDefinition{}
	for _, id := range sortedKeys(used) {
		if d, ok := c.Library.Get(id); ok && d.Source != fixture.SourceBuiltin {
			defs = append(defs, *d)
		}
	}
	c.show.Fixtures = defs
}

// replaceShow installs a new show and resets programmer and playback.
func (c *Console) replaceShow(s *showfile.Show, path string) error {
	c.Programmer.Release(nil)
	c.Programmer.SetSelection(nil)
	_, _ = c.Player.Stop()
	c.mu.Lock()
	c.show = s
	c.path = path
	c.dirty = false
	c.aiUndo = nil
	err := c.applyShowLocked()
	c.mu.Unlock()
	c.Engine.Dispatch(
		engine.ReleaseSource{Source: SourceChannels},
		engine.ClearAllOverrides{},
	)
	c.notifyShowChanged()
	c.emitEvent(EventTempo, TempoInfo{BPM: s.BPM})
	return err
}

// NewShow resets to an empty show.
func (c *Console) NewShow() error {
	return c.replaceShow(defaultShow(), "")
}

// LoadShow opens a show file (older schema versions are migrated).
func (c *Console) LoadShow(path string) error {
	s, err := showfile.Load(path)
	if err != nil {
		return err
	}
	var missing []string
	for _, p := range s.Patch {
		if _, ok := c.Library.Get(p.DefinitionID); !ok && !embeds(s, p.DefinitionID) {
			missing = append(missing, p.DefinitionID)
		}
	}
	if err := c.replaceShow(s, path); err != nil {
		return fmt.Errorf("show loaded, but some outputs failed: %w", err)
	}
	if len(missing) > 0 {
		return fmt.Errorf("show loaded, but fixture types are missing: %s", strings.Join(missing, ", "))
	}
	return nil
}

func embeds(s *showfile.Show, id string) bool {
	for _, d := range s.Fixtures {
		if d.ID == id {
			return true
		}
	}
	return false
}

// SaveShow writes the show to path (or the current path if empty).
func (c *Console) SaveShow(path string) error {
	c.mu.Lock()
	if path == "" {
		path = c.path
	}
	if path == "" {
		c.mu.Unlock()
		return errors.New("no file path")
	}
	path = showfile.WithExtension(path)
	c.show.Outputs = c.Outputs.Configs()
	c.embedDefinitionsLocked()
	if c.show.Name == "" || c.show.Name == "Untitled" {
		c.show.Name = strings.TrimSuffix(filepath.Base(path), showfile.Extension)
	}
	err := showfile.Save(path, c.show)
	if err == nil {
		c.path = path
		c.dirty = false
	}
	c.mu.Unlock()
	c.notifyShowChanged()
	return err
}

// mutate runs fn on the show under the lock; if it succeeds the show is
// marked dirty, derived state is rebuilt and the UI is notified.
func (c *Console) mutate(fn func(s *showfile.Show) error) error {
	c.mu.Lock()
	if err := fn(c.show); err != nil {
		c.mu.Unlock()
		return err
	}
	c.markDirtyLocked()
	c.mu.Unlock()
	c.notifyShowChanged()
	return nil
}

// Start launches the engine.
func (c *Console) Start() error {
	return c.Engine.Start()
}

// Stop halts the engine and all outputs.
func (c *Console) Stop() {
	c.Engine.Stop()
	c.Outputs.StopAll()
}
