package programmer

import (
	"slices"
	"sort"

	"lumenos/internal/fixture"
	"lumenos/internal/kinematics"
	"lumenos/internal/showfile"
)

// Library resolves fixture definitions (implemented by fixture.Library).
type Library interface {
	Get(id string) (*fixture.FixtureDefinition, bool)
}

// Rig is an immutable, resolved view of the show for real-time use: fixture
// profiles, groups, tags and points of interest. A new Rig is built whenever
// the show changes; consumers swap it atomically.
type Rig struct {
	Profiles map[int]*Profile
	// IDs lists all fixtures with a profile, ascending.
	IDs    []int
	Groups map[int][]int
	// Tags maps a tag to the fixtures of all groups carrying it (in group
	// order, first occurrence wins).
	Tags  map[string][]int
	POIs  map[int][3]float64
	Stage showfile.Stage
	// Center is the middle of the stage at head height (for radial phases).
	Center [3]float64
}

// NewRig builds a rig from a show. Fixtures with unknown types are skipped.
func NewRig(show *showfile.Show, lib Library) *Rig {
	r := &Rig{
		Profiles: map[int]*Profile{},
		Groups:   map[int][]int{},
		Tags:     map[string][]int{},
		POIs:     map[int][3]float64{},
		Stage:    show.Stage,
		Center:   [3]float64{0, 1, -show.Stage.Depth / 2},
	}
	for _, p := range show.Patch {
		def, ok := lib.Get(p.DefinitionID)
		if !ok {
			continue
		}
		mode, ok := def.Mode(p.Mode)
		if !ok {
			continue
		}
		r.Profiles[p.ID] = NewProfile(p, def, mode)
		r.IDs = append(r.IDs, p.ID)
	}
	sort.Ints(r.IDs)
	for _, g := range show.Groups {
		ids := make([]int, 0, len(g.FixtureIDs))
		for _, id := range g.FixtureIDs {
			if _, ok := r.Profiles[id]; ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		r.Groups[g.ID] = ids
		for _, tag := range g.Tags {
			for _, id := range ids {
				if !slices.Contains(r.Tags[tag], id) {
					r.Tags[tag] = append(r.Tags[tag], id)
				}
			}
		}
	}
	for _, p := range show.Stage.POIs {
		r.POIs[p.ID] = [3]float64{p.Position.X, p.Position.Y, p.Position.Z}
	}
	return r
}

// Resolve returns the fixtures a set addresses, in a stable order: group
// order, then tag order, then explicit IDs. An empty set means all fixtures.
func (r *Rig) Resolve(fs showfile.FixtureSet) []int {
	if fs.IsAll() {
		return slices.Clone(r.IDs)
	}
	var out []int
	add := func(ids []int) {
		for _, id := range ids {
			if _, ok := r.Profiles[id]; ok && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	if fs.GroupID != 0 {
		add(r.Groups[fs.GroupID])
	}
	if fs.Tag != "" {
		add(r.Tags[showfile.NormaliseTags([]string{fs.Tag})[0]])
	}
	add(fs.FixtureIDs)
	return out
}

// TargetPoint resolves a target to world coordinates.
func (r *Rig) TargetPoint(t *showfile.Target) ([3]float64, bool) {
	if t == nil {
		return [3]float64{}, false
	}
	if t.Point != nil {
		return [3]float64{t.Point.X, t.Point.Y, t.Point.Z}, true
	}
	p, ok := r.POIs[t.POI]
	return p, ok
}

// ResolveLook converts a look into numeric values for one fixture. Targets
// are aimed with kinematics, preferring the solution nearest to
// (preferPan, preferTilt). Attributes the look doesn't set stay unset.
func (r *Rig) ResolveLook(id int, l *showfile.Look, preferPan, preferTilt float64) Values {
	var v Values
	if l == nil {
		return v
	}
	if l.Dimmer != nil {
		v.Dimmer = *l.Dimmer
		v.Set(AttrDimmer)
	}
	if l.Color != nil {
		if cr, cg, cb, err := showfile.ParseHex(*l.Color); err == nil {
			v.R, v.G, v.B = cr, cg, cb
			v.Set(AttrColor)
		}
	} else if l.CCT != nil {
		v.R, v.G, v.B = CCTToRGB(*l.CCT)
		v.Set(AttrColor)
	}
	if l.Target != nil {
		if p, ok := r.Profiles[id]; ok && p.Supports(AttrPanTilt) {
			if pt, ok := r.TargetPoint(l.Target); ok {
				if s, ok := kinematics.Aim(p.Mount, pt, preferPan, preferTilt); ok {
					v.Pan, v.Tilt = s.Pan, s.Tilt
					v.Set(AttrPanTilt)
				}
			}
		}
	} else if l.Pan != nil || l.Tilt != nil {
		v.Pan, v.Tilt = 0.5, 0.5
		if l.Pan != nil {
			v.Pan = *l.Pan
		}
		if l.Tilt != nil {
			v.Tilt = *l.Tilt
		}
		v.Set(AttrPanTilt)
	}
	opt := func(src *float64, dst *float64, a Attr) {
		if src != nil {
			*dst = *src
			v.Set(a)
		}
	}
	opt(l.Zoom, &v.Zoom, AttrZoom)
	opt(l.Focus, &v.Focus, AttrFocus)
	opt(l.Iris, &v.Iris, AttrIris)
	opt(l.Frost, &v.Frost, AttrFrost)
	opt(l.Strobe, &v.Strobe, AttrStrobe)
	opt(l.Gobo, &v.Gobo, AttrGobo)
	return v
}

// Points returns kinematics points for spatial sorting.
func (r *Rig) Points(ids []int) []kinematics.Point {
	out := make([]kinematics.Point, 0, len(ids))
	for _, id := range ids {
		if p, ok := r.Profiles[id]; ok {
			out = append(out, kinematics.Point{ID: id, Pos: p.Position})
		}
	}
	return out
}
