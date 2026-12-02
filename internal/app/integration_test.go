package app

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"lumenos/internal/engine"
	"lumenos/internal/showfile"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

// rig: fixture 1 = moving head at 1.1 (pan 1.1/1.2, tilt 1.3/1.4, dimmer 1.6),
// fixtures 2–3 = RGBW at 1.101 and 1.105.
func newTestConsole(t *testing.T) (*Console, *fakeClock) {
	t.Helper()
	clk := &fakeClock{t: time.Unix(5000, 0)}
	c := newConsole(clk.Now)
	ps := NewPatchService(c)
	if _, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/moving-head", Mode: "11ch", Universe: 1, Address: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := ps.AddFixtures(AddFixturesRequest{DefinitionID: "generic/rgbw", Mode: "4ch", Count: 2, Universe: 1, Address: 101}); err != nil {
		t.Fatal(err)
	}
	return c, clk
}

func frame(c *Console) [engine.ChannelsPerUniverse]byte {
	c.Engine.RenderOnce()
	u, _ := c.Engine.Universe(1)
	return u
}

func TestTimelinePlaybackLoopAndPriorities(t *testing.T) {
	c, clk := newTestConsole(t)
	ts, prog, ps := NewTimelineService(c), NewProgrammerService(c), NewPresetService(c)

	red, err := ps.SavePreset(showfile.Preset{Name: "Red", Type: showfile.PresetColor, Look: &showfile.Look{Color: showfile.S("#ff0000"), Dimmer: showfile.F(1)}})
	if err != nil {
		t.Fatal(err)
	}
	if red.Look.Dimmer != nil {
		t.Error("colour preset kept a dimmer value")
	}
	tl, err := ts.CreateTimeline("Song")
	if err != nil {
		t.Fatal(err)
	}
	tl.DurationMs = 4000
	tl.Tracks[0].Clips = []showfile.Clip{{StartMs: 0, DurationMs: 4000, PresetID: red.ID, Look: &showfile.Look{Dimmer: showfile.F(1), Pan: showfile.F(0.75)}}}
	if tl, err = ts.SaveTimeline(tl); err != nil {
		t.Fatal(err)
	}
	if tl.Tracks[0].Clips[0].ID == 0 {
		t.Error("clip id not assigned")
	}

	if _, err := ts.Play(); err != nil {
		t.Fatal(err)
	}
	clk.Add(time.Second)
	u := frame(c)
	if pan, _ := engine.Split16(0.75); u[100] != 255 || u[103] != 0 || u[0] != pan {
		t.Errorf("playing: red=%d white=%d pan=%02x", u[100], u[103], u[0])
	}
	// The programmer has priority over the timeline for LTP (pan) …
	if err := prog.SetLook([]int{1}, showfile.Look{Pan: showfile.F(0.25)}); err != nil {
		t.Fatal(err)
	}
	if u := frame(c); u[0] != 0x40 {
		t.Errorf("programmer pan over timeline = %02x", u[0])
	}
	// … and live effects over the programmer.
	if _, err := prog.StartEffect(showfile.EffectSpec{Type: showfile.EffectPanTiltSweep, Fixtures: showfile.FixtureSet{FixtureIDs: []int{1}}, SpeedBeats: 4, Size: 1}); err != nil {
		t.Fatal(err)
	}
	clk.Add(500 * time.Millisecond) // 120 BPM: one beat = quarter sweep → +60°
	want, _ := engine.Split16(0.25 + 60.0/540)
	if u := frame(c); u[0] != want {
		t.Errorf("sweep pan = %02x, want %02x", u[0], want)
	}
	prog.Clear()

	// Pause holds, stop releases.
	st, _ := ts.Pause()
	if st.Playing || !st.Active {
		t.Errorf("pause = %+v", st)
	}
	clk.Add(10 * time.Second)
	if u := frame(c); u[100] != 255 {
		t.Errorf("paused red = %d", u[100])
	}
	_, _ = ts.Stop()
	if u := frame(c); u[100] != 0 {
		t.Errorf("stopped red = %d", u[100])
	}

	// Tempo change: beat-aligned clips keep their beat; others their time.
	tl.Tracks[0].Clips[0].BeatAligned = true
	tl.Tracks[0].Clips = append(tl.Tracks[0].Clips, showfile.Clip{StartMs: 1000, DurationMs: 1000, Look: &showfile.Look{Dimmer: showfile.F(0.5)}, Fixtures: showfile.FixtureSet{FixtureIDs: []int{2}}})
	if tl, err = ts.SaveTimeline(tl); err != nil {
		t.Fatal(err)
	}
	tl, err = ts.SetBPM(tl.ID, 60)
	if err != nil {
		t.Fatal(err)
	}
	if c0, c1 := tl.Tracks[0].Clips[0], tl.Tracks[0].Clips[1]; c0.DurationMs != 8000 || c1.StartMs != 1000 || tl.DurationMs != 8000 {
		t.Errorf("after BPM change: %+v / %+v, duration %d", c0, c1, tl.DurationMs)
	}
	if !c.Info().Dirty {
		t.Error("timeline edits did not mark the show dirty")
	}
}

