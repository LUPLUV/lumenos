package engine

import "time"

// Generator produces time-based source contributions (effects, timeline
// playback). Generate is called on the render goroutine once per frame,
// before the sources are merged, with the source's values already cleared.
// It must be fast and must not block: read configuration through atomics or
// short critical sections, never wait on the UI.
type Generator interface {
	Generate(now time.Time, out *FrameWriter)
}

// GeneratorFunc adapts a function to the Generator interface.
type GeneratorFunc func(now time.Time, out *FrameWriter)

// Generate implements Generator.
func (f GeneratorFunc) Generate(now time.Time, out *FrameWriter) { f(now, out) }

// FrameWriter writes a generator's contributions for the current frame.
type FrameWriter struct {
	s     *state
	src   *source
	stamp uint64
}

// Set contributes a value (0..1) to a slot. Invalid addresses are ignored.
func (w *FrameWriter) Set(a Address, v float64) {
	if !a.Valid(len(w.s.universes)) {
		return
	}
	w.src.values[slotKey(a)] = sourceValue{value: Clamp01(v), stamp: w.stamp}
}

// Universes is the number of universes being rendered.
func (w *FrameWriter) Universes() int { return len(w.s.universes) }
