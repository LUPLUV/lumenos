package timeline

import (
	"math"
	"sync"
	"testing"
	"time"

	"lumenos/internal/engine"
	"lumenos/internal/fixture"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// Fixture 1: dimmer at channel 1. Fixture 2: RGBW (no dimmer) at 10–13.
// Fixture 3: moving head at 20.
func testShow() *showfile.Show {
	s := showfile.New("t")
	s.Patch = []showfile.PatchedFixture{
		{ID: 1, Name: "Dim", DefinitionID: "generic/dimmer", Mode: "1ch", Universe: 1, Address: 1},
		{ID: 2, Name: "Par", DefinitionID: "generic/rgbw", Mode: "4ch", Universe: 1, Address: 10},
		{ID: 3, Name: "MH", DefinitionID: "generic/moving-head", Mode: "11ch", Universe: 1, Address: 20,
			Position: showfile.Vec3{Y: 4, Z: -2}, Rotation: showfile.Vec3{X: 180}},
	}
	s.Groups = []showfile.Group{{ID: 1, Name: "All", FixtureIDs: []int{1, 2, 3}, Tags: []string{"front"}}}
	s.Presets = []showfile.Preset{
		{ID: 1, Name: "Red", Type: showfile.PresetColor, Look: &showfile.Look{Color: showfile.S("#ff0000")}},
		{ID: 2, Name: "Scene", Type: showfile.PresetAll, Fixtures: []showfile.FixtureLook{
			{FixtureID: 1, Look: showfile.Look{Dimmer: showfile.F(1)}},
		}, Values: []showfile.PresetValue{{FixtureID: 3, Attribute: "Pan", Value: 0.25}, {FixtureID: 3, Attribute: "Gobo Rotation", Value: 0.6}}},
	}
	tl := showfile.NewTimeline(1, "Song")
	tl.DurationMs = 8000
	tl.Tracks[0].Clips = []showfile.Clip{
		// 0–4 s: scene, fade in 1 s.
		{ID: 1, StartMs: 0, DurationMs: 4000, FadeInMs: 1000, PresetID: 2},
		// 2–6 s: red with full intensity on the par, fading in over 2 s.
		{ID: 2, StartMs: 2000, DurationMs: 4000, FadeInMs: 2000, PresetID: 1, Look: &showfile.Look{Dimmer: showfile.F(1)}, Fixtures: showfile.FixtureSet{FixtureIDs: []int{2}}},
	}
	tl.Tracks[2].Clips = []showfile.Clip{
		// 6–8 s: master to black, fading out over the whole clip.
		{ID: 3, StartMs: 6000, DurationMs: 2000, FadeInMs: 2000, Level: showfile.F(0)},
	}
	s.Timelines = []showfile.Timeline{tl}
	return s
}

func eval(c *Compiled, pos float64) map[int]float64 {
	out := map[int]float64{}
	c.Eval(pos, NewFrame(), func(a engine.Address, v float64) { out[a.Channel] = v })
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCompileAndEvalCues(t *testing.T) {
	s := testShow()
	rig := programmer.NewRig(s, fixture.NewLibrary())
	c := Compile(&s.Timelines[0], s.Presets, rig)
	if len(c.Problems) != 0 {
		t.Fatalf("problems: %v", c.Problems)
	}
	// Half-way through the scene fade-in: dimmer at 0.5 (from black).
	if v := eval(c, 500); !near(v[1], 0.5) {
		t.Errorf("500 ms: dimmer %g", v[1])
	}
	// Lifted legacy pan snaps (nothing to fade from); unliftable raw channels pass through.
	if v := eval(c, 500); !near(v[20], 0.25) || !near(v[29], 0.6) {
		t.Errorf("500 ms: pan %g, gobo rot %g", v[20], v[29])
	}
	// 3 s: red cue half faded in on the par (no dimmer channel → red channel = 0.5).
	if v := eval(c, 3000); !near(v[10], 0.5) || !near(v[13], 0) || !near(v[1], 1) {
		t.Errorf("3 s: %v", v)
	}
	// 5 s: scene ended, red full.
	v := eval(c, 5000)
	if !near(v[10], 1) {
		t.Errorf("5 s: red %g", v[10])
	}
	if _, ok := v[1]; ok {
		t.Errorf("5 s: dimmer still driven (%g)", v[1])
	}
	// 7 s: master half way down; nothing else is running → no output at all.
	if v := eval(c, 7000); len(v) != 0 {
		t.Errorf("7 s: %v", v)
	}
}

func TestMasterScalesIntensity(t *testing.T) {
	s := testShow()
	tl := &s.Timelines[0]
	tl.Tracks[0].Clips[1].DurationMs = 6000 // red until 8 s
	rig := programmer.NewRig(s, fixture.NewLibrary())
	c := Compile(tl, s.Presets, rig)
	if v := eval(c, 7000); !near(v[10], 0.5) {
		t.Errorf("master 50%%: red %g", v[10])
	}
}

func TestFXClipIsBeatSynced(t *testing.T) {
	s := testShow()
	tl := &s.Timelines[0]
	tl.BPM = 60 // 1 beat = 1 s
	tl.Tracks[1].Clips = []showfile.Clip{{ID: 10, StartMs: 0, DurationMs: 8000, Effect: &showfile.EffectSpec{
		Type: showfile.EffectDimmerWave, Fixtures: showfile.FixtureSet{FixtureIDs: []int{1}}, SpeedBeats: 4, Waveform: showfile.WaveSaw, Size: 1,
	}}}
	tl.Tracks[2].Clips = nil
	rig := programmer.NewRig(s, fixture.NewLibrary())
	c := Compile(tl, s.Presets, rig)
	// The fx track lies over the cue track: the saw replaces the scene's dimmer.
	if v := eval(c, 3000); !near(v[1], 0.75) {
		t.Errorf("3 s = beat 3 of a 4-beat saw: %g", v[1])
	}
	// A clip that can't run is reported, not fatal.
	tl.Tracks[1].Clips[0].Effect.Type = showfile.EffectPanTiltCircle
	tl.Tracks[1].Clips[0].Effect.Fixtures = showfile.FixtureSet{FixtureIDs: []int{1}}
	if c := Compile(tl, s.Presets, rig); len(c.Problems) != 1 {
		t.Errorf("problems = %v", c.Problems)
	}
}

func TestPlayerTransport(t *testing.T) {
	s := testShow()
	rig := programmer.NewRig(s, fixture.NewLibrary())
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	e := engine.New(engine.Options{Universes: 1, Now: clock})
	p := NewPlayer(clock)
	e.Dispatch(engine.AddGenerator{Source: "timeline", Generator: p})

	var mu sync.Mutex
	var last Transport
	p.OnChange(func(st Transport) { mu.Lock(); last = st; mu.Unlock() })
	p.Load([]*Compiled{Compile(&s.Timelines[0], s.Presets, rig)})

	dim := func() byte {
		e.RenderOnce()
		u, _ := e.Universe(1)
		return u[0]
	}
	if dim() != 0 {
		t.Fatal("output before play")
	}
	if _, err := p.Play(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(500 * time.Millisecond)
	if v := dim(); v != engine.To8Bit(0.5) {
		t.Errorf("playing 500 ms: %d", v)
	}
	st, _ := p.Pause()
	if st.Playing || !st.Active || !near(st.PositionMs, 500) {
		t.Errorf("pause = %+v", st)
	}
	now = now.Add(10 * time.Second) // paused: holds
	if v := dim(); v != engine.To8Bit(0.5) {
		t.Errorf("paused: %d", v)
	}
	// Scrubbing previews.
	if _, err := p.Seek(2000); err != nil {
		t.Fatal(err)
	}
	if v := dim(); v != 255 {
		t.Errorf("seek 2 s: %d", v)
	}
	// Tempo change keeps the beat position.
	p.ScaleTime(0.5)
	if st := p.Status(); !near(st.PositionMs, 1000) {
		t.Errorf("scaled = %+v", st)
	}
	// Play to the end: playback stops and output is released.
	_, _ = p.Play()
	now = now.Add(20 * time.Second)
	if v := dim(); v != 0 {
		t.Errorf("after end: %d", v)
	}
	if st := p.Status(); st.Playing || st.Active || st.PositionMs != 0 {
		t.Errorf("after end = %+v", st)
	}
	time.Sleep(20 * time.Millisecond) // end notification runs in a goroutine
	mu.Lock()
	if last.Playing || last.Active {
		t.Errorf("end not notified: %+v", last)
	}
	mu.Unlock()

	// Looping wraps around.
	s.Timelines[0].Loop = true
	p.Load([]*Compiled{Compile(&s.Timelines[0], s.Presets, rig)})
	_, _ = p.Play()
	now = now.Add(8500 * time.Millisecond)
	if v := dim(); v != engine.To8Bit(0.5) {
		t.Errorf("loop: %d", v)
	}
	_, _ = p.Stop()
	if v := dim(); v != 0 {
		t.Errorf("stop: %d", v)
	}
	if _, err := p.Select(99); err == nil {
		t.Error("unknown timeline selected")
	}
}
