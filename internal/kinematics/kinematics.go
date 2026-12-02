// Package kinematics converts between 3D stage space and moving-head
// pan/tilt, and orders fixtures spatially for effects.
//
// Conventions (shared with the 3D visualizer):
//   - World: metres, X right (seen from the audience), Y up, Z towards the
//     audience. See showfile.Vec3.
//   - A fixture's mounting rotation is an Euler rotation in degrees, order
//     XYZ (three.js), i.e. R = Rx · Ry · Rz.
//   - In fixture space the yoke turns around +Y by the pan angle, the head
//     then tilts around the yoke's +X by the tilt angle, and at pan = tilt = 0
//     the beam points along +Y (away from the base). DMX 0.5 is angle 0; the
//     full DMX range covers PanRange / TiltRange degrees.
package kinematics

import (
	"math"

	"lumenos/internal/showfile"
)

// HeadPivot is the height of the tilt axis above the mounting point of the
// moving-head model in the visualizer (base 0.12 m + yoke 0.26 m).
const HeadPivot = 0.38

// Mount describes where a fixture hangs and how it moves.
type Mount struct {
	Position  [3]float64 // metres
	Rotation  [3]float64 // degrees, Euler XYZ
	PanRange  float64    // degrees over the full DMX range
	TiltRange float64    // degrees over the full DMX range
	// PivotOffset is the distance of the tilt axis from the mounting point
	// along the fixture's +Y axis (metres).
	PivotOffset float64
}

// MountOf builds a Mount from a patched fixture and its movement ranges.
func MountOf(p showfile.PatchedFixture, panRange, tiltRange float64) Mount {
	return Mount{
		Position:    [3]float64{p.Position.X, p.Position.Y, p.Position.Z},
		Rotation:    [3]float64{p.Rotation.X, p.Rotation.Y, p.Rotation.Z},
		PanRange:    panRange,
		TiltRange:   tiltRange,
		PivotOffset: HeadPivot,
	}
}

type mat3 [3][3]float64

func (m mat3) mul(o mat3) mat3 {
	var r mat3
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				r[i][j] += m[i][k] * o[k][j]
			}
		}
	}
	return r
}

func (m mat3) apply(v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

// applyT multiplies by the transpose (= inverse for rotations).
func (m mat3) applyT(v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[1][0]*v[1] + m[2][0]*v[2],
		m[0][1]*v[0] + m[1][1]*v[1] + m[2][1]*v[2],
		m[0][2]*v[0] + m[1][2]*v[1] + m[2][2]*v[2],
	}
}

const deg = math.Pi / 180

// rotation returns R = Rx · Ry · Rz for Euler XYZ angles in degrees.
func rotation(r [3]float64) mat3 {
	sa, ca := math.Sincos(r[0] * deg)
	sb, cb := math.Sincos(r[1] * deg)
	sc, cc := math.Sincos(r[2] * deg)
	rx := mat3{{1, 0, 0}, {0, ca, -sa}, {0, sa, ca}}
	ry := mat3{{cb, 0, sb}, {0, 1, 0}, {-sb, 0, cb}}
	rz := mat3{{cc, -sc, 0}, {sc, cc, 0}, {0, 0, 1}}
	return rx.mul(ry).mul(rz)
}

// Pivot returns the world position of the tilt axis.
func (f Mount) Pivot() [3]float64 {
	up := rotation(f.Rotation).apply([3]float64{0, f.PivotOffset, 0})
	return [3]float64{f.Position[0] + up[0], f.Position[1] + up[1], f.Position[2] + up[2]}
}

// BeamDirection returns the world-space unit beam direction for normalised
// pan/tilt values (forward kinematics).
func BeamDirection(f Mount, panNorm, tiltNorm float64) [3]float64 {
	p := (panNorm - 0.5) * f.PanRange * deg
	t := (tiltNorm - 0.5) * f.TiltRange * deg
	sp, cp := math.Sincos(p)
	st, ct := math.Sincos(t)
	return rotation(f.Rotation).apply([3]float64{st * sp, ct, st * cp})
}

// CalculatePanTilt returns the normalised pan/tilt (0..1) that aims the
// fixture's beam exactly at target. Of the possible solutions the one closest
// to the DMX centre is used; targets outside the movement range are clamped.
func CalculatePanTilt(f Mount, target [3]float64) (panNorm, tiltNorm float64) {
	s, _ := Aim(f, target, 0.5, 0.5)
	return s.Pan, s.Tilt
}

// Solution is the result of Aim.
type Solution struct {
	Pan, Tilt float64 // normalised 0..1
	// Reachable is false when the target lies outside the movement range
	// (the values are then clamped to the nearest end stop).
	Reachable bool
}

// Aim computes pan/tilt for target, preferring the solution closest to the
// given current position (normalised) so moving heads don't swing through a
// full turn when an equivalent position is nearby. The second result is false
// when the target coincides with the pivot.
func Aim(f Mount, target [3]float64, preferPan, preferTilt float64) (Solution, bool) {
	piv := f.Pivot()
	d := [3]float64{target[0] - piv[0], target[1] - piv[1], target[2] - piv[2]}
	n := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if n < 1e-9 || f.PanRange <= 0 || f.TiltRange <= 0 {
		return Solution{Pan: preferPan, Tilt: preferTilt, Reachable: false}, false
	}
	v := rotation(f.Rotation).applyT([3]float64{d[0] / n, d[1] / n, d[2] / n})

	prefP := (preferPan - 0.5) * f.PanRange * deg
	prefT := (preferTilt - 0.5) * f.TiltRange * deg
	t0 := math.Acos(math.Max(-1, math.Min(1, v[1])))
	p0 := math.Atan2(v[0], v[2])
	if math.Abs(math.Sin(t0)) < 1e-9 {
		p0 = prefP // straight along the axis: pan is free, keep the current one
	}
	halfP, halfT := f.PanRange*deg/2, f.TiltRange*deg/2
	const eps = 1e-9

	best, bestCost, found := [2]float64{}, math.Inf(1), false
	for _, base := range [][2]float64{{p0, t0}, {p0 + math.Pi, -t0}} {
		for k := -3; k <= 3; k++ {
			p := base[0] + float64(k)*2*math.Pi
			t := base[1]
			if math.Abs(p) > halfP+eps || math.Abs(t) > halfT+eps {
				continue
			}
			cost := math.Abs(p-prefP) + 0.5*math.Abs(t-prefT)
			if cost < bestCost {
				best, bestCost, found = [2]float64{p, t}, cost, true
			}
		}
	}
	if !found {
		// Unreachable: clamp the solution with the smallest tilt overshoot.
		p := math.Max(-halfP, math.Min(halfP, p0))
		t := math.Max(-halfT, math.Min(halfT, t0))
		return Solution{Pan: p/(f.PanRange*deg) + 0.5, Tilt: t/(f.TiltRange*deg) + 0.5}, true
	}
	return Solution{
		Pan:       clamp01(best[0]/(f.PanRange*deg) + 0.5),
		Tilt:      clamp01(best[1]/(f.TiltRange*deg) + 0.5),
		Reachable: true,
	}, true
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }
