package showfile

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"lumenos/internal/fixture"
	"lumenos/internal/output"
)

func sampleShow() *Show {
	s := New("Concert")
	s.Patch = []PatchedFixture{
		{ID: 1, Name: "Spot 1", DefinitionID: "generic/moving-head", Mode: "11ch", Universe: 1, Address: 1,
			Position: Vec3{X: -2, Y: 4.2, Z: -1}, Rotation: Vec3{X: 180, Y: 45}, RiggingType: RiggingTruss},
		{ID: 2, Name: "Wash 1", DefinitionID: "generic/rgbw", Mode: "4ch", Universe: 2, Address: 101,
			Position: Vec3{X: 1.5, Z: -0.5}, Rotation: Vec3{X: -30}, RiggingType: RiggingFloor},
	}
	s.Outputs = []output.OutputConfig{
		{ID: "artnet-1", Name: "Art-Net", Type: output.DriverArtNet, Enabled: true, ArtNet: &output.ArtNetConfig{
			TargetIP:  "2.255.255.255",
			Universes: []output.ArtNetUniverseMap{{Universe: 1, Net: 0, SubNet: 0, Uni: 0}},
		}},
		{ID: "usb-1", Name: "Enttec", Type: output.DriverEnttec, Enabled: false, Enttec: &output.EnttecConfig{Port: "/dev/ttyUSB0", Universe: 2}},
	}
	s.Groups = []Group{{ID: 1, Name: "All", FixtureIDs: []int{2, 1}, Tags: []string{"wash", "front"}, Color: "#ffb020"}}
	s.Presets = []Preset{
		{ID: 1, Name: "Center", Type: PresetPosition, Fixtures: []FixtureLook{}, Values: []PresetValue{
			{FixtureID: 1, Attribute: "Pan", Value: 0.5},
			{FixtureID: 1, Attribute: "Tilt", Value: 0.5},
		}},
		{ID: 2, Name: "Red", Type: PresetColor, Look: &Look{Color: S("#ff0000")}, Fixtures: []FixtureLook{}, Values: []PresetValue{}},
		{ID: 3, Name: "Scene", Type: PresetAll, Values: []PresetValue{}, Fixtures: []FixtureLook{
			{FixtureID: 1, Look: Look{Dimmer: F(1), Target: &Target{POI: 1}}},
		}},
	}
	tl := NewTimeline(1, "Song")
	tl.Sections = []Section{{Name: "Intro", StartMs: 0, DurationMs: 8000}}
	tl.Tracks[0].Clips = []Clip{{ID: 1, StartMs: 0, DurationMs: 4000, FadeInMs: 500, PresetID: 2, Fixtures: FixtureSet{GroupID: 1}}}
	tl.Tracks[1].Clips = []Clip{{ID: 2, StartMs: 2000, DurationMs: 4000, BeatAligned: true, Effect: &EffectSpec{
		Type: EffectDimmerWave, SpeedBeats: 1, Waveform: WaveSine, PhaseSpread: 1, PhaseMode: PhaseX, Size: 1,
	}}}
	tl.Tracks[2].Clips = []Clip{{ID: 3, StartMs: 6000, DurationMs: 1000, FadeInMs: 1000, Level: F(0)}}
	s.Timelines = []Timeline{tl}
	s.Fixtures = []fixture.FixtureDefinition{}
	return s
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "concert"+Extension)
	orig := sampleShow()
	if err := Save(path, orig); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(orig, loaded) {
		a, _ := json.MarshalIndent(orig, "", " ")
		b, _ := json.MarshalIndent(loaded, "", " ")
		t.Errorf("round trip mismatch:\n%s\n---\n%s", a, b)
	}

	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"schemaVersion": 3`) {
		t.Error("file does not contain schemaVersion 3")
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("temporary file left behind")
	}
}

func TestSaveIsAtomicReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "show"+Extension)
	if err := Save(path, sampleShow()); err != nil {
		t.Fatal(err)
	}
	// A stale .tmp from a previous crash must not break saving.
	if err := os.WriteFile(path+".tmp", []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := sampleShow()
	s.Name = "Second"
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Name != "Second" {
		t.Errorf("name = %q", loaded.Name)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("directory contains %d entries, want 1", len(entries))
	}

	// Saving into a non-existent directory fails and leaves no trace.
	if err := Save(filepath.Join(dir, "missing", "x.lshow"), s); err == nil {
		t.Error("expected error for missing directory")
	}
}

func TestLoadRejectsBadVersions(t *testing.T) {
	cases := map[string]string{
		"missing version": `{"name":"x"}`,
		"future version":  `{"schemaVersion": 99}`,
		"zero version":    `{"schemaVersion": 0}`,
		"invalid json":    `{`,
		"duplicate ids":   `{"schemaVersion":1,"patch":[{"id":1,"universe":1,"address":1},{"id":1,"universe":1,"address":5}]}`,
		"bad address":     `{"schemaVersion":1,"patch":[{"id":1,"universe":1,"address":600}]}`,
		"bad rigging":     `{"schemaVersion":2,"patch":[{"id":1,"universe":1,"address":1,"riggingType":"crane"}]}`,
		"tiny stage":      `{"schemaVersion":2,"stage":{"width":0.2,"depth":6,"height":5}}`,
		"bad haze":        `{"schemaVersion":2,"stage":{"width":10,"depth":6,"height":5,"haze":3}}`,
		"bad bpm":         `{"schemaVersion":3,"bpm":5}`,
		"bad group color": `{"schemaVersion":3,"groups":[{"id":1,"name":"a","color":"red"}]}`,
		"bad look":        `{"schemaVersion":3,"presets":[{"id":1,"name":"a","type":"color","look":{"color":"#12"}}]}`,
		"dimmer range":    `{"schemaVersion":3,"presets":[{"id":1,"name":"a","type":"intensity","look":{"dimmer":2}}]}`,
		"double target":   `{"schemaVersion":3,"presets":[{"id":1,"name":"a","type":"position","look":{"target":{"poi":1,"point":{"x":0,"y":0,"z":0}}}}]}`,
		"duplicate poi":   `{"schemaVersion":3,"stage":{"width":10,"depth":6,"height":5,"pois":[{"id":1,"name":"a"},{"id":1,"name":"b"}]}}`,
		"clip bad preset": `{"schemaVersion":3,"timelines":[{"id":1,"name":"t","bpm":120,"durationMs":10000,"tracks":[{"id":1,"name":"c","kind":"cues","clips":[{"id":1,"startMs":0,"durationMs":1000,"presetId":9}]}]}]}`,
		"clip fades":      `{"schemaVersion":3,"timelines":[{"id":1,"name":"t","bpm":120,"durationMs":10000,"tracks":[{"id":1,"name":"c","kind":"cues","clips":[{"id":1,"startMs":0,"durationMs":1000,"fadeInMs":800,"fadeOutMs":800,"look":{"dimmer":1}}]}]}]}`,
		"fx no effect":    `{"schemaVersion":3,"timelines":[{"id":1,"name":"t","bpm":120,"durationMs":10000,"tracks":[{"id":1,"name":"f","kind":"fx","clips":[{"id":1,"startMs":0,"durationMs":1000}]}]}]}`,
		"chase 1 colour":  `{"schemaVersion":3,"timelines":[{"id":1,"name":"t","bpm":120,"durationMs":10000,"tracks":[{"id":1,"name":"f","kind":"fx","clips":[{"id":1,"startMs":0,"durationMs":1000,"effect":{"type":"colorChase","speedBeats":1,"phaseSpread":0,"size":1,"colors":["#ff0000"]}}]}]}]}`,
		"master no level": `{"schemaVersion":3,"timelines":[{"id":1,"name":"t","bpm":120,"durationMs":10000,"tracks":[{"id":1,"name":"m","kind":"master","clips":[{"id":1,"startMs":0,"durationMs":1000}]}]}]}`,
		"duplicate truss": `{"schemaVersion":2,"stage":{"width":10,"depth":6,"height":5,"trusses":[{"id":1,"width":2,"depth":2},{"id":1,"width":2,"depth":2}]}}`,
	}
	for name, doc := range cases {
		if _, err := Unmarshal([]byte(doc)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	s, err := Unmarshal([]byte(`{"schemaVersion":1,"name":"Minimal"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Universes != 4 || s.Patch == nil || s.Outputs == nil || s.Groups == nil || s.Presets == nil {
		t.Errorf("defaults not applied: %+v", s)
	}
}

func TestWithExtension(t *testing.T) {
	cases := map[string]string{
		"show":         "show.lshow",
		"show.lshow":   "show.lshow",
		"show.LSHOW":   "show.LSHOW",
		"my.show.json": "my.show.json.lshow",
	}
	for in, want := range cases {
		if got := WithExtension(in); got != want {
			t.Errorf("WithExtension(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMigrateV1(t *testing.T) {
	doc := `{"schemaVersion":1,"name":"Old","patch":[
		{"id":1,"name":"A","definitionId":"generic/rgbw","mode":"4ch","universe":1,"address":1,"layout":{"x":-2,"y":-3,"rotation":90}},
		{"id":2,"name":"B","definitionId":"generic/rgbw","mode":"4ch","universe":1,"address":5},
		{"id":3,"name":"C","definitionId":"generic/rgbw","mode":"4ch","universe":1,"address":9}
	]}`
	s, err := Unmarshal([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != SchemaVersion {
		t.Errorf("schemaVersion = %d, want %d", s.SchemaVersion, SchemaVersion)
	}
	if !reflect.DeepEqual(s.Stage, DefaultStage()) {
		t.Errorf("stage = %+v, want default", s.Stage)
	}
	trim := s.Stage.Trusses[0].Center.Y
	a := s.Patch[0]
	if a.Position != (Vec3{X: -2, Y: trim, Z: -3}) || a.Rotation != (Vec3{X: 180}) || a.RiggingType != RiggingTruss {
		t.Errorf("placed fixture migrated to %+v / %+v / %q", a.Position, a.Rotation, a.RiggingType)
	}
	if a.Layout == nil {
		t.Error("2D layout was dropped")
	}
	b, c := s.Patch[1], s.Patch[2]
	if b.RiggingType != RiggingTruss || b.Position == c.Position {
		t.Errorf("unplaced fixtures not rigged apart: %+v %+v", b.Position, c.Position)
	}
	// The two auto-rigged fixtures are centred on the truss.
	if b.Position.X != -c.Position.X {
		t.Errorf("auto rig not centred: %g / %g", b.Position.X, c.Position.X)
	}
}

func TestV2WithoutStageGetsDefaults(t *testing.T) {
	s, err := Unmarshal([]byte(`{"schemaVersion":2,"stage":{"haze":0.5}}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Stage.Width != 10 || s.Stage.Depth != 6 || s.Stage.Height != 5 || s.Stage.Haze != 0.5 || s.Stage.Trusses == nil {
		t.Errorf("stage defaults not applied: %+v", s.Stage)
	}
}

func TestAutoRigWithoutTruss(t *testing.T) {
	st := DefaultStage()
	st.Trusses = nil
	seen := map[Vec3]bool{}
	for i := 0; i < 30; i++ {
		pos, rot, rig := AutoRig(st, i, 30)
		if rig != RiggingFloor || pos.Y != 0 || rot != (Vec3{}) {
			t.Fatalf("fixture %d: %+v %+v %q", i, pos, rot, rig)
		}
		if seen[pos] {
			t.Fatalf("fixture %d overlaps at %+v", i, pos)
		}
		if pos.X < -st.Width/2 || pos.X > st.Width/2 || pos.Z > 0 {
			t.Fatalf("fixture %d off stage at %+v", i, pos)
		}
		seen[pos] = true
	}
}

func TestMigrateV2(t *testing.T) {
	doc := `{"schemaVersion":2,"name":"V2","stage":{"width":12,"depth":8,"height":6,"haze":0.4,"trusses":[]},
		"groups":[{"id":1,"name":"Front","fixtureIds":[3,1,2]}],
		"presets":[{"id":1,"name":"Old","type":"all","values":[{"fixtureId":1,"attribute":"Dimmer","value":1}]}],
		"patch":[{"id":1,"name":"A","definitionId":"generic/dimmer","mode":"1ch","universe":1,"address":1,"position":{"x":1,"y":2,"z":-3},"rotation":{"x":180,"y":0,"z":0},"riggingType":"truss"}]}`
	s, err := Unmarshal([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != 3 || s.BPM != DefaultBPM || s.Timelines == nil {
		t.Errorf("v3 defaults missing: version %d, bpm %g, timelines %v", s.SchemaVersion, s.BPM, s.Timelines)
	}
	// POIs are placed on the show's own stage size.
	if len(s.Stage.POIs) != 7 {
		t.Fatalf("pois = %d, want 7", len(s.Stage.POIs))
	}
	if p, _ := s.Stage.POI(1); p.Name != "Center Stage" || p.Position.Z != -4 {
		t.Errorf("center stage = %+v", p)
	}
	if p, _ := s.Stage.POI(5); p.Position.X != 5.25 {
		t.Errorf("right wing = %+v", p)
	}
	// Existing data is kept: group order, raw preset values, 3D transform.
	if g := s.Groups[0]; !reflect.DeepEqual(g.FixtureIDs, []int{3, 1, 2}) || g.Tags == nil {
		t.Errorf("group = %+v", g)
	}
	if pr := s.Presets[0]; len(pr.Values) != 1 || pr.Fixtures == nil {
		t.Errorf("preset = %+v", pr)
	}
	if p := s.Patch[0]; p.Position != (Vec3{X: 1, Y: 2, Z: -3}) {
		t.Errorf("transform = %+v", p.Position)
	}
}

func TestMigrateV1ToV3(t *testing.T) {
	s, err := Unmarshal([]byte(`{"schemaVersion":1,"name":"Old","groups":[{"id":1,"name":"G","fixtureIds":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != 3 || len(s.Stage.POIs) != 7 || len(s.Stage.Trusses) != 1 || s.Groups[0].Tags == nil {
		t.Errorf("v1 → v3 incomplete: %+v", s)
	}
}

func TestLookMergeAndFilter(t *testing.T) {
	a := Look{Dimmer: F(1), Color: S("#ff0000"), Pan: F(0.2), Tilt: F(0.3)}
	b := Look{CCT: F(3200), Target: &Target{POI: 1}, Zoom: F(0.5)}
	m := a.Merge(b)
	if m.Color != nil || m.CCT == nil || m.Pan != nil || m.Target == nil || *m.Dimmer != 1 || *m.Zoom != 0.5 {
		t.Errorf("merge = %+v", m)
	}
	if f := m.Filter(PresetColor); f.CCT == nil || f.Dimmer != nil || f.Target != nil {
		t.Errorf("filter colour = %+v", f)
	}
	if f := m.Filter(PresetPosition); f.Target == nil || f.CCT != nil {
		t.Errorf("filter position = %+v", f)
	}
	r, g, bl, err := ParseHex("#ff8000")
	if err != nil || r != 1 || math.Abs(g-128.0/255) > 1e-9 || bl != 0 {
		t.Errorf("ParseHex = %g %g %g %v", r, g, bl, err)
	}
	if Hex(1, 0.5, 0) != "#ff8000" {
		t.Errorf("Hex = %s", Hex(1, 0.5, 0))
	}
}
