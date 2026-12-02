package output

import (
	"sync"
	"time"
)

// fpsCounter measures the frame rate of the first universe it sees.
type fpsCounter struct {
	mu          sync.Mutex
	ref         int
	count       int
	windowStart time.Time
	last        float64
}

func (f *fpsCounter) tick(universe int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	if f.ref == 0 {
		f.ref = universe
		f.windowStart = now
	}
	if universe != f.ref {
		return
	}
	f.count++
	if el := now.Sub(f.windowStart); el >= time.Second {
		f.last = float64(f.count) / el.Seconds()
		f.count = 0
		f.windowStart = now
	}
}

func (f *fpsCounter) rate() float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ref != 0 && time.Since(f.windowStart) > 2*time.Second {
		return 0
	}
	return f.last
}
