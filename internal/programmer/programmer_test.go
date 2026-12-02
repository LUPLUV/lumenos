package programmer

import (
	"math"
	"testing"

	"lumenos/internal/engine"
	"lumenos/internal/fixture"
	"lumenos/internal/kinematics"
	"lumenos/internal/showfile"
)

func testLibrary(t *testing.T) *fixture.Library {
	t.Helper()
	lib := fixture.NewLibrary()
	ch := func(name string, typ fixture.ChannelType, off int, caps ...fixture.Capability) fixture.Channel {
		return fixture.Channel{Name: name, Type: typ, Resolution: fixture.Bit8, Offset: off, Capabilities: caps}
	}
	for _, d := range []*fixture.FixtureDefinition{
		{ID: "t/cmy", Manufacturer: "T", Name: "CMY", Modes: []fixture.Mode{{Name: "m", Footprint: 4, Channels: []fixture.Channel{
			ch("Dimmer", fixture.TypeDimmer, 0), ch("C", fixture.TypeCyan, 1), ch("M", fixture.TypeMagenta, 2), ch("Y", fixture.TypeYellow, 3),
		}}}},
		{ID: "t/wheel", Manufacturer: "T", Name: "Wheel", Modes: []fixture.Mode{{Name: "m", Footprint: 3, Channels: []fixture.Channel{
			ch("Dimmer", fixture.TypeDimmer, 0),
			ch("Color", fixture.TypeColorWheel, 1,
				fixture.Capability{From: 0, To: 9, Description: "Open"},
				fixture.Capability{From: 10, To: 19, Description: "Red"},
				fixture.Capability{From: 20, To: 29, Description: "Deep Blue"}),
			ch("Shutter", fixture.TypeShutter, 2,
				fixture.Capability{From: 0, To: 9, Description: "Closed"},
				fixture.Capability{From: 10, To: 199, Description: "Strobe slow-fast"},
				fixture.Capability{From: 200, To: 255, Description: "Open"}),
		}}}},
	} {
		if err := lib.Add(d); err != nil {
			t.Fatal(err)
		}
	}
	return lib
}

func testShow() *showfile.Show {
	s := showfile.New("t")
	s.Patch = []showfile.PatchedFixture{
		{ID: 1, Name: "RGBW", DefinitionID: "generic/rgbw", Mode: "4ch", Universe: 1, Address: 1},
		{ID: 2, Name: "MH", DefinitionID: "generic/moving-head", Mode: "11ch", Universe: 1, Address: 10,
			Position: showfile.Vec3{X: -2, Y: 4.5, Z: -1}, Rotation: showfile.Vec3{X: 180}},
		{ID: 3, Name: "Dim", DefinitionID: "generic/dimmer", Mode: "1ch", Universe: 1, Address: 30},
		{ID: 4, Name: "CMY", DefinitionID: "t/cmy", Mode: "m", Universe: 1, Address: 40},
		{ID: 5, Name: "Wheel", DefinitionID: "t/wheel", Mode: "m", Universe: 1, Address: 50},
		{ID: 6, Name: "RGBW 2", DefinitionID: "generic/rgbw", Mode: "4ch", Universe: 1, Address: 60, Position: showfile.Vec3{X: 3}},
	}
	s.Groups = []showfile.Group{
		{ID: 1, Name: "Pars", FixtureIDs: []int{6, 1}, Tags: []string{"wash", "front"}},
		{ID: 2, Name: "Heads", FixtureIDs: []int{2}, Tags: []string{"spot", "front"}},
	}
	return s
}

