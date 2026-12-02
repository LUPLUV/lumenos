package kinematics

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
)

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func angle(a, b [3]float64) float64 {
	na := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	nb := math.Sqrt(b[0]*b[0] + b[1]*b[1] + b[2]*b[2])
	dot := (a[0]*b[0] + a[1]*b[1] + a[2]*b[2]) / (na * nb)
	return math.Acos(math.Max(-1, math.Min(1, dot)))
}

func TestForwardKinematicsConventions(t *testing.T) {
	standing := Mount{PanRange: 540, TiltRange: 270, PivotOffset: HeadPivot}
	// Centre position: beam straight up along +Y.
	if d := BeamDirection(standing, 0.5, 0.5); angle(d, [3]float64{0, 1, 0}) > 1e-12 {
		t.Errorf("centre = %v", d)
	}
	// Positive tilt at pan 0 leans towards +Z (head turns around +X).
	tilt90 := 0.5 + 90.0/270
	if d := BeamDirection(standing, 0.5, tilt90); angle(d, [3]float64{0, 0, 1}) > 1e-12 {
		t.Errorf("tilt +90 = %v", d)
	}
	// Pan +90° then tilt +90°: towards +X.
	pan90 := 0.5 + 90.0/540
	if d := BeamDirection(standing, pan90, tilt90); angle(d, [3]float64{1, 0, 0}) > 1e-12 {
		t.Errorf("pan +90 tilt +90 = %v", d)
	}
	// Hung upside down: the centre points straight down.
	hung := standing
	hung.Rotation = [3]float64{180, 0, 0}
	if d := BeamDirection(hung, 0.5, 0.5); angle(d, [3]float64{0, -1, 0}) > 1e-12 {
		t.Errorf("hung centre = %v", d)
	}
	// The pivot of a hung head is below the clamp.
	hung.Position = [3]float64{0, 5, 0}
	if p := hung.Pivot(); math.Abs(p[1]-(5-HeadPivot)) > 1e-12 {
		t.Errorf("hung pivot = %v", p)
	}
}

func TestCalculatePanTiltHitsTarget(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 2000; i++ {
		f := Mount{
			Position:    [3]float64{rng.Float64()*10 - 5, rng.Float64() * 6, -rng.Float64() * 6},
			Rotation:    [3]float64{rng.Float64()*360 - 180, rng.Float64()*360 - 180, rng.Float64()*360 - 180},
			PanRange:    540,
			TiltRange:   270,
			PivotOffset: HeadPivot,
		}
		target := [3]float64{rng.Float64()*20 - 10, rng.Float64()*8 - 2, rng.Float64()*20 - 10}
		s, ok := Aim(f, target, rng.Float64(), rng.Float64())
		if !ok {
			continue
		}
		if s.Pan < 0 || s.Pan > 1 || s.Tilt < 0 || s.Tilt > 1 {
			t.Fatalf("case %d: out of range %+v", i, s)
		}
		if !s.Reachable {
			// ±135° tilt can't point into the fixture's own base: only
			// directions within 45° of the fixture's -Y may be unreachable.
			axis := rotation(f.Rotation).apply([3]float64{0, 1, 0})
			if a := angle(sub(target, f.Pivot()), axis); a < 135*deg-1e-9 {
				t.Fatalf("case %d: unreachable at %.1f° from the fixture axis", i, a/deg)
			}
			continue
		}
		got := BeamDirection(f, s.Pan, s.Tilt)
		want := sub(target, f.Pivot())
		if a := angle(got, want); a > 1e-6 {
			t.Fatalf("case %d: aim error %.3g rad (mount %+v target %v sol %+v)", i, a, f, target, s)
		}
	}
}

func TestAimPrefersNearbySolution(t *testing.T) {
	f := Mount{Position: [3]float64{0, 5, 0}, Rotation: [3]float64{180, 0, 0}, PanRange: 540, TiltRange: 270, PivotOffset: HeadPivot}
	target := [3]float64{3, 0, 2}
	near := func(pref float64) Solution {
		s, _ := Aim(f, target, pref, 0.5)
		return s
	}
	// 540° of pan: the same direction exists at pan p and p ± 360°.
	a, b := near(0.05), near(0.95)
	if math.Abs(a.Pan-b.Pan) < 0.5 {
		t.Errorf("expected different pan solutions, got %.3f and %.3f", a.Pan, b.Pan)
	}
	for _, s := range []Solution{a, b} {
		if ang := angle(BeamDirection(f, s.Pan, s.Tilt), sub(target, f.Pivot())); ang > 1e-6 {
			t.Errorf("solution %+v misses by %g", s, ang)
		}
	}
	// The spec signature prefers the centre.
	p, tl := CalculatePanTilt(f, target)
	if ang := angle(BeamDirection(f, p, tl), sub(target, f.Pivot())); ang > 1e-6 {
		t.Errorf("CalculatePanTilt misses by %g", ang)
	}
	if math.Abs(p-0.5) > 1.0/3 {
		t.Errorf("CalculatePanTilt pan %.3f not the central solution", p)
	}
}

func TestAimUnreachableClamps(t *testing.T) {
	// Tilt range of only 90° on a standing fixture: a target below the
	// horizon can't be reached.
	f := Mount{PanRange: 540, TiltRange: 90, PivotOffset: HeadPivot}
	s, ok := Aim(f, [3]float64{0, -5, 1}, 0.5, 0.5)
	if !ok || s.Reachable || s.Tilt < 0 || s.Tilt > 1 {
		t.Errorf("unreachable = %+v ok=%v", s, ok)
	}
	if _, ok := Aim(f, f.Pivot(), 0.5, 0.5); ok {
		t.Error("target at the pivot must not be aimable")
	}
}

func TestSpatialSortAndPhases(t *testing.T) {
	pts := []Point{
		{ID: 1, Pos: [3]float64{2, 0, -1}},
		{ID: 2, Pos: [3]float64{-2, 1, -3}},
		{ID: 3, Pos: [3]float64{0, 2, -2}},
		{ID: 4, Pos: [3]float64{0, 3, -2}},
	}
	c := [3]float64{0, 0, -2}
	if got := Sort(pts, AxisX, c); !reflect.DeepEqual(got, []int{2, 3, 4, 1}) {
		t.Errorf("x = %v", got)
	}
	if got := Sort(pts, AxisZ, c); !reflect.DeepEqual(got, []int{2, 3, 4, 1}) {
		t.Errorf("z = %v", got)
	}
	if got := Sort(pts, AxisY, c); !reflect.DeepEqual(got, []int{1, 2, 3, 4}) {
		t.Errorf("y = %v", got)
	}
	if got := Sort(pts, AxisRadial, c); !reflect.DeepEqual(got, []int{3, 1, 2, 4}) {
		t.Errorf("radial = %v", got)
	}
	if got := Sort(pts, AxisIndex, c); !reflect.DeepEqual(got, []int{1, 2, 3, 4}) {
		t.Errorf("index = %v", got)
	}

	ph := Phases(pts, AxisX, c)
	want := []float64{0.75, 0, 0.375, 0.375}
	for i := range ph {
		if math.Abs(ph[i]-want[i]) > 1e-12 {
			t.Errorf("x phases = %v, want %v", ph, want)
			break
		}
	}
	if ph := Phases(pts, AxisIndex, c); !reflect.DeepEqual(ph, []float64{0, 0.25, 0.5, 0.75}) {
		t.Errorf("index phases = %v", ph)
	}
	if ph := Phases(pts[:1], AxisX, c); ph[0] != 0 {
		t.Errorf("single = %v", ph)
	}
}
