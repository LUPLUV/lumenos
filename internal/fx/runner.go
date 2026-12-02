package fx

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"lumenos/internal/engine"
	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// Runner plays the programmer's live effects at the global tempo. It is an
// engine.Generator; configuration is swapped atomically.
type Runner struct {
	bpmBits  atomic.Uint64
	beatBits atomic.Uint64 // published beat position for the UI
	effects  atomic.Pointer[[]*Instance]

	// render goroutine only
	beat float64
	last time.Time
	acc  map[accumKey]*accum
}

type accumKey struct {
	id   int
	cell int
}

type accum struct {
	prof *programmer.Profile
	cell int
	v    programmer.Values
}

// NewRunner creates a runner at the given tempo.
func NewRunner(bpm float64) *Runner {
	r := &Runner{acc: map[accumKey]*accum{}}
	r.SetBPM(bpm)
	empty := []*Instance{}
	r.effects.Store(&empty)
	return r
}

// SetBPM changes the tempo; the beat position continues smoothly.
func (r *Runner) SetBPM(bpm float64) {
	bpm = math.Max(showfile.MinBPM, math.Min(showfile.MaxBPM, bpm))
	r.bpmBits.Store(math.Float64bits(bpm))
}

// BPM returns the tempo.
func (r *Runner) BPM() float64 { return math.Float64frombits(r.bpmBits.Load()) }

// Beat returns the current beat position (for beat indicators).
func (r *Runner) Beat() float64 { return math.Float64frombits(r.beatBits.Load()) }

// SetEffects compiles the live effects for a rig. Effects that can't run
// (no capable fixtures) are skipped.
func (r *Runner) SetEffects(runs []programmer.EffectRun, rig *programmer.Rig) {
	list := make([]*Instance, 0, len(runs))
	for _, run := range runs {
		if in, err := Compile(run.Spec, rig, run.FixtureIDs, run.Base); err == nil {
			list = append(list, in)
		}
	}
	r.effects.Store(&list)
}

// Generate implements engine.Generator.
func (r *Runner) Generate(now time.Time, out *engine.FrameWriter) {
	if !r.last.IsZero() {
		// A stalled loop must not make effects jump: cap the step at 1 s.
		dt := math.Min(now.Sub(r.last).Seconds(), 1)
		if dt > 0 {
			r.beat += dt * r.BPM() / 60
		}
	}
	r.last = now
	r.beatBits.Store(math.Float64bits(r.beat))

	effects := *r.effects.Load()
	if len(effects) == 0 {
		return
	}
	for _, a := range r.acc {
		a.v = programmer.Values{}
		a.prof = nil
	}
	for _, in := range effects {
		in.EvalCells(r.beat, func(id int, cell int, prof *programmer.Profile, v *programmer.Values) {
			k := accumKey{id: id, cell: cell}
			a := r.acc[k]
			if a == nil {
				a = &accum{cell: cell}
				r.acc[k] = a
			}
			a.prof = prof
			a.v.Mix(v, 1)
		})
	}
	for _, a := range r.acc {
		if a.prof == nil {
			continue
		}
		if a.cell >= 0 {
			a.prof.EncodeMasterDimmer(1, out.Set)
			a.prof.EncodeCell(a.cell, &a.v, out.Set)
		} else {
			a.prof.Encode(&a.v, out.Set)
		}
	}
}

// Tapper derives a tempo from taps.
type Tapper struct {
	mu   sync.Mutex
	taps []time.Time
}

// TapReset is the pause after which a new tap sequence starts.
const TapReset = 2 * time.Second

// Tap registers a tap and returns the tempo once at least two taps are known.
func (t *Tapper) Tap(now time.Time) (float64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.taps); n > 0 && now.Sub(t.taps[n-1]) > TapReset {
		t.taps = t.taps[:0]
	}
	t.taps = append(t.taps, now)
	if len(t.taps) > 8 {
		t.taps = t.taps[len(t.taps)-8:]
	}
	if len(t.taps) < 2 {
		return 0, false
	}
	avg := t.taps[len(t.taps)-1].Sub(t.taps[0]).Seconds() / float64(len(t.taps)-1)
	if avg <= 0 {
		return 0, false
	}
	bpm := math.Round(600/avg) / 10
	return math.Max(showfile.MinBPM, math.Min(showfile.MaxBPM, bpm)), true
}
