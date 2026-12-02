package timeline

import (
	"errors"
	"math"
	"sync"
	"time"

	"lumenos/internal/engine"
)

// Transport is the playback state, sent to the UI. Between updates the UI
// extrapolates the playhead from PositionMs while Playing.
type Transport struct {
	TimelineID int  `json:"timelineId"`
	Playing    bool `json:"playing"`
	// Active is true while the timeline outputs (playing or paused).
	Active     bool    `json:"active"`
	PositionMs float64 `json:"positionMs"`
	DurationMs float64 `json:"durationMs"`
	BPM        float64 `json:"bpm"`
	Loop       bool    `json:"loop"`
}

// Player plays one timeline at a time. It is an engine.Generator; transport
// calls may come from any goroutine.
type Player struct {
	now func() time.Time

	mu        sync.Mutex
	timelines map[int]*Compiled
	current   int
	playing   bool
	active    bool
	pos       float64 // ms at anchor (or the paused position)
	anchor    time.Time
	onChange  func(Transport)

	frame *Frame // render goroutine only
}

// NewPlayer creates a player using the given clock (time.Now if nil). The
// clock must match the engine's.
func NewPlayer(now func() time.Time) *Player {
	if now == nil {
		now = time.Now
	}
	return &Player{now: now, timelines: map[int]*Compiled{}, frame: NewFrame()}
}

// OnChange is called after every transport change, including the end of
// playback. It may be called from the render goroutine, so it must not
// block (it runs in its own goroutine there).
func (p *Player) OnChange(fn func(Transport)) {
	p.mu.Lock()
	p.onChange = fn
	p.mu.Unlock()
}

// Load installs compiled timelines (after a show change). The current
// timeline keeps playing at its position if it still exists.
func (p *Player) Load(list []*Compiled) {
	p.mu.Lock()
	p.timelines = map[int]*Compiled{}
	for _, c := range list {
		p.timelines[c.ID] = c
	}
	if c, ok := p.timelines[p.current]; ok {
		if pos := p.positionLocked(p.now()); pos > c.DurationMs {
			p.setPosLocked(c.DurationMs)
		}
	} else {
		p.current, p.playing, p.active, p.pos = 0, false, false, 0
		if len(list) > 0 {
			p.current = list[0].ID
		}
	}
	st := p.statusLocked()
	fn := p.onChange
	p.mu.Unlock()
	if fn != nil {
		fn(st)
	}
}

func (p *Player) positionLocked(now time.Time) float64 {
	if p.playing {
		return p.pos + float64(now.Sub(p.anchor))/float64(time.Millisecond)
	}
	return p.pos
}

func (p *Player) setPosLocked(ms float64) {
	p.pos = ms
	p.anchor = p.now()
}

func (p *Player) statusLocked() Transport {
	st := Transport{TimelineID: p.current, Playing: p.playing, Active: p.active, PositionMs: p.positionLocked(p.now())}
	if c, ok := p.timelines[p.current]; ok {
		st.DurationMs, st.BPM, st.Loop = c.DurationMs, c.BPM, c.Loop
	}
	return st
}

// Status returns the transport state.
func (p *Player) Status() Transport {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.statusLocked()
}

func (p *Player) update(fn func() error) (Transport, error) {
	p.mu.Lock()
	err := fn()
	st := p.statusLocked()
	cb := p.onChange
	p.mu.Unlock()
	if err == nil && cb != nil {
		cb(st)
	}
	return st, err
}

var errNoTimeline = errors.New("no timeline selected")

// Select makes a timeline current (stopping the previous one).
func (p *Player) Select(id int) (Transport, error) {
	return p.update(func() error {
		if _, ok := p.timelines[id]; !ok {
			return errors.New("unknown timeline")
		}
		if id != p.current {
			p.current, p.playing, p.active, p.pos = id, false, false, 0
		}
		return nil
	})
}

// Play starts or resumes playback.
func (p *Player) Play() (Transport, error) {
	return p.update(func() error {
		c, ok := p.timelines[p.current]
		if !ok {
			return errNoTimeline
		}
		if p.playing {
			return nil
		}
		if p.pos >= c.DurationMs {
			p.pos = 0
		}
		p.playing, p.active = true, true
		p.anchor = p.now()
		return nil
	})
}

// Pause holds the current position (the timeline keeps outputting it).
func (p *Player) Pause() (Transport, error) {
	return p.update(func() error {
		if p.playing {
			p.pos = p.positionLocked(p.now())
			p.playing = false
		}
		return nil
	})
}

// Stop ends playback, rewinds and releases the timeline's output.
func (p *Player) Stop() (Transport, error) {
	return p.update(func() error {
		p.playing, p.active, p.pos = false, false, 0
		return nil
	})
}

// Seek jumps to a position. A stopped timeline becomes paused there, so
// scrubbing previews the look on stage.
func (p *Player) Seek(ms float64) (Transport, error) {
	return p.update(func() error {
		c, ok := p.timelines[p.current]
		if !ok {
			return errNoTimeline
		}
		p.setPosLocked(math.Max(0, math.Min(c.DurationMs, ms)))
		p.active = true
		return nil
	})
}

// ScaleTime keeps the beat position when the tempo changes by factor
// oldBPM/newBPM (call before Load with the rescaled timeline).
func (p *Player) ScaleTime(factor float64) {
	p.mu.Lock()
	p.setPosLocked(p.positionLocked(p.now()) * factor)
	p.mu.Unlock()
}

// Generate implements engine.Generator.
func (p *Player) Generate(now time.Time, out *engine.FrameWriter) {
	p.mu.Lock()
	if !p.active {
		p.mu.Unlock()
		return
	}
	c, ok := p.timelines[p.current]
	if !ok {
		p.mu.Unlock()
		return
	}
	pos := p.positionLocked(now)
	var ended *Transport
	if pos >= c.DurationMs {
		if c.Loop && c.DurationMs > 0 {
			pos = math.Mod(pos, c.DurationMs)
			p.pos, p.anchor = pos, now
		} else {
			p.playing, p.active, p.pos = false, false, 0
			st := p.statusLocked()
			ended = &st
		}
	}
	cb := p.onChange
	p.mu.Unlock()

	if ended != nil {
		if cb != nil {
			go cb(*ended)
		}
		return
	}
	c.Eval(pos, p.frame, out.Set)
}
