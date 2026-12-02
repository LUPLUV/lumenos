// Package ai is the interface layer for language models: it exports the
// stage as a compact JSON context for prompts and applies structured action
// plans (presets, groups, live looks and effects, timelines) to a show with
// full validation.
package ai

import (
	"math"
	"sort"

	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// ContextFormat identifies the context schema (bump on breaking changes).
const ContextFormat = "lumenos.stage/1"

// StageContextJSON is a token-efficient description of the show for LLM
// prompts. Positions are [x, y, z] in metres rounded to centimetres.
type StageContextJSON struct {
	Format    string        `json:"format"`
	Coords    string        `json:"coords"`
	Stage     StageCtx      `json:"stage"`
	BPM       float64       `json:"bpm"`
	POIs      []POICtx      `json:"pois"`
	Fixtures  []FixtureCtx  `json:"fixtures"`
	Groups    []GroupCtx    `json:"groups"`
	Presets   []PresetCtx   `json:"presets"`
	Effects   EffectsCtx    `json:"effects"`
	Timelines []TimelineCtx `json:"timelines"`
}

// StageCtx holds the stage size.
type StageCtx struct {
	W    float64 `json:"w"`
	D    float64 `json:"d"`
	H    float64 `json:"h"`
	Haze float64 `json:"haze"`
}

// POICtx is a point of interest.
type POICtx struct {
	ID   int        `json:"id"`
	Name string     `json:"name"`
	Pos  [3]float64 `json:"pos"`
}

// FixtureCtx describes one fixture.
type FixtureCtx struct {
	ID     int        `json:"id"`
	Name   string     `json:"name"`
	Kind   string     `json:"kind"`
	Caps   []string   `json:"caps"`
	Pos    [3]float64 `json:"pos"`
	Rig    string     `json:"rig,omitempty"`
	Groups []int      `json:"groups,omitempty"`
	Cells  []int      `json:"cells,omitempty"` // [cols, rows] for multi-cell fixtures
}

// GroupCtx describes a group (fixture order matters for chases).
type GroupCtx struct {
	ID   int      `json:"id"`
	Name string   `json:"name"`
	Tags []string `json:"tags,omitempty"`
	IDs  []int    `json:"ids"`
}

// PresetCtx describes a preset; generic presets work on any fixtures.
type PresetCtx struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Generic bool   `json:"generic"`
	Color   string `json:"color,omitempty"`
}

// EffectsCtx lists the effect vocabulary.
type EffectsCtx struct {
	Types      []showfile.EffectType `json:"types"`
	Waveforms  []showfile.Waveform   `json:"waveforms"`
	PhaseModes []showfile.PhaseMode  `json:"phaseModes"`
}

// TimelineCtx summarises a timeline.
type TimelineCtx struct {
	ID         int          `json:"id"`
	Name       string       `json:"name"`
	BPM        float64      `json:"bpm"`
	DurationMs int          `json:"durationMs"`
	Sections   []SectionCtx `json:"sections,omitempty"`
	Clips      int          `json:"clips"`
}

// SectionCtx is a timeline section.
type SectionCtx struct {
	Name    string `json:"name"`
	StartMs int    `json:"startMs"`
	Ms      int    `json:"ms"`
}

func round2(v float64) float64 { return math.Round(v*100)/100 + 0 }

func pos(v showfile.Vec3) [3]float64 { return [3]float64{round2(v.X), round2(v.Y), round2(v.Z)} }

// BuildStageContext exports the show for an LLM prompt.
func BuildStageContext(show *showfile.Show, rig *programmer.Rig) StageContextJSON {
	ctx := StageContextJSON{
		Format: ContextFormat,
		Coords: "metres; origin downstage centre on the deck; x right (audience view), y up, z towards the audience",
		Stage:  StageCtx{W: show.Stage.Width, D: show.Stage.Depth, H: show.Stage.Height, Haze: show.Stage.Haze},
		BPM:    show.BPM,
		POIs:   []POICtx{}, Fixtures: []FixtureCtx{}, Groups: []GroupCtx{}, Presets: []PresetCtx{}, Timelines: []TimelineCtx{},
		Effects: EffectsCtx{
			Types:      showfile.EffectTypes,
			Waveforms:  []showfile.Waveform{showfile.WaveSine, showfile.WaveSaw, showfile.WaveSquare, showfile.WavePulse, showfile.WaveTriangle},
			PhaseModes: []showfile.PhaseMode{showfile.PhaseIndex, showfile.PhaseX, showfile.PhaseY, showfile.PhaseZ, showfile.PhaseRadial},
		},
	}
	for _, p := range show.Stage.POIs {
		ctx.POIs = append(ctx.POIs, POICtx{ID: p.ID, Name: p.Name, Pos: pos(p.Position)})
	}
	memberOf := map[int][]int{}
	for _, g := range show.Groups {
		ctx.Groups = append(ctx.Groups, GroupCtx{ID: g.ID, Name: g.Name, Tags: g.Tags, IDs: rig.Groups[g.ID]})
		for _, id := range rig.Groups[g.ID] {
			memberOf[id] = append(memberOf[id], g.ID)
		}
	}
	patch := append([]showfile.PatchedFixture{}, show.Patch...)
	sort.Slice(patch, func(i, j int) bool { return patch[i].ID < patch[j].ID })
	for _, p := range patch {
		prof, ok := rig.Profiles[p.ID]
		if !ok {
			continue // unknown fixture type: nothing the AI could control
		}
		fc := FixtureCtx{
			ID: p.ID, Name: p.Name, Kind: string(prof.Kind), Caps: prof.Caps(),
			Pos: pos(p.Position), Rig: string(p.RiggingType), Groups: memberOf[p.ID],
		}
		if prof.CellCount() > 1 {
			m := prof.Matrix()
			fc.Cells = []int{m.Cols, m.Rows}
		}
		ctx.Fixtures = append(ctx.Fixtures, fc)
	}
	for _, pr := range show.Presets {
		pc := PresetCtx{ID: pr.ID, Name: pr.Name, Type: string(pr.Type), Generic: pr.IsGeneric()}
		if pr.Look != nil && pr.Look.Color != nil {
			pc.Color = *pr.Look.Color
		}
		ctx.Presets = append(ctx.Presets, pc)
	}
	for _, t := range show.Timelines {
		tc := TimelineCtx{ID: t.ID, Name: t.Name, BPM: t.BPM, DurationMs: t.DurationMs}
		for _, s := range t.Sections {
			tc.Sections = append(tc.Sections, SectionCtx{Name: s.Name, StartMs: s.StartMs, Ms: s.DurationMs})
		}
		for _, tr := range t.Tracks {
			tc.Clips += len(tr.Clips)
		}
		ctx.Timelines = append(ctx.Timelines, tc)
	}
	return ctx
}
