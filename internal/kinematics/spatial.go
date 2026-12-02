package kinematics

import (
	"math"
	"sort"
)

// Axis selects a spatial ordering.
type Axis string

const (
	AxisX      Axis = "x"      // left → right (seen from the audience)
	AxisY      Axis = "y"      // bottom → top
	AxisZ      Axis = "z"      // upstage → downstage
	AxisRadial Axis = "radial" // from Center outwards
	AxisIndex  Axis = "index"  // keep the given order
)

// Point is a fixture's position for spatial sorting.
type Point struct {
	ID  int
	Pos [3]float64
}

func coord(p Point, axis Axis, center [3]float64) float64 {
	switch axis {
	case AxisX:
		return p.Pos[0]
	case AxisY:
		return p.Pos[1]
	case AxisZ:
		return p.Pos[2]
	case AxisRadial:
		dx, dy, dz := p.Pos[0]-center[0], p.Pos[1]-center[1], p.Pos[2]-center[2]
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	}
	return 0
}

// Sort returns the fixture IDs ordered along axis (stable: equal
// coordinates keep their input order). AxisIndex returns the input order.
func Sort(points []Point, axis Axis, center [3]float64) []int {
	idx := make([]int, len(points))
	for i := range idx {
		idx[i] = i
	}
	if axis != AxisIndex {
		sort.SliceStable(idx, func(a, b int) bool {
			return coord(points[idx[a]], axis, center) < coord(points[idx[b]], axis, center)-1e-9
		})
	}
	out := make([]int, len(points))
	for i, j := range idx {
		out[i] = points[j].ID
	}
	return out
}

// Phases maps every point to a phase 0..1 for wave effects:
//   - AxisIndex: i / n in the given order (a full cycle is shared evenly),
//   - other axes: the normalised coordinate (min → 0, max → (n-1)/n), so
//     fixtures at the same place stay in sync, spacing is respected, and
//     evenly spaced fixtures get the same phases as in index order.
//
// A single fixture, or all at the same coordinate, get phase 0.
func Phases(points []Point, axis Axis, center [3]float64) []float64 {
	out := make([]float64, len(points))
	n := len(points)
	if n < 2 {
		return out
	}
	if axis == AxisIndex || axis == "" {
		for i := range out {
			out[i] = float64(i) / float64(n)
		}
		return out
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range points {
		c := coord(p, axis, center)
		lo, hi = math.Min(lo, c), math.Max(hi, c)
	}
	if hi-lo < 1e-9 {
		return out
	}
	scale := float64(n-1) / float64(n)
	for i, p := range points {
		out[i] = (coord(p, axis, center) - lo) / (hi - lo) * scale
	}
	return out
}
