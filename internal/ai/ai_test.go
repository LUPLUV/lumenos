package ai

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"lumenos/internal/fixture"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

func testShow() (*showfile.Show, *programmer.Rig) {
	s := showfile.New("AI")
	for i := 0; i < 4; i++ {
		s.Patch = append(s.Patch, showfile.PatchedFixture{
			ID: i + 1, Name: "Wash", DefinitionID: "generic/rgbw", Mode: "4ch", Universe: 1, Address: 1 + i*4,
			Position: showfile.Vec3{X: float64(3 - 2*i), Z: -1}, RiggingType: showfile.RiggingFloor,
		})
	}
	s.Patch = append(s.Patch, showfile.PatchedFixture{ID: 10, Name: "Spot", DefinitionID: "generic/moving-head", Mode: "11ch",
		Universe: 1, Address: 100, Position: showfile.Vec3{Y: 4.5, Z: -3}, Rotation: showfile.Vec3{X: 180}, RiggingType: showfile.RiggingTruss})
	s.Groups = []showfile.Group{{ID: 1, Name: "Spots", FixtureIDs: []int{10}, Tags: []string{"spot", "truss"}}}
	s.Presets = []showfile.Preset{{ID: 1, Name: "Amber", Type: showfile.PresetColor, Look: &showfile.Look{Color: showfile.S("#ffaa00")},
		Fixtures: []showfile.FixtureLook{}, Values: []showfile.PresetValue{}}}
	return s, programmer.NewRig(s, fixture.NewLibrary())
}

func TestBuildStageContext(t *testing.T) {
	s, rig := testShow()
	ctx := BuildStageContext(s, rig)
	if ctx.Format != ContextFormat || len(ctx.Fixtures) != 5 || len(ctx.POIs) != 7 || len(ctx.Groups) != 1 || len(ctx.Presets) != 1 {
		t.Fatalf("context = %+v", ctx)
	}
	spot := ctx.Fixtures[4]
	if spot.Kind != "moving-head" || spot.Rig != "truss" || !reflect.DeepEqual(spot.Groups, []int{1}) || spot.Pos != [3]float64{0, 4.5, -3} {
		t.Errorf("spot = %+v", spot)
	}
	if !strings.Contains(strings.Join(spot.Caps, ","), "pantilt") || ctx.Presets[0].Color != "#ffaa00" || !ctx.Presets[0].Generic {
		t.Errorf("caps/presets: %+v %+v", spot.Caps, ctx.Presets[0])
	}
	data, _ := json.Marshal(ctx)
	// Token efficiency: a small rig stays well under 3 kB.
	if len(data) > 3000 {
		t.Errorf("context is %d bytes", len(data))
	}
}

const plan = `{
  "summary": "Intro with blue washes and a chase",
  "groups": [{"name": "Front Washes", "tags": ["wash", "front"], "fixtures": {"fixtureIds": [1, 2, 3, 4]}, "sort": "x"}],
  "presets": [
    {"name": "Deep Blue", "type": "color", "look": {"color": "#0020ff", "dimmer": 1}},
    {"name": "Amber", "type": "color", "look": {"color": "#ff9900"}}
  ],
  "programmer": {
    "clear": true,
    "looks": [
      {"fixtures": {"group": "Front Washes"}, "preset": "Deep Blue", "look": {"dimmer": 0.8}},
      {"fixtures": {"tag": "spot"}, "look": {"target": {"poi": 1}, "dimmer": 1}}
    ],
    "effects": [{"fixtures": {"tag": "front"}, "effect": {"type": "dimmerWave", "speedBeats": 2, "phaseSpread": 1, "phaseMode": "x", "size": 1}}]
  },
  "timeline": {
    "name": "Song A", "bpm": 128, "lengthBeats": 64,
    "sections": [{"name": "Intro", "startBeat": 0, "beats": 16}, {"name": "Drop", "startBeat": 16, "beats": 32}],
    "events": [
      {"track": "cues", "name": "Blue", "startBeat": 0, "beats": 16, "fadeInBeats": 4, "preset": "Deep Blue", "fixtures": {"group": "Front Washes"}},
      {"track": "fx", "name": "Chase", "startBeat": 16, "beats": 32, "fixtures": {"tag": "wash"},
       "effect": {"type": "colorChase", "speedBeats": 1, "colors": ["#ff0000", "#0000ff"], "phaseSpread": 1, "phaseMode": "index", "size": 1}},
      {"track": "master", "name": "Out", "startBeat": 56, "beats": 8, "fadeInBeats": 8, "level": 0}
    ]
  }
}`