func TestTempoAndTap(t *testing.T) {
	c, _ := newTestConsole(t)
	ts := NewTempoService(c)
	if info, err := ts.SetBPM(128.04); err != nil || info.BPM != 128 {
		t.Errorf("set = %+v %v", info, err)
	}
	if _, err := ts.SetBPM(5); err == nil {
		t.Error("5 BPM accepted")
	}
	if c.FX.BPM() != 128 {
		t.Errorf("runner bpm = %g", c.FX.BPM())
	}
	if got := ts.GetTempo(); got.BPM != 128 {
		t.Errorf("tempo = %+v", got)
	}
}

func TestSelectionIsSharedAndEmitted(t *testing.T) {
	c, _ := newTestConsole(t)
	var mu sync.Mutex
	events := map[string]int{}
	c.SetEmitter(func(name string, _ any) { mu.Lock(); events[name]++; mu.Unlock() })
	ps := NewProgrammerService(c)
	if got := ps.SetSelection([]int{3, 1, 99}); len(got) != 2 {
		t.Errorf("selection = %v", got)
	}
	if err := ps.SetLook(nil, showfile.Look{Dimmer: showfile.F(1)}); err != nil {
		t.Fatal(err)
	}
	if err := ps.AimAtPOI(nil, 1); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if events[EventSelection] != 1 || events[EventProgrammer] < 2 {
		t.Errorf("events = %v", events)
	}
	mu.Unlock()
	ps.SetSelection(nil)
	if err := ps.SetLook(nil, showfile.Look{Dimmer: showfile.F(1)}); err == nil {
		t.Error("look without selection accepted")
	}
}

func TestAIPlanThroughConsole(t *testing.T) {
	c, _ := newTestConsole(t)
	ai := NewAIService(c)
	ctx := ai.BuildStageContext()
	if len(ctx.Fixtures) != 3 || ctx.Fixtures[0].Kind != "moving-head" {
		t.Fatalf("context = %+v", ctx.Fixtures)
	}
	res, err := ai.ApplyActionPlan(`{
		"groups": [{"name": "Washes", "tags": ["wash"], "fixtures": {"fixtureIds": [2, 3]}}],
		"programmer": {"looks": [{"fixtures": {"tag": "wash"}, "look": {"color": "#00ff00", "dimmer": 1}}]},
		"timeline": {"name": "Intro", "bpm": 100, "events": [{"track": "cues", "startBeat": 0, "beats": 8, "fixtures": {"group": "Washes"}, "look": {"dimmer": 1}}]}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changes) != 2 {
		t.Errorf("changes = %v", res.Changes)
	}
	if u := frame(c); u[101] != 255 || u[105] != 255 {
		t.Errorf("live green = %d/%d", u[101], u[105])
	}
	tls := NewTimelineService(c).ListTimelines()
	if len(tls) != 1 || tls[0].DurationMs != 4800 || len(tls[0].Problems) != 0 {
		t.Errorf("timelines = %+v", tls)
	}
	// A failing plan changes nothing.
	before := len(NewPatchService(c).ListGroups())
	if _, err := ai.ApplyActionPlan(`{"groups": [{"name": "X", "fixtures": {"fixtureIds": [77]}}]}`); err == nil {
		t.Error("bad plan accepted")
	}
	if len(NewPatchService(c).ListGroups()) != before {
		t.Error("failed plan changed the show")
	}
	if ai.ExamplePlan() == "" {
		t.Error("no example plan")
	}
}

func TestLoadV1ShowMigratesToV3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.lshow")
	doc := `{"schemaVersion": 1, "name": "Old", "universes": 1,
		"patch": [{"id": 1, "name": "MH", "definitionId": "generic/moving-head", "mode": "11ch", "universe": 1, "address": 1, "layout": {"x": 2, "y": -3, "rotation": 0}}],
		"groups": [{"id": 1, "name": "All", "fixtureIds": [1]}],
		"presets": [{"id": 1, "name": "Pos", "type": "position", "values": [{"fixtureId": 1, "attribute": "Pan", "value": 0.25}, {"fixtureId": 1, "attribute": "Tilt", "value": 0.75}]}],
		"outputs": []}`
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	c, _ := newTestConsole(t)
	if err := c.LoadShow(path); err != nil {
		t.Fatal(err)
	}
	st := NewPatchService(c).GetStage()
	if len(st.POIs) != 7 || len(st.Trusses) != 1 {
		t.Errorf("stage = %+v", st)
	}
	if p := NewPatchService(c).GetPatch()[0]; p.Position.X != 2 || p.Position.Z != -3 || p.RiggingType != showfile.RiggingTruss {
		t.Errorf("fixture = %+v", p.PatchedFixture)
	}
	// The legacy raw preset still applies, now through semantic attributes.
	NewProgrammerService(c).SetSelection([]int{1})
	if err := NewPresetService(c).ApplyPreset(1, nil); err != nil {
		t.Fatal(err)
	}
	if u := frame(c); u[0] != 0x40 || u[2] != 0xBF {
		t.Errorf("legacy preset pan/tilt = %02x/%02x", u[0], u[2])
	}
	// Saving writes schema 3.
	if err := c.SaveShow(""); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if s, err := showfile.Unmarshal(raw); err != nil || s.SchemaVersion != 3 {
		t.Errorf("saved = %v %v", s, err)
	}
}
