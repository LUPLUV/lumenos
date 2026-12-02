// Package timeline plays song timelines: tracks of cue, effect and master
// clips with fades, synchronised to the timeline's BPM, rendered in the
// engine's real-time loop.
package timeline

import (
	"sort"

	"lumenos/internal/engine"
	"lumenos/internal/fx"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

type rawValue struct {
	addr  engine.Address
	value float64
}

type cueFixture struct {
	id     int
	prof   *programmer.Profile
	values programmer.Values
	raw    []rawValue
}

type clip struct {
	id                          int
	start, end, fadeIn, fadeOut float64 // ms
	fixtures                    []cueFixture
	effect                      *fx.Instance
	level                       float64
}

type track struct {
	kind  showfile.TrackKind
	muted bool
	clips []clip
}

// Compiled is a timeline resolved against a rig, ready for playback.
type Compiled struct {
	ID         int
	Name       string
	BPM        float64
	DurationMs float64
	Loop       bool
	tracks     []track
	// Problems lists clips that could not be compiled (shown in the UI).
	Problems []string
}

// Compile resolves a timeline. Clips that can't be played (e.g. an effect
// whose fixtures were unpatched) are skipped and reported in Problems.
func Compile(t *showfile.Timeline, presets []showfile.Preset, rig *programmer.Rig) *Compiled {
	c := &Compiled{ID: t.ID, Name: t.Name, BPM: t.BPM, DurationMs: float64(t.DurationMs), Loop: t.Loop}
	byID := map[int]*showfile.Preset{}
	for i := range presets {
		byID[presets[i].ID] = &presets[i]
	}
	for _, tr := range t.Tracks {
		if tr.Kind == showfile.TrackAudio {
			// Audio tracks are played by the frontend audio engine, not DMX.
			continue
		}
		ct := track{kind: tr.Kind, muted: tr.Muted}
		for _, cl := range tr.Clips {
			cc := clip{
				id:     cl.ID,
				start:  float64(cl.StartMs),
				end:    float64(cl.EndMs()),
				fadeIn: float64(cl.FadeInMs), fadeOut: float64(cl.FadeOutMs),
			}
			switch tr.Kind {
			case showfile.TrackCues:
				cc.fixtures = compileCue(cl, byID[cl.PresetID], rig)
				if len(cc.fixtures) == 0 {
					c.Problems = append(c.Problems, problem(tr, cl, "addresses no fixtures"))
					continue
				}
			case showfile.TrackFX:
				if cl.Effect == nil {
					continue
				}
				in, err := fx.Compile(*cl.Effect, rig, nil, nil)
				if err != nil {
					c.Problems = append(c.Problems, problem(tr, cl, err.Error()))
					continue
				}
				cc.effect = in
			case showfile.TrackMaster:
				if cl.Level == nil {
					continue
				}
				cc.level = *cl.Level
			}
			ct.clips = append(ct.clips, cc)
		}
		sort.SliceStable(ct.clips, func(i, j int) bool { return ct.clips[i].start < ct.clips[j].start })
		c.tracks = append(c.tracks, ct)
	}
	return c
}

func problem(tr showfile.Track, cl showfile.Clip, msg string) string {
	name := cl.Name
	if name == "" {
		name = "clip"
	}
	return tr.Name + " / " + name + ": " + msg
}

// compileCue merges a preset and the clip's own look into per-fixture
// values: recorded preset content goes to its own fixtures, generic looks
// to the clip's fixture set.
func compileCue(cl showfile.Clip, pr *showfile.Preset, rig *programmer.Rig) []cueFixture {
	looks := map[int]showfile.Look{}
	raw := map[int][]rawValue{}
	var order []int
	touch := func(id int) bool {
		if _, ok := rig.Profiles[id]; !ok {
			return false
		}
		if _, seen := looks[id]; !seen {
			looks[id] = showfile.Look{}
			order = append(order, id)
		}
		return true
	}
	if pr != nil {
		for _, f := range pr.Fixtures {
			if touch(f.FixtureID) {
				looks[f.FixtureID] = looks[f.FixtureID].Merge(f.Look)
			}
		}
		for _, v := range pr.Values {
			if !touch(v.FixtureID) {
				continue
			}
			prof := rig.Profiles[v.FixtureID]
			l := looks[v.FixtureID]
			if prof.Lift(v.Attribute, v.Value, &l) {
				looks[v.FixtureID] = l
			} else if a, _, ok := prof.Channel(v.Attribute); ok {
				raw[v.FixtureID] = append(raw[v.FixtureID], rawValue{a, v.Value})
			}
		}
	}
	generic := showfile.Look{}
	if pr != nil && pr.IsGeneric() {
		generic = *pr.Look
	}
	if cl.Look != nil {
		generic = generic.Merge(*cl.Look)
	}
	if !generic.IsEmpty() {
		for _, id := range rig.Resolve(cl.Fixtures) {
			if touch(id) {
				looks[id] = looks[id].Merge(generic)
			}
		}
	}
	out := make([]cueFixture, 0, len(order))
	for _, id := range order {
		prof := rig.Profiles[id]
		l := prof.Restrict(looks[id])
		v := rig.ResolveLook(id, &l, 0.5, 0.5)
		if v.Has == 0 && len(raw[id]) == 0 {
			continue
		}
		out = append(out, cueFixture{id: id, prof: prof, values: v, raw: raw[id]})
	}
	return out
}

// envelope returns the fade weight of a clip at pos (0 outside the clip).
func (c *clip) envelope(pos float64) float64 {
	if pos < c.start || pos >= c.end {
		return 0
	}
	w := 1.0
	if c.fadeIn > 0 && pos < c.start+c.fadeIn {
		w = (pos - c.start) / c.fadeIn
	}
	if c.fadeOut > 0 && pos > c.end-c.fadeOut {
		w = min(w, (c.end-pos)/c.fadeOut)
	}
	return w
}

// Beat converts a position to beats at the timeline's tempo.
func (c *Compiled) Beat(posMs float64) float64 { return posMs * c.BPM / 60000 }

type accum struct {
	prof *programmer.Profile
	v    programmer.Values
	raw  []rawValue
	live bool
}

// Frame holds per-fixture scratch state for evaluating a timeline; reuse it
// between frames to avoid allocations.
type Frame struct {
	acc map[int]*accum
}

// NewFrame creates an evaluation scratch buffer.
func NewFrame() *Frame { return &Frame{acc: map[int]*accum{}} }

func (f *Frame) at(id int, prof *programmer.Profile) *accum {
	a := f.acc[id]
	if a == nil {
		a = &accum{}
		f.acc[id] = a
	}
	if !a.live {
		a.live, a.prof, a.v, a.raw = true, prof, programmer.Values{}, a.raw[:0]
	}
	return a
}

// Eval renders the timeline at pos and calls emit for every DMX value.
// Later tracks are layered over earlier ones; within a track later clips
// fade over earlier ones. Master clips scale all intensity.
func (c *Compiled) Eval(pos float64, f *Frame, emit programmer.Emit) {
	for _, a := range f.acc {
		a.live = false
	}
	master := 1.0
	beat := c.Beat(pos)
	for ti := range c.tracks {
		tr := &c.tracks[ti]
		if tr.muted {
			continue
		}
		for ci := range tr.clips {
			cl := &tr.clips[ci]
			if cl.start > pos {
				break // sorted by start
			}
			w := cl.envelope(pos)
			if w <= 0 {
				continue
			}
			switch tr.kind {
			case showfile.TrackCues:
				for i := range cl.fixtures {
					cf := &cl.fixtures[i]
					a := f.at(cf.id, cf.prof)
					a.v.Mix(&cf.values, w)
					a.raw = append(a.raw, cf.raw...)
				}
			case showfile.TrackFX:
				cl.effect.EvalCells(beat, func(id int, cell int, prof *programmer.Profile, v *programmer.Values) {
					if cell >= 0 {
						prof.EncodeMasterDimmer(master, emit)
						prof.EncodeCell(cell, v, emit)
						return
					}
					f.at(id, prof).v.Mix(v, w)
				})
			case showfile.TrackMaster:
				master *= 1 + (cl.level-1)*w
			}
		}
	}
	for _, a := range f.acc {
		if !a.live {
			continue
		}
		if master < 1 {
			switch {
			case a.v.Is(programmer.AttrDimmer):
				a.v.Dimmer *= master
			case a.prof.VirtualDimmer() && a.v.Is(programmer.AttrColor):
				a.v.Dimmer = master
				a.v.Set(programmer.AttrDimmer)
			}
		}
		a.prof.Encode(&a.v, emit)
		for _, r := range a.raw {
			emit(r.addr, r.value)
		}
	}
}
