package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"lumenos/internal/kinematics"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// AIActionPlan is a structured command package produced by a language
// model. Every part is optional. Names are matched case-insensitively;
// presets and groups are upserted by name. Times are in beats so plans stay
// musical; they are converted with the timeline's BPM.
type AIActionPlan struct {
	Summary    string            `json:"summary,omitempty"`
	Groups     []GroupAction     `json:"groups,omitempty"`
	Presets    []PresetAction    `json:"presets,omitempty"`
	Programmer *ProgrammerAction `json:"programmer,omitempty"`
	Timeline   *TimelineAction   `json:"timeline,omitempty"`
}

// Targets addresses fixtures. Group may name a group created earlier in the
// same plan. All fields are combined; empty means all fixtures.
type Targets struct {
	Group      string `json:"group,omitempty"`
	GroupID    int    `json:"groupId,omitempty"`
	Tag        string `json:"tag,omitempty"`
	FixtureIDs []int  `json:"fixtureIds,omitempty"`
}

// GroupAction creates or updates a group.
type GroupAction struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags,omitempty"`
	Color   string   `json:"color,omitempty"`
	Targets Targets  `json:"fixtures"`
	// Sort orders the members spatially (x, y, z, radial) for chases.
	Sort kinematics.Axis `json:"sort,omitempty"`
}

// PresetAction creates or updates a generic preset.
type PresetAction struct {
	Name string              `json:"name"`
	Type showfile.PresetType `json:"type"`
	Look showfile.Look       `json:"look"`
}

// ProgrammerAction sets a live state.
type ProgrammerAction struct {
	Clear   bool           `json:"clear,omitempty"`
	Looks   []LookAction   `json:"looks,omitempty"`
	Effects []EffectAction `json:"effects,omitempty"`
}

// LookAction applies a look and/or a preset (by name) to fixtures.
type LookAction struct {
	Targets Targets        `json:"fixtures"`
	Preset  string         `json:"preset,omitempty"`
	Look    *showfile.Look `json:"look,omitempty"`
}

// EffectAction starts a live effect on fixtures.
type EffectAction struct {
	Targets Targets             `json:"fixtures"`
	Effect  showfile.EffectSpec `json:"effect"`
}

// TimelineAction creates or updates a timeline (by name).
type TimelineAction struct {
	Name        string  `json:"name"`
	BPM         float64 `json:"bpm,omitempty"`
	LengthBeats float64 `json:"lengthBeats,omitempty"`
	Loop        bool    `json:"loop,omitempty"`
	// Replace removes existing clips and sections first.
	Replace  bool            `json:"replace,omitempty"`
	Sections []SectionAction `json:"sections,omitempty"`
	Events   []EventAction   `json:"events,omitempty"`
}

// SectionAction is a named part of a song.
type SectionAction struct {
	Name      string  `json:"name"`
	StartBeat float64 `json:"startBeat"`
	Beats     float64 `json:"beats"`
}

// EventAction becomes a clip on the track of its kind.
type EventAction struct {
	Track        showfile.TrackKind   `json:"track"`
	Name         string               `json:"name,omitempty"`
	StartBeat    float64              `json:"startBeat"`
	Beats        float64              `json:"beats"`
	FadeInBeats  float64              `json:"fadeInBeats,omitempty"`
	FadeOutBeats float64              `json:"fadeOutBeats,omitempty"`
	Targets      Targets              `json:"fixtures"`
	Preset       string               `json:"preset,omitempty"`
	Look         *showfile.Look       `json:"look,omitempty"`
	Effect       *showfile.EffectSpec `json:"effect,omitempty"`
	Level        *float64             `json:"level,omitempty"`
}

// LivePlan is the programmer part of a plan, resolved and validated; the
// caller applies it after installing the new show.
type LivePlan struct {
	Clear   bool
	Looks   []LiveLook
	Effects []showfile.EffectSpec
}

// LiveLook is one resolved look for the programmer.
type LiveLook struct {
	Fixtures showfile.FixtureSet
	Look     showfile.Look
	Preset   *showfile.Preset
}

// Result summarises what a plan changed.
type Result struct {
	Summary string   `json:"summary"`
	Changes []string `json:"changes"`
}

// ParsePlan decodes a plan strictly (unknown fields are errors, so typos
// from a model are caught instead of silently ignored).
func ParsePlan(data []byte) (AIActionPlan, error) {
	var p AIActionPlan
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return AIActionPlan{}, fmt.Errorf("invalid action plan: %w", err)
	}
	return p, nil
}

type applier struct {
	show    *showfile.Show
	rig     *programmer.Rig
	errs    []string
	changes []string
}

func (a *applier) fail(path string, format string, args ...any) {
	a.errs = append(a.errs, path+": "+fmt.Sprintf(format, args...))
}

func (a *applier) groupByName(name string) *showfile.Group {
	for i := range a.show.Groups {
		if strings.EqualFold(a.show.Groups[i].Name, name) {
			return &a.show.Groups[i]
		}
	}
	return nil
}

func (a *applier) presetByName(name string) *showfile.Preset {
	for i := range a.show.Presets {
		if strings.EqualFold(a.show.Presets[i].Name, name) {
			return &a.show.Presets[i]
		}
	}
	return nil
}

// resolveTargets turns plan targets into a fixture set the rig understands.
// Groups are resolved to explicit IDs (plan-created groups are not in the
// rig yet).
func (a *applier) resolveTargets(path string, t Targets) (showfile.FixtureSet, bool) {
	fs := showfile.FixtureSet{GroupID: t.GroupID, Tag: t.Tag, FixtureIDs: slices.Clone(t.FixtureIDs)}
	for _, id := range t.FixtureIDs {
		if _, ok := a.rig.Profiles[id]; !ok {
			a.fail(path, "unknown fixture %d", id)
			return fs, false
		}
	}
	if t.GroupID != 0 {
		found := false
		for _, g := range a.show.Groups {
			found = found || g.ID == t.GroupID
		}
		if !found {
			a.fail(path, "unknown group id %d", t.GroupID)
			return fs, false
		}
		if _, inRig := a.rig.Groups[t.GroupID]; !inRig {
			// Created by this plan: inline its members.
			for _, g := range a.show.Groups {
				if g.ID == t.GroupID {
					fs.FixtureIDs = append(fs.FixtureIDs, g.FixtureIDs...)
				}
			}
			fs.GroupID = 0
		}
	}
	if t.Group != "" {
		g := a.groupByName(t.Group)
		if g == nil {
			a.fail(path, "unknown group %q", t.Group)
			return fs, false
		}
		fs.FixtureIDs = append(fs.FixtureIDs, g.FixtureIDs...)
	}
	if t.Tag != "" && len(a.rig.Tags[showfile.NormaliseTags([]string{t.Tag})[0]]) == 0 {
		// The tag may belong to a group created by this plan.
		tag := showfile.NormaliseTags([]string{t.Tag})[0]
		found := false
		for _, g := range a.show.Groups {
			if slices.Contains(g.Tags, tag) {
				fs.FixtureIDs = append(fs.FixtureIDs, g.FixtureIDs...)
				found = true
			}
		}
		if !found {
			a.fail(path, "no group is tagged %q", t.Tag)
			return fs, false
		}
		fs.Tag = ""
	}
	return fs, true
}

// ValidateActionPlan validates plan against show and rig (fixture IDs, POIs,
// groups, presets, and parameter bounds) without modifying show.
func ValidateActionPlan(show *showfile.Show, rig *programmer.Rig, plan AIActionPlan) error {
	_, _, _, err := ApplyAIActionPlan(show, rig, plan)
	return err
}

