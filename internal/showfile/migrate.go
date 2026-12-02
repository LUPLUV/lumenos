package showfile

import "slices"

// migrateV1 upgrades a decoded schema 1 show to schema 2: it adds the default
// stage and gives every fixture a 3D place. Fixtures that were on the 2D plot
// keep their plot position (plot Y = downstage = 3D Z) and hang from the
// truss height; the others are rigged automatically.
func migrateV1(s *Show) {
	s.Stage = DefaultStage()
	trim := s.Stage.Trusses[0].Center.Y
	unplaced := 0
	for _, p := range s.Patch {
		if p.Layout == nil {
			unplaced++
		}
	}
	n := 0
	for i := range s.Patch {
		p := &s.Patch[i]
		if p.Layout != nil {
			p.Position = Vec3{X: p.Layout.X, Y: trim, Z: p.Layout.Y}
			p.Rotation = Vec3{X: 180}
			p.RiggingType = RiggingTruss
			continue
		}
		p.Position, p.Rotation, p.RiggingType = AutoRig(s.Stage, n, unplaced)
		n++
	}
}

// migrateV2 upgrades a schema 2 show to schema 3: points of interest, group
// tags, global BPM and an empty timeline list. Presets keep their raw values.
func migrateV2(s *Show) {
	if s.Stage.POIs == nil {
		s.Stage.POIs = DefaultPOIs(s.Stage)
	}
	if s.BPM == 0 {
		s.BPM = DefaultBPM
	}
}

// applyDefaults normalises a decoded document: nil slices become empty
// (stable JSON and fewer nil checks) and missing values get defaults.
func (s *Show) applyDefaults() {
	s.Stage.applyDefaults()
	if s.BPM == 0 {
		s.BPM = DefaultBPM
	}
	for i := range s.Groups {
		g := &s.Groups[i]
		if g.FixtureIDs == nil {
			g.FixtureIDs = []int{}
		}
		if g.Tags == nil {
			g.Tags = []string{}
		}
		g.Tags = normaliseTags(g.Tags)
	}
	for i := range s.Presets {
		p := &s.Presets[i]
		if p.Fixtures == nil {
			p.Fixtures = []FixtureLook{}
		}
		if p.Values == nil {
			p.Values = []PresetValue{}
		}
	}
	if s.Timelines == nil {
		s.Timelines = []Timeline{}
	}
	for i := range s.Timelines {
		t := &s.Timelines[i]
		if t.Sections == nil {
			t.Sections = []Section{}
		}
		if t.Tracks == nil {
			t.Tracks = []Track{}
		}
		for j := range t.Tracks {
			if t.Tracks[j].Clips == nil {
				t.Tracks[j].Clips = []Clip{}
			}
		}
	}
}

// normaliseTags lower-cases, trims and de-duplicates tags, keeping order.
func normaliseTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = normaliseTag(t)
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
