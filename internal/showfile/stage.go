package showfile

import (
	"errors"
	"fmt"
	"math"
)

// Vec3 is a point or an Euler rotation in the 3D visualizer.
//
// Positions are in metres, right-handed with Y up: X to the right as seen
// from the audience, Y up, Z towards the audience (downstage). The origin is downstage centre on the stage deck, so
// the deck covers X ∈ [-Width/2, Width/2], Z ∈ [-Depth, 0] at Y = 0.
// Rotations are in degrees.
type Vec3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Finite reports whether no component is NaN or ±Inf.
func (v Vec3) Finite() bool {
	for _, c := range [3]float64{v.X, v.Y, v.Z} {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return false
		}
	}
	return true
}

// RiggingType describes how a fixture is mounted.
type RiggingType string

const (
	RiggingFloor RiggingType = "floor"
	RiggingTruss RiggingType = "truss"
	RiggingStand RiggingType = "stand"
)

// Valid reports whether r is empty or one of the known rigging types.
func (r RiggingType) Valid() bool {
	switch r {
	case "", RiggingFloor, RiggingTruss, RiggingStand:
		return true
	}
	return false
}

// Truss is a rectangular 4-point truss frame ("box" rig), optionally carried
// by four ground-support towers at its corners.
type Truss struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	// Center of the frame; Y is the trim height (bottom chord) in metres.
	Center Vec3 `json:"center"`
	// Width (along X) and Depth (along Z) of the frame in metres.
	Width float64 `json:"width"`
	Depth float64 `json:"depth"`
	// Towers draws the four corner legs down to the deck.
	Towers bool `json:"towers"`
}

// Stage describes the performance space for the 3D visualizer.
type Stage struct {
	Width  float64 `json:"width"`  // along X, metres
	Depth  float64 `json:"depth"`  // along Z, metres
	Height float64 `json:"height"` // clear height above the deck, metres
	// Haze controls how visible beams are in the visualizer (0..1).
	Haze    float64 `json:"haze"`
	Trusses []Truss `json:"trusses"`
	// POIs are named points of interest that moving heads can aim at.
	POIs []POI `json:"pois"`
}

// POI is a stage point of interest ("Center Stage", "DJ Booth", …).
type POI struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Position Vec3   `json:"position"`
	// Color of the marker in the 3D view ("#rrggbb"), empty = default.
	Color string `json:"color,omitempty"`
}

// DefaultPOIs places the standard points of interest on a stage.
func DefaultPOIs(st Stage) []POI {
	w, d := st.Width, st.Depth
	return []POI{
		{ID: 1, Name: "Center Stage", Position: Vec3{X: 0, Y: 1, Z: tidy(-d / 2)}},
		{ID: 2, Name: "Downstage Center", Position: Vec3{X: 0, Y: 1, Z: -1}},
		{ID: 3, Name: "Upstage Center", Position: Vec3{X: 0, Y: 1, Z: tidy(-d + 0.75)}},
		{ID: 4, Name: "Left Wing", Position: Vec3{X: tidy(-w/2 + 0.75), Y: 1, Z: tidy(-d / 2)}},
		{ID: 5, Name: "Right Wing", Position: Vec3{X: tidy(w/2 - 0.75), Y: 1, Z: tidy(-d / 2)}},
		{ID: 6, Name: "DJ Booth", Position: Vec3{X: 0, Y: 1.2, Z: tidy(-d + 1.5)}},
		{ID: 7, Name: "Audience", Position: Vec3{X: 0, Y: 1.6, Z: 6}},
	}
}

// POI returns the point of interest with the given ID.
func (s *Stage) POI(id int) (POI, bool) {
	for _, p := range s.POIs {
		if p.ID == id {
			return p, true
		}
	}
	return POI{}, false
}

// Stage limits (metres).
const (
	MinStageSize = 1.0
	MaxStageSize = 200.0
	// TrussSize is the cross-section of the rendered box truss.
	TrussSize = 0.3
)

// DefaultStage is a 10 m × 6 m × 5 m stage with one 4-point truss and the
// default points of interest.
func DefaultStage() Stage {
	st := Stage{
		Width:  10,
		Depth:  6,
		Height: 5,
		Haze:   0.35,
		Trusses: []Truss{{
			ID:     1,
			Name:   "Main truss",
			Center: Vec3{X: 0, Y: 4.5, Z: -3},
			Width:  8,
			Depth:  4,
			Towers: true,
		}},
	}
	st.POIs = DefaultPOIs(st)
	return st
}

// applyDefaults fills dimensions missing from a decoded document.
func (s *Stage) applyDefaults() {
	d := DefaultStage()
	if s.Width == 0 {
		s.Width = d.Width
	}
	if s.Depth == 0 {
		s.Depth = d.Depth
	}
	if s.Height == 0 {
		s.Height = d.Height
	}
	if s.Trusses == nil {
		s.Trusses = []Truss{}
	}
	if s.POIs == nil {
		s.POIs = []POI{}
	}
}

// Validate checks the stage dimensions and trusses.
func (s *Stage) Validate() error {
	for name, v := range map[string]float64{"width": s.Width, "depth": s.Depth, "height": s.Height} {
		if math.IsNaN(v) || v < MinStageSize || v > MaxStageSize {
			return fmt.Errorf("stage %s must be %g–%g m", name, MinStageSize, MaxStageSize)
		}
	}
	if math.IsNaN(s.Haze) || s.Haze < 0 || s.Haze > 1 {
		return errors.New("stage haze must be 0–1")
	}
	ids := map[int]bool{}
	for _, t := range s.Trusses {
		if t.ID <= 0 || ids[t.ID] {
			return fmt.Errorf("truss %q has an invalid or duplicate id %d", t.Name, t.ID)
		}
		ids[t.ID] = true
		if !t.Center.Finite() || math.IsNaN(t.Width) || math.IsNaN(t.Depth) ||
			t.Width < TrussSize || t.Depth < TrussSize || t.Width > MaxStageSize || t.Depth > MaxStageSize {
			return fmt.Errorf("truss %q has invalid dimensions", t.Name)
		}
	}
	poiIDs := map[int]bool{}
	for _, p := range s.POIs {
		if p.ID <= 0 || poiIDs[p.ID] {
			return fmt.Errorf("point of interest %q has an invalid or duplicate id %d", p.Name, p.ID)
		}
		poiIDs[p.ID] = true
		if !p.Position.Finite() {
			return fmt.Errorf("point of interest %q has an invalid position", p.Name)
		}
		if p.Color != "" {
			if _, _, _, err := ParseHex(p.Color); err != nil {
				return fmt.Errorf("point of interest %q: %w", p.Name, err)
			}
		}
	}
	return nil
}

// AutoRigSpacing is the distance between fixtures placed by AutoRig.
const AutoRigSpacing = 0.75

// AutoRig returns a default 3D place for the n-th (0-based) fixture without
// one: hanging (clamped to the bottom chord) from the downstage bar of the
// first truss, or – without a
// truss – standing in rows on the deck. Rows are centred on the stage.
func AutoRig(st Stage, n, total int) (pos, rot Vec3, rig RiggingType) {
	if len(st.Trusses) > 0 {
		t := st.Trusses[0]
		perRow := max(1, int(t.Width/AutoRigSpacing))
		row, col := n/perRow, n%perRow
		inRow := min(perRow, total-row*perRow)
		x := t.Center.X + (float64(col)-float64(inRow-1)/2)*AutoRigSpacing
		// Further rows go to the upstage bar, then alternate between them.
		z := t.Center.Z + t.Depth/2
		if row%2 == 1 {
			z = t.Center.Z - t.Depth/2
		}
		return Vec3{X: tidy(x), Y: tidy(t.Center.Y), Z: tidy(z)}, Vec3{X: 180}, RiggingTruss
	}
	perRow := max(1, int(st.Width/AutoRigSpacing)-1)
	row, col := n/perRow, n%perRow
	inRow := min(perRow, total-row*perRow)
	x := (float64(col) - float64(inRow-1)/2) * AutoRigSpacing
	z := -0.5 - float64(row)*AutoRigSpacing
	return Vec3{X: tidy(x), Z: tidy(z)}, Vec3{}, RiggingFloor
}

// tidy rounds to millimetres so floats stay readable in the show file.
func tidy(v float64) float64 { return math.Round(v*1000)/1000 + 0 }