// ApplyAIActionPlan validates a plan and applies it to a copy of show. On
// success it returns the new show, the live programmer part and a summary;
// on any error nothing is returned and the original show is untouched.
func ApplyAIActionPlan(show *showfile.Show, rig *programmer.Rig, plan AIActionPlan) (*showfile.Show, *LivePlan, Result, error) {
	clone, err := cloneShow(show)
	if err != nil {
		return nil, nil, Result{}, err
	}
	a := &applier{show: clone, rig: rig}
	for i, g := range plan.Groups {
		a.applyGroup(fmt.Sprintf("groups[%d]", i), g)
	}
	for i, p := range plan.Presets {
		a.applyPreset(fmt.Sprintf("presets[%d]", i), p)
	}
	var live *LivePlan
	if plan.Programmer != nil {
		live = a.buildLive(*plan.Programmer)
	}
	if plan.Timeline != nil {
		a.applyTimeline(*plan.Timeline)
	}
	if len(a.errs) == 0 {
		if err := clone.Validate(); err != nil {
			a.errs = append(a.errs, err.Error())
		}
	}
	if len(a.errs) > 0 {
		return nil, nil, Result{}, errors.New("action plan rejected:\n- " + strings.Join(a.errs, "\n- "))
	}
	if len(a.changes) == 0 && live == nil {
		return nil, nil, Result{}, errors.New("action plan contains no actions")
	}
	return clone, live, Result{Summary: plan.Summary, Changes: a.changes}, nil
}

