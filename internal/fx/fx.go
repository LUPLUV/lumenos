// Package fx implements BPM-synchronised parametric effects (dimmer waves,
// colour chases, pan/tilt circles and sweeps, strobe pulses). Effects are
// compiled once per rig and evaluated on the render goroutine.
package fx

import (
	"errors"
	"math"

	"lumenos/internal/kinematics"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// MaxRadius is the pan/tilt circle / sweep radius at Size 1, in degrees.
const MaxRadius = 60

// StrobeDuty is the share of a strobe pulse cycle the light is on.
const StrobeDuty = 0.2

// Instance is a compiled effect.
type Instance struct {
	Spec     showfile.EffectSpec
	IDs      []int
	cells    []int // -1 = whole fixture, >= 0 = 0-based pixel cell index
	profiles []*programmer.Profile
	phases   []float64
	level    []float64    // intensity level per fixture/cell (base dimmer)
	center   [][2]float64 // pan/tilt centre per fixture
	colors   [][3]float64
}

// Compile resolves an effect against a rig. ids overrides the effect's
// fixture set when non-nil. base carries per-fixture values the effect builds
// on: the dimmer scales intensity effects (and colour chases on fixtures
// without a dimmer channel), pan/tilt is the centre of movement effects.
func Compile(spec showfile.EffectSpec, rig *programmer.Rig, ids []int, base map[int]programmer.Values) (*Instance, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	if ids == nil {
		ids = rig.Resolve(spec.Fixtures)
	}
	in := &Instance{Spec: spec}
	canPerCell := spec.PerCell && (spec.Type == showfile.EffectColorChase || spec.Type == showfile.EffectDimmerWave || spec.Type == showfile.EffectStrobePulse)
	var points []kinematics.Point
	for _, id := range ids {
		p, ok := rig.Profiles[id]
		if !ok || !supports(spec.Type, p) {
			continue
		}
		if canPerCell && p.CellCount() > 1 {
			for c := 0; c < p.CellCount(); c++ {
				in.IDs = append(in.IDs, id)
				in.cells = append(in.cells, c)
				in.profiles = append(in.profiles, p)
				points = append(points, kinematics.Point{ID: id*1000 + c, Pos: p.CellPosition(c)})
			}
			continue
		}
		in.IDs = append(in.IDs, id)
		in.cells = append(in.cells, -1)
		in.profiles = append(in.profiles, p)
		points = append(points, kinematics.Point{ID: id, Pos: p.Position})
	}
	if len(in.IDs) == 0 {
		return nil, errors.New("no fixture in the effect can perform it")
	}
	mode := kinematics.Axis(spec.PhaseMode)
	if mode == "" {
		mode = kinematics.AxisIndex
	}
	in.phases = kinematics.Phases(points, mode, rig.Center)

	var centerPoint [3]float64
	hasCenter := false
	if spec.Center != nil {
		centerPoint, hasCenter = rig.TargetPoint(spec.Center)
	}
	in.level = make([]float64, len(in.IDs))
	in.center = make([][2]float64, len(in.IDs))
	for i, id := range in.IDs {
		b := base[id]
		in.level[i] = 1
		if b.Is(programmer.AttrDimmer) {
			in.level[i] = b.Dimmer
		}
		in.center[i] = [2]float64{0.5, 0.5}
		switch {
		case b.Is(programmer.AttrPanTilt):
			in.center[i] = [2]float64{b.Pan, b.Tilt}
		case hasCenter:
			pan, tilt := kinematics.CalculatePanTilt(in.profiles[i].Mount, centerPoint)
			in.center[i] = [2]float64{pan, tilt}
		}
	}
	for _, c := range spec.Colors {
		r, g, b, _ := showfile.ParseHex(c)
		in.colors = append(in.colors, [3]float64{r, g, b})
	}
	return in, nil
}

func supports(t showfile.EffectType, p *programmer.Profile) bool {
	switch t {
	case showfile.EffectColorChase:
		return p.Supports(programmer.AttrColor)
	case showfile.EffectPanTiltCircle, showfile.EffectPanTiltSweep:
		return p.Supports(programmer.AttrPanTilt)
	}
	return p.Supports(programmer.AttrDimmer)
}

// Wave evaluates a waveform at phase x ∈ [0, 1). Every shape starts at 0.
func Wave(w showfile.Waveform, x float64) float64 {
	switch w {
	case showfile.WaveSaw:
		return x
	case showfile.WaveSquare:
		if x < 0.5 {
			return 1
		}
		return 0
	case showfile.WavePulse:
		if x < 0.15 {
			return 1
		}
		return 0
	case showfile.WaveTriangle:
		return 1 - math.Abs(2*x-1)
	}
	return 0.5 - 0.5*math.Cos(2*math.Pi*x) // sine
}

func frac(x float64) float64 { return x - math.Floor(x) }

// Phase returns the cycle position (0..1) of fixture i at beat.
func (in *Instance) Phase(i int, beat float64) float64 {
	return frac(beat/in.Spec.SpeedBeats - in.phases[i]*in.Spec.PhaseSpread)
}

// Eval computes the effect at a beat position and calls emit with the
// values of every fixture. v is reused between calls; copy it to keep it.
func (in *Instance) Eval(beat float64, emit func(id int, prof *programmer.Profile, v *programmer.Values)) {
	in.EvalCells(beat, func(id int, _ int, prof *programmer.Profile, v *programmer.Values) {
		emit(id, prof, v)
	})
}

// EvalCells evaluates the effect per fixture (cell == -1) or per pixel cell (cell >= 0).
func (in *Instance) EvalCells(beat float64, emit func(id int, cell int, prof *programmer.Profile, v *programmer.Values)) {
	var v programmer.Values
	s := &in.Spec
	for i, id := range in.IDs {
		x := in.Phase(i, beat)
		cell := -1
		if i < len(in.cells) {
			cell = in.cells[i]
		}
		v = programmer.Values{}
		switch s.Type {
		case showfile.EffectDimmerWave:
			v.Dimmer = in.level[i] * ((1 - s.Size) + s.Size*Wave(s.Waveform, x))
			v.Set(programmer.AttrDimmer)
		case showfile.EffectStrobePulse:
			if x < StrobeDuty {
				v.Dimmer = in.level[i] * s.Size
			}
			v.Set(programmer.AttrDimmer)
		case showfile.EffectColorChase:
			c := in.colors[int(x*float64(len(in.colors)))%len(in.colors)]
			v.R, v.G, v.B = c[0], c[1], c[2]
			v.Set(programmer.AttrColor)
			if in.profiles[i].VirtualDimmer() || cell >= 0 {
				v.Dimmer = in.level[i]
				v.Set(programmer.AttrDimmer)
			}
		case showfile.EffectPanTiltCircle, showfile.EffectPanTiltSweep:
			m := in.profiles[i].Mount
			r := s.Size * MaxRadius
			a := 2 * math.Pi * x
			c := in.center[i]
			if s.Type == showfile.EffectPanTiltCircle {
				v.Pan = c[0] + r*math.Cos(a)/m.PanRange
				v.Tilt = c[1] + r*math.Sin(a)/m.TiltRange
			} else {
				v.Pan = c[0] + r*math.Sin(a)/m.PanRange
				v.Tilt = c[1]
			}
			v.Pan, v.Tilt = clamp01(v.Pan), clamp01(v.Tilt)
			v.Set(programmer.AttrPanTilt)
		}
		emit(id, cell, in.profiles[i], &v)
	}
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }
