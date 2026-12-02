package app

import (
	"fmt"
	"math"

	"lumenos/internal/showfile"
)

// TransformUpdate moves and/or rotates one fixture in the 3D visualizer.
type TransformUpdate struct {
	ID       int           `json:"id"`
	Position showfile.Vec3 `json:"position"` // metres
	Rotation showfile.Vec3 `json:"rotation"` // degrees, Euler XYZ
	// RiggingType is stored as given; empty clears it.
	RiggingType showfile.RiggingType `json:"riggingType"`
}

// SetFixtureTransform applies several 3D transform changes at once. Unknown
// fixtures or invalid values are rejected without changing anything.
// Rotations are normalised to (-180, 180] degrees.
func (s *PatchService) SetFixtureTransform(updates []TransformUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	s.c.mu.Lock()
	index := make(map[int]int, len(s.c.show.Patch))
	for i, p := range s.c.show.Patch {
		index[p.ID] = i
	}
	for _, u := range updates {
		if _, ok := index[u.ID]; !ok {
			s.c.mu.Unlock()
			return fmt.Errorf("fixture %d not patched", u.ID)
		}
		if !u.Position.Finite() || !u.Rotation.Finite() {
			s.c.mu.Unlock()
			return fmt.Errorf("fixture %d: invalid position or rotation", u.ID)
		}
		if !u.RiggingType.Valid() {
			s.c.mu.Unlock()
			return fmt.Errorf("fixture %d: unknown rigging type %q", u.ID, u.RiggingType)
		}
	}
	for _, u := range updates {
		p := &s.c.show.Patch[index[u.ID]]
		p.Position = showfile.Vec3{X: tidy(u.Position.X), Y: tidy(u.Position.Y), Z: tidy(u.Position.Z)}
		p.Rotation = showfile.Vec3{X: normDegrees(u.Rotation.X), Y: normDegrees(u.Rotation.Y), Z: normDegrees(u.Rotation.Z)}
		p.RiggingType = u.RiggingType
	}
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return nil
}

// GetStage returns the stage / room configuration of the show.
func (s *PatchService) GetStage() showfile.Stage {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	st := s.c.show.Stage
	st.Trusses = append([]showfile.Truss{}, st.Trusses...)
	st.POIs = append([]showfile.POI{}, st.POIs...)
	return st
}

// SetStage replaces the stage configuration (dimensions, haze, trusses).
// Trusses with ID 0 get the next free ID. Returns the stored stage.
func (s *PatchService) SetStage(st showfile.Stage) (showfile.Stage, error) {
	if st.Trusses == nil {
		st.Trusses = []showfile.Truss{}
	}
	st.Trusses = append([]showfile.Truss{}, st.Trusses...)
	next := 0
	for _, t := range st.Trusses {
		next = max(next, t.ID)
	}
	for i := range st.Trusses {
		if st.Trusses[i].ID == 0 {
			next++
			st.Trusses[i].ID = next
		}
	}
	if st.POIs == nil {
		st.POIs = []showfile.POI{}
	}
	st.POIs = append([]showfile.POI{}, st.POIs...)
	nextPOI := nextID(st.POIs, func(p showfile.POI) int { return p.ID })
	for i := range st.POIs {
		if st.POIs[i].ID == 0 {
			st.POIs[i].ID = nextPOI
			nextPOI++
		}
	}
	if err := st.Validate(); err != nil {
		return showfile.Stage{}, err
	}
	s.c.mu.Lock()
	s.c.show.Stage = st
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return st, nil
}

// SetStageDimensions changes only the stage size (metres), keeping haze and
// trusses.
func (s *PatchService) SetStageDimensions(width, depth, height float64) (showfile.Stage, error) {
	st := s.GetStage()
	st.Width, st.Depth, st.Height = width, depth, height
	return s.SetStage(st)
}

// autoRigLocked gives fixtures without a 3D place one of the default rig
// positions (see showfile.AutoRig) that is not taken yet.
func (c *Console) autoRigLocked(fixtures []showfile.PatchedFixture) {
	taken := map[showfile.Vec3]bool{}
	for _, p := range c.show.Patch {
		taken[p.Position] = true
	}
	// A large total keeps the slots independent of how many are added.
	const grid = 1 << 16
	n := 0
	for i := range fixtures {
		for {
			pos, rot, rig := showfile.AutoRig(c.show.Stage, n, grid)
			n++
			if !taken[pos] {
				fixtures[i].Position, fixtures[i].Rotation, fixtures[i].RiggingType = pos, rot, rig
				taken[pos] = true
				break
			}
		}
	}
}

// tidy rounds to millimetres so floats stay readable in the show file.
func tidy(v float64) float64 { return math.Round(v*1000)/1000 + 0 }

// normDegrees maps an angle to (-180, 180], rounded to 1/1000 degree.
func normDegrees(a float64) float64 {
	a = math.Mod(a, 360)
	if a <= -180 {
		a += 360
	} else if a > 180 {
		a -= 360
	}
	return tidy(a)
}