func cloneShow(s *showfile.Show) (*showfile.Show, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	out := &showfile.Show{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *applier) applyGroup(path string, g GroupAction) {
	if strings.TrimSpace(g.Name) == "" {
		a.fail(path, "name required")
		return
	}
	fs, ok := a.resolveTargets(path+".fixtures", g.Targets)
	if !ok {
		return
	}
	ids := a.rig.Resolve(fs)
	if fs.IsAll() {
		ids = slices.Clone(a.rig.IDs)
	}
	if len(ids) == 0 {
		a.fail(path, "addresses no fixtures")
		return
	}
	switch g.Sort {
	case "", kinematics.AxisIndex:
	case kinematics.AxisX, kinematics.AxisY, kinematics.AxisZ, kinematics.AxisRadial:
		ids = kinematics.Sort(a.rig.Points(ids), g.Sort, a.rig.Center)
	default:
		a.fail(path, "unknown sort %q", g.Sort)
		return
	}
	if g.Color != "" {
		if _, _, _, err := showfile.ParseHex(g.Color); err != nil {
			a.fail(path, "%v", err)
			return
		}
	}
	tags := showfile.NormaliseTags(g.Tags)
	if ex := a.groupByName(g.Name); ex != nil {
		ex.FixtureIDs, ex.Tags = ids, tags
		if g.Color != "" {
			ex.Color = g.Color
		}
		a.changes = append(a.changes, fmt.Sprintf("updated group %q (%d fixtures)", ex.Name, len(ids)))
		return
	}
	id := 1
	for _, x := range a.show.Groups {
		id = max(id, x.ID+1)
	}
	a.show.Groups = append(a.show.Groups, showfile.Group{ID: id, Name: g.Name, FixtureIDs: ids, Tags: tags, Color: g.Color})
	a.changes = append(a.changes, fmt.Sprintf("created group %q (%d fixtures)", g.Name, len(ids)))
}

func (a *applier) applyPreset(path string, p PresetAction) {
	if strings.TrimSpace(p.Name) == "" {
		a.fail(path, "name required")
		return
	}
	switch p.Type {
	case showfile.PresetIntensity, showfile.PresetColor, showfile.PresetPosition, showfile.PresetBeam, showfile.PresetAll:
	default:
		a.fail(path, "unknown preset type %q", p.Type)
		return
	}
	look := p.Look.Filter(p.Type)
	if err := look.Validate(); err != nil {
		a.fail(path, "%v", err)
		return
	}
	if look.IsEmpty() {
		a.fail(path, "look has no %s attributes", p.Type)
		return
	}
	if look.Target != nil && look.Target.POI != 0 {
		if _, ok := a.show.Stage.POI(look.Target.POI); !ok {
			a.fail(path, "unknown point of interest %d", look.Target.POI)
			return
		}
	}
	if ex := a.presetByName(p.Name); ex != nil {
		ex.Type, ex.Look = p.Type, &look
		a.changes = append(a.changes, fmt.Sprintf("updated preset %q", ex.Name))
		return
	}
	id := 1
	for _, x := range a.show.Presets {
		id = max(id, x.ID+1)
	}
	a.show.Presets = append(a.show.Presets, showfile.Preset{
		ID: id, Name: p.Name, Type: p.Type, Look: &look, Fixtures: []showfile.FixtureLook{}, Values: []showfile.PresetValue{},
	})
	a.changes = append(a.changes, fmt.Sprintf("created preset %q", p.Name))
}

func (a *applier) checkTarget(path string, t *showfile.Target) {
	if t != nil && t.POI != 0 {
		if _, ok := a.show.Stage.POI(t.POI); !ok {
			a.fail(path, "unknown point of interest %d", t.POI)
		}
	}
}

func (a *applier) buildLive(p ProgrammerAction) *LivePlan {
	live := &LivePlan{Clear: p.Clear}
	for i, l := range p.Looks {
		path := fmt.Sprintf("programmer.looks[%d]", i)
		fs, ok := a.resolveTargets(path+".fixtures", l.Targets)
		if !ok {
			continue
		}
		ll := LiveLook{Fixtures: fs}
		if l.Preset != "" {
			pr := a.presetByName(l.Preset)
			if pr == nil {
				a.fail(path, "unknown preset %q", l.Preset)
				continue
			}
			cp := *pr
			ll.Preset = &cp
		}
		if l.Look != nil {
			if err := l.Look.Validate(); err != nil {
				a.fail(path, "%v", err)
				continue
			}
			a.checkTarget(path, l.Look.Target)
			ll.Look = *l.Look
		}
		if ll.Preset == nil && ll.Look.IsEmpty() {
			a.fail(path, "needs a preset or a look")
			continue
		}
		live.Looks = append(live.Looks, ll)
	}
	for i, e := range p.Effects {
		path := fmt.Sprintf("programmer.effects[%d]", i)
		spec := e.Effect
		target := e.Targets
		if target.Group == "" && target.GroupID == 0 && target.Tag == "" && len(target.FixtureIDs) == 0 && !spec.Fixtures.IsAll() {
			target = Targets{GroupID: spec.Fixtures.GroupID, Tag: spec.Fixtures.Tag, FixtureIDs: spec.Fixtures.FixtureIDs}
		}
		if fs, ok := a.resolveTargets(path+".fixtures", target); ok {
			spec.Fixtures = fs
		} else {
			continue
		}
		if err := spec.Validate(); err != nil {
			a.fail(path, "%v", err)
			continue
		}
		a.checkTarget(path, spec.Center)
		live.Effects = append(live.Effects, spec)
	}
	return live
}

func (a *applier) applyTimeline(t TimelineAction) {
	path := "timeline"
	if strings.TrimSpace(t.Name) == "" {
		a.fail(path, "name required")
		return
	}
	var tl *showfile.Timeline
	for i := range a.show.Timelines {
		if strings.EqualFold(a.show.Timelines[i].Name, t.Name) {
			tl = &a.show.Timelines[i]
		}
	}
	created := tl == nil
	if created {
		id := 1
		for _, x := range a.show.Timelines {
			id = max(id, x.ID+1)
		}
		nt := showfile.NewTimeline(id, t.Name)
		a.show.Timelines = append(a.show.Timelines, nt)
		tl = &a.show.Timelines[len(a.show.Timelines)-1]
	}
	if t.BPM != 0 {
		if math.IsNaN(t.BPM) || t.BPM < showfile.MinBPM || t.BPM > showfile.MaxBPM {
			a.fail(path, "bpm must be %d–%d", showfile.MinBPM, showfile.MaxBPM)
			return
		}
		tl.BPM = t.BPM
	}
	tl.Loop = t.Loop || (!created && tl.Loop)
	if t.Replace {
		tl.Sections = []showfile.Section{}
		for i := range tl.Tracks {
			tl.Tracks[i].Clips = []showfile.Clip{}
		}
	}
	beat := showfile.BeatMs(tl.BPM)
	ms := func(beats float64) int { return int(math.Round(beats * beat)) }

	for i, s := range t.Sections {
		if s.StartBeat < 0 || s.Beats <= 0 || s.Name == "" {
			a.fail(fmt.Sprintf("%s.sections[%d]", path, i), "needs a name, startBeat ≥ 0 and beats > 0")
			continue
		}
		tl.Sections = append(tl.Sections, showfile.Section{Name: s.Name, StartMs: ms(s.StartBeat), DurationMs: ms(s.Beats)})
	}

	nextClip := 1
	for _, tr := range tl.Tracks {
		for _, c := range tr.Clips {
			nextClip = max(nextClip, c.ID+1)
		}
	}
	end := 0
	for i, ev := range t.Events {
		p := fmt.Sprintf("%s.events[%d]", path, i)
		if ev.StartBeat < 0 || ev.Beats <= 0 || ev.FadeInBeats < 0 || ev.FadeOutBeats < 0 {
			a.fail(p, "invalid timing")
			continue
		}
		fs, ok := a.resolveTargets(p+".fixtures", ev.Targets)
		if !ok {
			continue
		}
		clip := showfile.Clip{
			ID: nextClip, Name: ev.Name, StartMs: ms(ev.StartBeat), DurationMs: ms(ev.Beats),
			FadeInMs: ms(ev.FadeInBeats), FadeOutMs: ms(ev.FadeOutBeats), BeatAligned: true, Fixtures: fs,
		}
		switch ev.Track {
		case showfile.TrackCues:
			if ev.Preset != "" {
				pr := a.presetByName(ev.Preset)
				if pr == nil {
					a.fail(p, "unknown preset %q", ev.Preset)
					continue
				}
				clip.PresetID = pr.ID
			}
			if ev.Look != nil {
				a.checkTarget(p, ev.Look.Target)
			}
			clip.Look = ev.Look
		case showfile.TrackFX:
			if ev.Effect == nil {
				a.fail(p, "fx events need an effect")
				continue
			}
			spec := *ev.Effect
			if !fs.IsAll() || spec.Fixtures.IsAll() {
				spec.Fixtures = fs
			} else if resolved, ok := a.resolveTargets(p+".effect.fixtures", Targets{
				GroupID: spec.Fixtures.GroupID, Tag: spec.Fixtures.Tag, FixtureIDs: spec.Fixtures.FixtureIDs,
			}); ok {
				spec.Fixtures = resolved
			} else {
				continue
			}
			a.checkTarget(p, spec.Center)
			clip.Effect = &spec
			clip.Fixtures = showfile.FixtureSet{}
		case showfile.TrackMaster:
			clip.Level = ev.Level
		default:
			a.fail(p, "unknown track %q (cues, fx, master)", ev.Track)
			continue
		}
		ti := slices.IndexFunc(tl.Tracks, func(tr showfile.Track) bool { return tr.Kind == ev.Track })
		if ti < 0 {
			id := 1
			for _, tr := range tl.Tracks {
				id = max(id, tr.ID+1)
			}
			tl.Tracks = append(tl.Tracks, showfile.Track{ID: id, Name: string(ev.Track), Kind: ev.Track, Clips: []showfile.Clip{}})
			ti = len(tl.Tracks) - 1
		}
		tl.Tracks[ti].Clips = append(tl.Tracks[ti].Clips, clip)
		nextClip++
		end = max(end, clip.EndMs())
	}
	for _, s := range tl.Sections {
		end = max(end, s.StartMs+s.DurationMs)
	}
	switch {
	case t.LengthBeats > 0:
		tl.DurationMs = max(ms(t.LengthBeats), end)
	case created && end > 0:
		tl.DurationMs = max(end, 1000) // a new timeline is as long as its content
	case end > tl.DurationMs:
		tl.DurationMs = end
	}
	verb := "updated"
	if created {
		verb = "created"
	}
	a.changes = append(a.changes, fmt.Sprintf("%s timeline %q (%d events, %d sections, %.0f BPM)", verb, tl.Name, len(t.Events), len(t.Sections), tl.BPM))
}