func TestApplyPlan(t *testing.T) {
	s, rig := testShow()
	p, err := ParsePlan([]byte(plan))
	if err != nil {
		t.Fatal(err)
	}
	next, live, res, err := ApplyAIActionPlan(s, rig, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Groups) != 1 || len(s.Timelines) != 0 {
		t.Error("original show was modified")
	}
	if len(res.Changes) != 4 || res.Summary == "" {
		t.Errorf("result = %+v", res)
	}
	g := next.Groups[1]
	// Sorted left → right: fixture 4 is at x = -3.
	if !reflect.DeepEqual(g.FixtureIDs, []int{4, 3, 2, 1}) || !reflect.DeepEqual(g.Tags, []string{"wash", "front"}) {
		t.Errorf("group = %+v", g)
	}
	// "Amber" was updated in place, "Deep Blue" created.
	if len(next.Presets) != 2 || *next.Presets[0].Look.Color != "#ff9900" || next.Presets[1].Look.Dimmer != nil {
		t.Errorf("presets = %+v / %+v (colour presets keep colour only)", next.Presets[0].Look, next.Presets[1].Look)
	}
	if !live.Clear || len(live.Looks) != 2 || live.Looks[0].Preset == nil || len(live.Looks[0].Fixtures.FixtureIDs) != 4 {
		t.Errorf("live = %+v", live)
	}
	// A tag from a plan-created group is inlined.
	if len(live.Effects) != 1 || len(live.Effects[0].Fixtures.FixtureIDs) != 4 {
		t.Errorf("effects = %+v", live.Effects)
	}
	tl := next.Timelines[0]
	beat := 60000.0 / 128
	if tl.BPM != 128 || tl.DurationMs != int(64*beat+0.5) || len(tl.Sections) != 2 {
		t.Errorf("timeline = %+v", tl)
	}
	cue := tl.Tracks[0].Clips[0]
	if cue.PresetID != 2 || cue.FadeInMs != int(4*beat+0.5) || !cue.BeatAligned {
		t.Errorf("cue = %+v", cue)
	}
	if fx := tl.Tracks[1].Clips[0]; fx.Effect == nil || len(fx.Effect.Fixtures.FixtureIDs) != 4 {
		t.Errorf("fx = %+v", fx)
	}
	if m := tl.Tracks[2].Clips[0]; m.Level == nil || *m.Level != 0 {
		t.Errorf("master = %+v", m)
	}
	if err := next.Validate(); err != nil {
		t.Error(err)
	}
}

func TestPlanErrorsAreCollected(t *testing.T) {
	s, rig := testShow()
	bad := AIActionPlan{
		Presets: []PresetAction{{Name: "X", Type: "color", Look: showfile.Look{Color: showfile.S("blue")}}},
		Programmer: &ProgrammerAction{Looks: []LookAction{
			{Targets: Targets{Group: "Nope"}, Look: &showfile.Look{Dimmer: showfile.F(1)}},
			{Targets: Targets{FixtureIDs: []int{99}}, Look: &showfile.Look{Dimmer: showfile.F(1)}},
			{Look: &showfile.Look{Target: &showfile.Target{POI: 42}}},
		}},
		Timeline: &TimelineAction{Name: "T", Events: []EventAction{{Track: "lasers", StartBeat: 0, Beats: 1}}},
	}
	_, _, _, err := ApplyAIActionPlan(s, rig, bad)
	if err == nil {
		t.Fatal("bad plan accepted")
	}
	for _, want := range []string{"presets[0]", "unknown group \"Nope\"", "unknown fixture 99", "point of interest 42", "unknown track \"lasers\""} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if _, err := ParsePlan([]byte(`{"presetz": []}`)); err == nil {
		t.Error("unknown field accepted")
	}
	if _, _, _, err := ApplyAIActionPlan(s, rig, AIActionPlan{}); err == nil {
		t.Error("empty plan accepted")
	}
}
