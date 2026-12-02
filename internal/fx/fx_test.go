package fx

import (
	"math"
	"testing"
	"time"

	"lumenos/internal/engine"
	"lumenos/internal/fixture"
	"lumenos/internal/kinematics"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// Five RGBW pars in a row (x = -2 … 2) and two moving heads.
func testRig(t *testing.T) *programmer.Rig {
	t.Helper()
	s := showfile.New("fx")
	for i := 0; i < 5; i++ {
		s.Patch = append(s.Patch, showfile.PatchedFixture{
			ID: i + 1, Name: "Par", DefinitionID: "generic/rgbw", Mode: "4ch", Universe: 1, Address: 1 + i*4,
			// Patch order differs from the spatial order on purpose.
			Position: showfile.Vec3{X: float64((i*3)%5 - 2)},
		})
	}
	s.Patch = append(s.Patch,
		showfile.PatchedFixture{ID: 10, Name: "MH", DefinitionID: "generic/moving-head", Mode: "11ch", Universe: 1, Address: 100,
			Position: showfile.Vec3{X: -1, Y: 4.5, Z: -2}, Rotation: showfile.Vec3{X: 180}},
		showfile.PatchedFixture{ID: 11, Name: "MH", DefinitionID: "generic/moving-head", Mode: "11ch", Universe: 1, Address: 120,
			Position: showfile.Vec3{X: 1, Y: 4.5, Z: -2}, Rotation: showfile.Vec3{X: 180}},
	)
	s.Groups = []showfile.Group{{ID: 1, Name: "Pars", FixtureIDs: []int{1, 2, 3, 4, 5}}, {ID: 2, Name: "Heads", FixtureIDs: []int{10, 11}}}
	return programmer.NewRig(s, fixture.NewLibrary())
}

func collect(in *Instance, beat float64) map[int]programmer.Values {
	out := map[int]programmer.Values{}
	in.Eval(beat, func(id int, _ *programmer.Profile, v *programmer.Values) { out[id] = *v })
	return out
}

func TestWaveforms(t *testing.T) {
	cases := []struct {
		w    showfile.Waveform
		x, y float64
	}{
		{showfile.WaveSine, 0, 0}, {showfile.WaveSine, 0.5, 1}, {showfile.WaveSine, 0.25, 0.5},
		{showfile.WaveSaw, 0.3, 0.3}, {showfile.WaveSquare, 0.4, 1}, {showfile.WaveSquare, 0.6, 0},
		{showfile.WavePulse, 0.1, 1}, {showfile.WavePulse, 0.2, 0}, {showfile.WaveTriangle, 0.5, 1}, {showfile.WaveTriangle, 0.75, 0.5},
	}
	for _, c := range cases {
		if y := Wave(c.w, c.x); math.Abs(y-c.y) > 1e-12 {
			t.Errorf("%s(%g) = %g, want %g", c.w, c.x, y, c.y)
		}
	}
}

func TestDimmerWaveSpatialPhase(t *testing.T) {
	rig := testRig(t)
	in, err := Compile(showfile.EffectSpec{
		Type: showfile.EffectDimmerWave, Fixtures: showfile.FixtureSet{GroupID: 1}, SpeedBeats: 2,
		Waveform: showfile.WaveSaw, PhaseSpread: 1, PhaseMode: showfile.PhaseX, Size: 1,
	}, rig, nil, map[int]programmer.Values{3: {Has: programmer.AttrDimmer, Dimmer: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	// Beat 1 of a 2-beat cycle: phase 0.5 at the leftmost fixture, each
	// metre to the right lags by 1/5 cycle (5 fixtures, 4 m).
	got := collect(in, 1)
	byX := map[float64]int{}
	for _, id := range in.IDs {
		byX[rig.Profiles[id].Position[0]] = id
	}
	want := map[float64]float64{-2: 0.5, -1: 0.3, 0: 0.1, 1: 0.9, 2: 0.7}
	for x, w := range want {
		id := byX[x]
		if id == 3 {
			w *= 0.5 // base level from the programmer
		}
		if v := got[id]; !v.Is(programmer.AttrDimmer) || math.Abs(v.Dimmer-w) > 1e-9 {
			t.Errorf("x=%g (fixture %d): dimmer %g, want %g", x, id, v.Dimmer, w)
		}
	}
	// Size < 1 keeps a floor: sine at phase 0 gives 1 - size.
	in2, _ := Compile(showfile.EffectSpec{Type: showfile.EffectDimmerWave, Fixtures: showfile.FixtureSet{FixtureIDs: []int{1}}, SpeedBeats: 1, Size: 0.25}, rig, nil, nil)
	if v := collect(in2, 0)[1]; math.Abs(v.Dimmer-0.75) > 1e-9 {
		t.Errorf("size floor = %g", v.Dimmer)
	}
}

func TestColorChaseAndStrobe(t *testing.T) {
	rig := testRig(t)
	in, err := Compile(showfile.EffectSpec{
		Type: showfile.EffectColorChase, Fixtures: showfile.FixtureSet{GroupID: 1}, SpeedBeats: 1,
		Colors: []string{"#ff0000", "#0000ff"}, PhaseSpread: 0, Size: 1,
	}, rig, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := collect(in, 0.25)[1]; v.R != 1 || v.B != 0 || !v.Is(programmer.AttrDimmer) {
		t.Errorf("first half = %+v", v)
	}
	if v := collect(in, 0.75)[1]; v.R != 0 || v.B != 1 {
		t.Errorf("second half = %+v", v)
	}
	st, _ := Compile(showfile.EffectSpec{Type: showfile.EffectStrobePulse, Fixtures: showfile.FixtureSet{GroupID: 1}, SpeedBeats: 0.5, Size: 1}, rig, nil, nil)
	if v := collect(st, 0.05)[1]; v.Dimmer != 1 {
		t.Errorf("flash = %g", v.Dimmer)
	}
	if v := collect(st, 0.3)[1]; v.Dimmer != 0 || !v.Is(programmer.AttrDimmer) {
		t.Errorf("dark = %+v", v)
	}
	// Pars can't do pan/tilt effects.
	if _, err := Compile(showfile.EffectSpec{Type: showfile.EffectPanTiltCircle, Fixtures: showfile.FixtureSet{GroupID: 1}, SpeedBeats: 1, Size: 1}, rig, nil, nil); err == nil {
		t.Error("pan/tilt effect on pars accepted")
	}
}

func TestPanTiltCircleAroundTarget(t *testing.T) {
	rig := testRig(t)
	in, err := Compile(showfile.EffectSpec{
		Type: showfile.EffectPanTiltCircle, Fixtures: showfile.FixtureSet{GroupID: 2}, SpeedBeats: 4, Size: 0.5,
		Center: &showfile.Target{POI: 1},
	}, rig, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	center, _ := rig.TargetPoint(&showfile.Target{POI: 1})
	m := rig.Profiles[10].Mount
	cp, ct := kinematics.CalculatePanTilt(m, center)
	// Beat 0: cos = 1 → pan offset +30°, tilt centre.
	v := collect(in, 0)[10]
	if math.Abs(v.Pan-(cp+30.0/540)) > 1e-9 || math.Abs(v.Tilt-ct) > 1e-9 {
		t.Errorf("beat 0 = %g/%g, want %g/%g", v.Pan, v.Tilt, cp+30.0/540, ct)
	}
	// Beat 1 (quarter cycle): tilt +30°.
	v = collect(in, 1)[10]
	if math.Abs(v.Pan-cp) > 1e-9 || math.Abs(v.Tilt-(ct+30.0/270)) > 1e-9 {
		t.Errorf("beat 1 = %g/%g", v.Pan, v.Tilt)
	}
	// Without a centre, the programmer's position is the centre.
	in2, _ := Compile(showfile.EffectSpec{Type: showfile.EffectPanTiltSweep, Fixtures: showfile.FixtureSet{GroupID: 2}, SpeedBeats: 4, Size: 1},
		rig, nil, map[int]programmer.Values{11: {Has: programmer.AttrPanTilt, Pan: 0.4, Tilt: 0.6}})
	v = collect(in2, 1)[11]
	if math.Abs(v.Pan-(0.4+60.0/540)) > 1e-9 || v.Tilt != 0.6 {
		t.Errorf("sweep = %g/%g", v.Pan, v.Tilt)
	}
}

func TestRunnerFollowsTempo(t *testing.T) {
	rig := testRig(t)
	now := time.Unix(0, 0)
	e := engine.New(engine.Options{Universes: 1, Now: func() time.Time { return now }})
	r := NewRunner(120)
	e.Dispatch(engine.AddGenerator{Source: "fx", Generator: r})
	r.SetEffects([]programmer.EffectRun{{
		Spec:       showfile.EffectSpec{Type: showfile.EffectDimmerWave, SpeedBeats: 4, Waveform: showfile.WaveSaw, Size: 1},
		FixtureIDs: []int{1},
	}}, rig)
	e.RenderOnce() // beat 0
	step := func(d time.Duration) byte {
		now = now.Add(d)
		e.RenderOnce()
		u, _ := e.Universe(1)
		return u[3] // white channel of fixture 1 (virtual dimmer → white)
	}
	// 120 BPM: 1 s = 2 beats = half a 4-beat saw.
	if v := step(time.Second); v != engine.To8Bit(0.5) {
		t.Errorf("after 1 s = %d", v)
	}
	r.SetBPM(60) // 1 s = 1 beat more = 3/4
	if v := step(time.Second); v != engine.To8Bit(0.75) {
		t.Errorf("after tempo change = %d", v)
	}
	if b := r.Beat(); math.Abs(b-3) > 1e-9 {
		t.Errorf("beat = %g", b)
	}
	r.SetEffects(nil, rig)
	if v := step(time.Second); v != 0 {
		t.Errorf("after stop = %d", v)
	}
}

func TestTapTempo(t *testing.T) {
	var tp Tapper
	t0 := time.Unix(100, 0)
	if _, ok := tp.Tap(t0); ok {
		t.Error("one tap gave a tempo")
	}
	var bpm float64
	for i := 1; i <= 4; i++ {
		bpm, _ = tp.Tap(t0.Add(time.Duration(i) * 500 * time.Millisecond))
	}
	if bpm != 120 {
		t.Errorf("bpm = %g", bpm)
	}
	// After a long pause a new sequence starts.
	if _, ok := tp.Tap(t0.Add(10 * time.Second)); ok {
		t.Error("tap after pause continued the old sequence")
	}
	if bpm, _ = tp.Tap(t0.Add(10*time.Second + 400*time.Millisecond)); bpm != 150 {
		t.Errorf("new sequence = %g", bpm)
	}
}