func encode(p *Profile, v Values) map[int]float64 {
	out := map[int]float64{}
	p.Encode(&v, func(a engine.Address, x float64) { out[a.Channel] = x })
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestEncodeColourSystems(t *testing.T) {
	rig := NewRig(testShow(), testLibrary(t))
	red := Values{Has: AttrColor | AttrDimmer, R: 1, G: 0.5, B: 0.5, Dimmer: 0.5}

	// RGBW without dimmer: white extraction, intensity in the colour channels.
	got := encode(rig.Profiles[1], red)
	if !near(got[1], 0.25) || !near(got[2], 0) || !near(got[3], 0) || !near(got[4], 0.25) {
		t.Errorf("rgbw = %v", got)
	}
	// Dimmer only on a virtual-dimmer fixture → white at that level.
	got = encode(rig.Profiles[1], Values{Has: AttrDimmer, Dimmer: 0.4})
	if !near(got[4], 0.4) || !near(got[1], 0) {
		t.Errorf("rgbw dimmer-only = %v", got)
	}
	// CMY: subtractive, dimmer separate.
	got = encode(rig.Profiles[4], red)
	if !near(got[40], 0.5) || !near(got[41], 0) || !near(got[42], 0.5) || !near(got[43], 0.5) {
		t.Errorf("cmy = %v", got)
	}
	// Colour wheel: nearest slot; shutter open / strobe from capabilities.
	got = encode(rig.Profiles[5], Values{Has: AttrColor | AttrStrobe, R: 0.1, G: 0.2, B: 0.9, Strobe: 0.5})
	if !near(got[51], 24.5/255) {
		t.Errorf("wheel = %v, want deep blue", got[51])
	}
	if !near(got[52], 104.5/255) {
		t.Errorf("shutter strobe 50%% = %v", got[52]*255)
	}
	got = encode(rig.Profiles[5], Values{Has: AttrStrobe, Strobe: 0})
	if !near(got[52], 227.5/255) {
		t.Errorf("shutter open = %v", got[52]*255)
	}
	// A moving head's built-in strobe capability.
	got = encode(rig.Profiles[2], Values{Has: AttrStrobe, Strobe: 1})
	if !near(got[16], 247.0/255) {
		t.Errorf("mh strobe fast = %v", got[16]*255)
	}
	// Caps for the AI context.
	if c := rig.Profiles[1].Caps(); len(c) != 2 || c[0] != "dimmer:virtual" || c[1] != "color:rgbw" {
		t.Errorf("caps = %v", c)
	}
	if k := rig.Profiles[2].Kind; k != KindMovingHead {
		t.Errorf("kind = %s", k)
	}
	// CCT is warm at 3200 K.
	r, g, b := CCTToRGB(3200)
	if r != 1 || g < 0.6 || g > 0.85 || b > g {
		t.Errorf("3200K = %g %g %g", r, g, b)
	}
}

func TestRigResolve(t *testing.T) {
	rig := NewRig(testShow(), testLibrary(t))
	if got := rig.Resolve(showfile.FixtureSet{GroupID: 1}); len(got) != 2 || got[0] != 6 || got[1] != 1 {
		t.Errorf("group order = %v", got)
	}
	if got := rig.Resolve(showfile.FixtureSet{Tag: "Front"}); len(got) != 3 || got[2] != 2 {
		t.Errorf("tag = %v", got)
	}
	if got := rig.Resolve(showfile.FixtureSet{}); len(got) != 6 {
		t.Errorf("all = %v", got)
	}
	if got := rig.Resolve(showfile.FixtureSet{FixtureIDs: []int{3, 99, 3}}); len(got) != 1 {
		t.Errorf("explicit = %v", got)
	}
}

func newTestProgrammer(t *testing.T) (*Programmer, *engine.Engine) {
	e := engine.New(engine.Options{Universes: 1})
	p := New("programmer", func(c engine.Command) { e.Dispatch(c) })
	p.SetRig(NewRig(testShow(), testLibrary(t)))
	return p, e
}

func out(e *engine.Engine, ch int) byte {
	e.RenderOnce()
	u, _ := e.Universe(1)
	return u[ch-1]
}

func TestProgrammerLooksAndRelease(t *testing.T) {
	p, e := newTestProgrammer(t)
	changes := 0
	p.OnChange(func() { changes++ })

	if err := p.SetLook([]int{1, 3}, showfile.Look{Dimmer: showfile.F(1), Color: showfile.S("#ff0000")}); err != nil {
		t.Fatal(err)
	}
	if out(e, 1) != 255 || out(e, 4) != 0 || out(e, 30) != 255 {
		t.Errorf("red look: r=%d w=%d dim=%d", out(e, 1), out(e, 4), out(e, 30))
	}
	// Merging keeps the colour, changes the level.
	_ = p.SetLook([]int{1}, showfile.Look{Dimmer: showfile.F(0.5)})
	if v := out(e, 1); v != 128 {
		t.Errorf("half red = %d", v)
	}
	// Raw channels override and are recorded for scenes only.
	p.SetRaw([]int{1}, "white", 0.2)
	if v := out(e, 4); v != engine.To8Bit(0.2) {
		t.Errorf("raw white = %d", v)
	}
	looks, raw := p.Record(nil, showfile.PresetAll)
	if len(looks) != 2 || len(raw) != 1 || raw[0].Attribute != "White" {
		t.Errorf("record all = %+v / %+v", looks, raw)
	}
	looks, raw = p.Record(nil, showfile.PresetColor)
	if len(looks) != 1 || len(raw) != 0 || looks[0].Look.Dimmer != nil { // the dimmer can't do colour
		t.Errorf("record colour = %+v / %+v", looks, raw)
	}
	if st := p.State(); len(st.Fixtures) != 2 || st.Fixtures[0].Raw["White"] != 0.2 {
		t.Errorf("state = %+v", st)
	}

	p.Release([]int{1})
	if out(e, 1) != 0 || out(e, 30) != 255 {
		t.Errorf("after release: r=%d dim=%d", out(e, 1), out(e, 30))
	}
	p.Release(nil)
	if out(e, 30) != 0 {
		t.Error("clear did not release everything")
	}
	if changes == 0 {
		t.Error("no change notifications")
	}
	if err := p.SetLook([]int{1}, showfile.Look{Color: showfile.S("red")}); err == nil {
		t.Error("invalid colour accepted")
	}
}

func TestProgrammerAimAtPOI(t *testing.T) {
	p, e := newTestProgrammer(t)
	if err := p.AimAt([]int{2, 1}, showfile.Target{POI: 1}); err != nil {
		t.Fatal(err)
	}
	prof := p.Rig().Profiles[2]
	want, _ := p.Rig().TargetPoint(&showfile.Target{POI: 1})
	pan, tilt := kinematics.CalculatePanTilt(prof.Mount, want)
	if got := out(e, 10); got != engine.To8Bit(pan) {
		t.Errorf("pan = %d, want %d", got, engine.To8Bit(pan))
	}
	if got := out(e, 12); got != engine.To8Bit(tilt) {
		t.Errorf("tilt = %d, want %d", got, engine.To8Bit(tilt))
	}
	// The look keeps the target (not raw pan/tilt): moving the fixture
	// re-aims. The RGBW par can't move, so it stays out of the programmer.
	if st := p.State(); len(st.Fixtures) != 1 || st.Fixtures[0].Look.Target == nil || st.Fixtures[0].FixtureID != 2 {
		t.Errorf("state = %+v", st.Fixtures)
	}
	if err := p.AimAt([]int{2}, showfile.Target{POI: 99}); err == nil {
		t.Error("unknown POI accepted")
	}
}

func TestLiveEffectTakesAndRestores(t *testing.T) {
	p, _ := newTestProgrammer(t)
	var runs []EffectRun
	p.OnEffects(func(r []EffectRun) { runs = r })
	_ = p.SetLook([]int{1, 6}, showfile.Look{Dimmer: showfile.F(0.6), Color: showfile.S("#0000ff")})

	id, err := p.StartEffect(showfile.EffectSpec{Type: showfile.EffectDimmerWave, Fixtures: showfile.FixtureSet{GroupID: 1}, SpeedBeats: 1, Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].FixtureIDs[0] != 6 || !near(runs[0].Base[1].Dimmer, 0.6) {
		t.Fatalf("runs = %+v", runs)
	}
	st := p.State()
	if st.Fixtures[0].Look.Dimmer != nil || st.Fixtures[0].Look.Color == nil {
		t.Errorf("dimmer not taken over: %+v", st.Fixtures[0].Look)
	}
	// Moving the dimmer while the wave runs scales the wave.
	_ = p.SetLook([]int{1}, showfile.Look{Dimmer: showfile.F(0.3)})
	if !near(runs[0].Base[1].Dimmer, 0.3) {
		t.Errorf("base after fader = %+v", runs[0].Base[1])
	}
	p.StopEffect(id)
	if len(runs) != 0 {
		t.Errorf("runs after stop = %+v", runs)
	}
	st = p.State()
	if st.Fixtures[0].Look.Dimmer == nil || *st.Fixtures[0].Look.Dimmer != 0.3 {
		t.Errorf("dimmer not restored: %+v", st.Fixtures[0].Look)
	}
	if _, err := p.StartEffect(showfile.EffectSpec{Type: showfile.EffectDimmerWave, Fixtures: showfile.FixtureSet{GroupID: 42}, SpeedBeats: 1}); err == nil {
		t.Error("effect without fixtures accepted")
	}
}

func TestApplyPresets(t *testing.T) {
	p, e := newTestProgrammer(t)
	generic := &showfile.Preset{ID: 1, Type: showfile.PresetColor, Look: &showfile.Look{Color: showfile.S("#00ff00")}}
	if err := p.ApplyPreset(generic, nil); err == nil {
		t.Error("generic preset without fixtures accepted")
	}
	if err := p.ApplyPreset(generic, []int{1}); err != nil {
		t.Fatal(err)
	}
	if out(e, 2) != 255 {
		t.Errorf("green = %d", out(e, 2))
	}
	// Legacy v1/v2 preset: raw pan + tilt are lifted together.
	legacy := &showfile.Preset{ID: 2, Type: showfile.PresetPosition, Values: []showfile.PresetValue{
		{FixtureID: 2, Attribute: "Pan", Value: 0.25},
		{FixtureID: 2, Attribute: "Tilt", Value: 0.75},
		{FixtureID: 2, Attribute: "Gobo", Value: 0.1},
		{FixtureID: 2, Attribute: "Gobo Rotation", Value: 0.4},
	}}
	if err := p.ApplyPreset(legacy, nil); err != nil {
		t.Fatal(err)
	}
	if out(e, 10) != engine.To8Bit(0.25) || out(e, 12) != engine.To8Bit(0.75) || out(e, 19) != engine.To8Bit(0.4) {
		t.Errorf("legacy: pan=%d tilt=%d grot=%d", out(e, 10), out(e, 12), out(e, 19))
	}
	st := p.State()
	l := st.Fixtures[1].Look
	if l.Pan == nil || l.Tilt == nil || *l.Pan != 0.25 || *l.Tilt != 0.75 || l.Gobo == nil {
		t.Errorf("legacy look = %+v", l)
	}
	if st.Fixtures[1].Raw["Gobo Rotation"] != 0.4 {
		t.Errorf("unlifted raw = %+v", st.Fixtures[1].Raw)
	}
}

func TestSelectionDropsUnknown(t *testing.T) {
	p, _ := newTestProgrammer(t)
	var got []int
	p.OnSelection(func(ids []int) { got = ids })
	p.SetSelection([]int{3, 99, 1, 3})
	if len(got) != 2 || got[0] != 3 || got[1] != 1 {
		t.Errorf("selection = %v", got)
	}
}

func TestExplicitWheelColorAndShutterKind(t *testing.T) {
	def := &fixture.FixtureDefinition{
		ID: "test/wheel-shutter", Manufacturer: "Test", Name: "WheelShutter", Source: fixture.SourceUser,
		Modes: []fixture.Mode{{
			Name: "2ch", Footprint: 2,
			Channels: []fixture.Channel{
				{
					Name: "CW", Type: fixture.TypeColorWheel, Resolution: fixture.Bit8, Offset: 0,
					Capabilities: []fixture.Capability{
						{From: 0, To: 50, Description: "Slot 1", Color: "#00ff00"},
						{From: 51, To: 100, Description: "Slot 2", Color: "#ff8000"},
					},
				},
				{
					Name: "Sh", Type: fixture.TypeShutter, Resolution: fixture.Bit8, Offset: 1,
					Capabilities: []fixture.Capability{
						{From: 0, To: 20, Description: "Mode A", ShutterKind: "closed"},
						{From: 21, To: 40, Description: "Mode B", ShutterKind: "open"},
						{From: 41, To: 240, Description: "Mode C", ShutterKind: "strobe"},
					},
				},
			},
		}},
	}
	prof := NewProfile(showfile.PatchedFixture{ID: 1, Universe: 1, Address: 1}, def, def.Modes[0])
	if !prof.Supports(AttrColor) || !prof.Supports(AttrStrobe) {
		t.Fatalf("expected color and strobe support, caps=%v", prof.Caps())
	}

	// Orange (#ff7700) should pick Slot 2 (midpoint ~75.5/255 ≈ 0.296) despite generic label "Slot 2".
	vals := Values{Has: AttrColor | AttrStrobe, R: 1, G: 0.47, B: 0, Strobe: 0}
	got := map[int]float64{}
	prof.Encode(&vals, func(a engine.Address, v float64) { got[a.Channel] = v })
	if dmx := engine.To8Bit(got[1]); dmx < 51 || dmx > 100 {
		t.Errorf("wheel DMX = %d, want 51..100 (Slot 2)", dmx)
	}
	// Strobe=0 should select Mode B (open: 21..40 -> midpoint ~30).
	if dmx := engine.To8Bit(got[2]); dmx < 21 || dmx > 40 {
		t.Errorf("shutter open DMX = %d, want 21..40 (Mode B)", dmx)
	}
	// Strobe=0.5 should select Mode C (strobe: 41..240 -> ~140).
	vals.Strobe = 0.5
	prof.Encode(&vals, func(a engine.Address, v float64) { got[a.Channel] = v })
	if dmx := engine.To8Bit(got[2]); dmx < 130 || dmx > 150 {
		t.Errorf("shutter strobe DMX = %d, want ~140 (Mode C)", dmx)
	}
}

func TestMultiCellWholeAndPerCellColor(t *testing.T) {
	lib := fixture.NewLibrary()
	brick := &fixture.FixtureDefinition{
		ID: "stairville/xbrick", Manufacturer: "Stairville", Name: "xBrick", Source: fixture.SourceUser,
		Modes: []fixture.Mode{{
			Name: "18ch", Footprint: 18, Matrix: &fixture.MatrixLayout{Cols: 4, Rows: 1},
			Channels: []fixture.Channel{
				{Name: "Red 1", Type: fixture.TypeRed, Resolution: fixture.Bit8, Offset: 0, Cell: 1},
				{Name: "Green 1", Type: fixture.TypeGreen, Resolution: fixture.Bit8, Offset: 1, Cell: 1},
				{Name: "Blue 1", Type: fixture.TypeBlue, Resolution: fixture.Bit8, Offset: 2, Cell: 1},
				{Name: "White 1", Type: fixture.TypeWhite, Resolution: fixture.Bit8, Offset: 3, Cell: 1},
				{Name: "Red 2", Type: fixture.TypeRed, Resolution: fixture.Bit8, Offset: 4, Cell: 2},
				{Name: "Green 2", Type: fixture.TypeGreen, Resolution: fixture.Bit8, Offset: 5, Cell: 2},
				{Name: "Blue 2", Type: fixture.TypeBlue, Resolution: fixture.Bit8, Offset: 6, Cell: 2},
				{Name: "White 2", Type: fixture.TypeWhite, Resolution: fixture.Bit8, Offset: 7, Cell: 2},
				{Name: "Red 3", Type: fixture.TypeRed, Resolution: fixture.Bit8, Offset: 8, Cell: 3},
				{Name: "Green 3", Type: fixture.TypeGreen, Resolution: fixture.Bit8, Offset: 9, Cell: 3},
				{Name: "Blue 3", Type: fixture.TypeBlue, Resolution: fixture.Bit8, Offset: 10, Cell: 3},
				{Name: "White 3", Type: fixture.TypeWhite, Resolution: fixture.Bit8, Offset: 11, Cell: 3},
				{Name: "Red 4", Type: fixture.TypeRed, Resolution: fixture.Bit8, Offset: 12, Cell: 4},
				{Name: "Green 4", Type: fixture.TypeGreen, Resolution: fixture.Bit8, Offset: 13, Cell: 4},
				{Name: "Blue 4", Type: fixture.TypeBlue, Resolution: fixture.Bit8, Offset: 14, Cell: 4},
				{Name: "White 4", Type: fixture.TypeWhite, Resolution: fixture.Bit8, Offset: 15, Cell: 4},
				{Name: "Dimmer", Type: fixture.TypeDimmer, Resolution: fixture.Bit8, Offset: 16, Cell: 0},
				{Name: "Strobe", Type: fixture.TypeStrobe, Resolution: fixture.Bit8, Offset: 17, Cell: 0},
			},
		}},
	}
	if err := lib.Add(brick); err != nil {
		t.Fatal(err)
	}
	s := showfile.New("BrickTest")
	s.Patch = []showfile.PatchedFixture{{ID: 1, Name: "Brick 1", DefinitionID: brick.ID, Mode: "18ch", Universe: 1, Address: 1}}
	eng := engine.New(engine.Options{Universes: 1})
	p := New("prog", func(c engine.Command) { eng.Dispatch(c) })
	p.SetRig(NewRig(s, lib))

	// Whole-fixture color lights ALL 4 cells + master dimmer.
	if err := p.SetLook([]int{1}, showfile.Look{Dimmer: showfile.F(1), Color: showfile.S("#ff0000")}); err != nil {
		t.Fatal(err)
	}
	if out(eng, 1) != 255 || out(eng, 5) != 255 || out(eng, 9) != 255 || out(eng, 13) != 255 || out(eng, 17) != 255 {
		t.Fatalf("whole-fixture red did not light all 4 cells: r1=%d r2=%d r3=%d r4=%d dim=%d",
			out(eng, 1), out(eng, 5), out(eng, 9), out(eng, 13), out(eng, 17))
	}

	// Setting cell 2 to blue overrides only cell 2 while cell 1 stays red.
	if err := p.SetCellColor([]int{1}, []int{2}, "#0000ff"); err != nil {
		t.Fatal(err)
	}
	if out(eng, 1) != 255 || out(eng, 5) != 0 || out(eng, 7) != 255 {
		t.Fatalf("per-cell blue failed: r1=%d r2=%d b2=%d", out(eng, 1), out(eng, 5), out(eng, 7))
	}

	// Whole-fixture green clears per-cell overrides and sets all 4 cells green.
	if err := p.SetLook([]int{1}, showfile.Look{Color: showfile.S("#00ff00")}); err != nil {
		t.Fatal(err)
	}
	if out(eng, 2) != 255 || out(eng, 6) != 255 || out(eng, 7) != 0 {
		t.Fatalf("whole-fixture green did not clear cell 2 override: g1=%d g2=%d b2=%d", out(eng, 2), out(eng, 6), out(eng, 7))
	}
}
