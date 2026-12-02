package engine

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultRefreshRate is the DMX render rate in frames per second (≈ the
// maximum refresh rate of a full 512-slot DMX512 universe).
const DefaultRefreshRate = 44

// DefaultBroadcastRate is the maximum rate of UI state broadcasts.
const DefaultBroadcastRate = 30

// Options configure an Engine.
type Options struct {
	// Universes is the initial universe count (default 4).
	Universes int
	// RefreshRate in Hz (default 44).
	RefreshRate int
	// BroadcastRate in Hz for OnFrame callbacks (default 30).
	BroadcastRate int
	// Sink receives every rendered universe each frame. May be nil.
	Sink Sink
	// OnFrame is called from the broadcaster goroutine, throttled to
	// BroadcastRate and only when something changed. May be nil.
	OnFrame func(Frame)
	// CommandBuffer is the capacity of the command queue (default 8192).
	CommandBuffer int
	// Now is the clock passed to generators (default time.Now). Tests use it
	// to drive time-based output deterministically.
	Now func() time.Time
}

type sourceValue struct {
	value float64
	stamp uint64
}

type source struct {
	level    float64
	priority int
	values   map[int]sourceValue
}

type generatorEntry struct {
	source string
	gen    Generator
}

type universeState struct {
	info [ChannelsPerUniverse]ChannelInfo
	out  [ChannelsPerUniverse]byte
}

// state is owned exclusively by the render goroutine.
type state struct {
	universes   []universeState
	sources     map[string]*source
	priorities  map[string]int
	generators  []generatorEntry
	overrides   map[int]float64
	grandMaster float64
	blackout    bool
	clock       uint64

	// scratch buffers reused between frames
	merged []float64
	stamps []uint64
	prios  []int
	isSet  []bool
}

func newState(universes int) *state {
	s := &state{
		sources:     map[string]*source{},
		priorities:  map[string]int{},
		overrides:   map[int]float64{},
		grandMaster: 1,
	}
	s.resize(universes)
	return s
}

func slotKey(a Address) int {
	return (a.Universe-1)*ChannelsPerUniverse + (a.Channel - 1)
}

func keyAddress(k int) Address {
	return Address{Universe: k/ChannelsPerUniverse + 1, Channel: k%ChannelsPerUniverse + 1}
}

func (s *state) source(name string) *source {
	src, ok := s.sources[name]
	if !ok {
		src = &source{level: 1, priority: s.priorities[name], values: map[int]sourceValue{}}
		s.sources[name] = src
	}
	return src
}

func (s *state) resize(n int) {
	old := len(s.universes)
	if n == old {
		return
	}
	next := make([]universeState, n)
	copy(next, s.universes)
	for u := old; u < n; u++ {
		for i := range next[u].info {
			next[u].info[i] = DefaultChannelInfo()
		}
	}
	s.universes = next
	limit := n * ChannelsPerUniverse
	for _, src := range s.sources {
		for k := range src.values {
			if k >= limit {
				delete(src.values, k)
			}
		}
	}
	for k := range s.overrides {
		if k >= limit {
			delete(s.overrides, k)
		}
	}
	s.merged = make([]float64, limit)
	s.stamps = make([]uint64, limit)
	s.prios = make([]int, limit)
	s.isSet = make([]bool, limit)
}

// generate lets every generator rewrite its source for this frame.
func (s *state) generate(now time.Time) {
	for _, g := range s.generators {
		src := s.source(g.source)
		clear(src.values)
		s.clock++
		w := FrameWriter{s: s, src: src, stamp: s.clock}
		g.gen.Generate(now, &w)
	}
}

// render merges all sources into the output buffers.
func (s *state) render() {
	clear(s.isSet)
	clear(s.stamps)
	clear(s.prios)
	clear(s.merged)

	for _, src := range s.sources {
		for k, sv := range src.values {
			info := &s.universes[k/ChannelsPerUniverse].info[k%ChannelsPerUniverse]
			v := sv.value
			if info.Merge == MergeHTP {
				if info.Intensity {
					v *= src.level
				}
				if !s.isSet[k] || v > s.merged[k] {
					s.merged[k] = v
				}
				s.isSet[k] = true
				continue
			}
			// LTP: the source with the highest priority wins; within the
			// same priority the most recently touched contribution.
			if !s.isSet[k] || src.priority > s.prios[k] || (src.priority == s.prios[k] && sv.stamp > s.stamps[k]) {
				s.merged[k] = v
				s.stamps[k] = sv.stamp
				s.prios[k] = src.priority
			}
			s.isSet[k] = true
		}
	}

	for ui := range s.universes {
		u := &s.universes[ui]
		base := ui * ChannelsPerUniverse
		for i := 0; i < ChannelsPerUniverse; i++ {
			info := &u.info[i]
			if info.IsFine {
				continue
			}
			k := base + i
			v := info.Default
			if s.isSet[k] {
				v = s.merged[k]
			}
			if info.Intensity {
				v *= s.grandMaster
				if s.blackout {
					v = 0
				}
			}
			if ov, ok := s.overrides[k]; ok {
				v = ov
			}
			if j := i + info.FineOffset; info.FineOffset != 0 && j >= 0 && j < ChannelsPerUniverse {
				u.out[i], u.out[j] = Split16(v)
			} else {
				u.out[i] = To8Bit(v)
			}
		}
	}

	// Overrides on fine slots are applied raw, after the coarse pass.
	for k, ov := range s.overrides {
		u := &s.universes[k/ChannelsPerUniverse]
		if u.info[k%ChannelsPerUniverse].IsFine {
			u.out[k%ChannelsPerUniverse] = To8Bit(ov)
		}
	}
}

type snapshot struct {
	seq         uint64
	universes   [][ChannelsPerUniverse]byte
	grandMaster float64
	blackout    bool
}

// Engine is the real-time DMX renderer.
type Engine struct {
	opts Options
	cmds chan Command

	sink atomic.Pointer[sinkHolder]
	snap atomic.Pointer[snapshot]

	frames     atomic.Uint64
	fpsBits    atomic.Uint64
	dropped    atomic.Uint64
	sinkErrors atomic.Uint64

	mu      sync.Mutex
	running bool
	stop    chan struct{}
	wg      sync.WaitGroup

	st *state
}

type sinkHolder struct{ s Sink }

// New creates an engine. Call Start to begin rendering.
func New(opts Options) *Engine {
	if opts.Universes <= 0 {
		opts.Universes = 4
	}
	opts.Universes = min(opts.Universes, MaxUniverses)
	if opts.RefreshRate <= 0 {
		opts.RefreshRate = DefaultRefreshRate
	}
	if opts.BroadcastRate <= 0 {
		opts.BroadcastRate = DefaultBroadcastRate
	}
	if opts.CommandBuffer <= 0 {
		opts.CommandBuffer = 8192
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	e := &Engine{
		opts: opts,
		cmds: make(chan Command, opts.CommandBuffer),
		st:   newState(opts.Universes),
	}
	e.SetSink(opts.Sink)
	e.publish()
	return e
}

// SetSink replaces the output sink. Safe to call at any time.
func (e *Engine) SetSink(s Sink) {
	e.sink.Store(&sinkHolder{s: s})
}

// SetOnFrame replaces the frame callback. Must be called before Start.
func (e *Engine) SetOnFrame(fn func(Frame)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.opts.OnFrame = fn
}

// Start launches the render and broadcast goroutines.
func (e *Engine) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return errors.New("engine already running")
	}
	e.running = true
	e.stop = make(chan struct{})
	e.wg.Add(2)
	go e.renderLoop(e.stop)
	go e.broadcastLoop(e.stop, e.opts.OnFrame)
	return nil
}

// Stop halts the engine and waits for its goroutines to exit.
func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.running = false
	close(e.stop)
	e.mu.Unlock()
	e.wg.Wait()
}

// Dispatch submits a command. It never blocks the caller for more than a few
// milliseconds; if the queue is saturated the command is dropped and counted.
func (e *Engine) Dispatch(cmds ...Command) {
	for _, c := range cmds {
		select {
		case e.cmds <- c:
			continue
		default:
		}
		t := time.NewTimer(20 * time.Millisecond)
		select {
		case e.cmds <- c:
		case <-t.C:
			e.dropped.Add(1)
		}
		t.Stop()
	}
}

// RenderOnce drains pending commands and renders a single frame synchronously.
// Intended for tests and for driving the engine without the real-time loop;
// it must not be called while the engine is running.
func (e *Engine) RenderOnce() {
	e.drain()
	e.st.generate(e.opts.Now())
	e.st.render()
	e.publish()
	e.output()
}

func (e *Engine) drain() {
	for i := 0; i < 65536; i++ {
		select {
		case c := <-e.cmds:
			c.apply(e.st)
		default:
			return
		}
	}
}

func (e *Engine) publish() {
	s := &snapshot{
		seq:         e.frames.Load(),
		universes:   make([][ChannelsPerUniverse]byte, len(e.st.universes)),
		grandMaster: e.st.grandMaster,
		blackout:    e.st.blackout,
	}
	for i := range e.st.universes {
		s.universes[i] = e.st.universes[i].out
	}
	e.snap.Store(s)
}

func (e *Engine) output() {
	h := e.sink.Load()
	if h == nil || h.s == nil {
		return
	}
	for i := range e.st.universes {
		if err := h.s.SendUniverse(i+1, e.st.universes[i].out); err != nil {
			e.sinkErrors.Add(1)
		}
	}
}

func (e *Engine) renderLoop(stop <-chan struct{}) {
	defer e.wg.Done()
	ticker := time.NewTicker(time.Second / time.Duration(e.opts.RefreshRate))
	defer ticker.Stop()

	windowStart := time.Now()
	windowFrames := 0
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			e.drain()
			e.st.generate(e.opts.Now())
			e.st.render()
			e.frames.Add(1)
			e.publish()
			e.output()

			windowFrames++
			if el := now.Sub(windowStart); el >= time.Second {
				fps := float64(windowFrames) / el.Seconds()
				e.fpsBits.Store(math.Float64bits(fps))
				windowStart = now
				windowFrames = 0
			}
		}
	}
}

func (e *Engine) broadcastLoop(stop <-chan struct{}, onFrame func(Frame)) {
	defer e.wg.Done()
	if onFrame == nil {
		return
	}
	ticker := time.NewTicker(time.Second / time.Duration(e.opts.BroadcastRate))
	defer ticker.Stop()

	var last [][ChannelsPerUniverse]byte
	var lastSeq uint64
	lastGM, lastBO := -1.0, false
	lastHeartbeat := time.Time{}
	var seq uint64

	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			snap := e.snap.Load()
			if snap == nil || (snap.seq == lastSeq && now.Sub(lastHeartbeat) < time.Second) {
				continue
			}
			lastSeq = snap.seq

			frame := Frame{GrandMaster: snap.grandMaster, Blackout: snap.blackout, FPS: e.FPS()}
			if len(last) != len(snap.universes) {
				last = make([][ChannelsPerUniverse]byte, len(snap.universes))
				for i := range last {
					frame.Universes = append(frame.Universes, toFrame(i+1, &snap.universes[i]))
				}
			} else {
				for i := range snap.universes {
					if snap.universes[i] != last[i] {
						frame.Universes = append(frame.Universes, toFrame(i+1, &snap.universes[i]))
					}
				}
			}
			copy(last, snap.universes)

			changed := len(frame.Universes) > 0 || snap.grandMaster != lastGM || snap.blackout != lastBO
			if !changed && now.Sub(lastHeartbeat) < time.Second {
				continue
			}
			lastGM, lastBO = snap.grandMaster, snap.blackout
			lastHeartbeat = now
			seq++
			frame.Seq = seq
			onFrame(frame)
		}
	}
}

func toFrame(universe int, data *[ChannelsPerUniverse]byte) UniverseFrame {
	vals := make([]int, ChannelsPerUniverse)
	for i, b := range data {
		vals[i] = int(b)
	}
	return UniverseFrame{Universe: universe, Values: vals}
}

// FPS returns the measured render rate over the last second.
func (e *Engine) FPS() float64 {
	return math.Float64frombits(e.fpsBits.Load())
}

// Universe returns the last rendered output of a universe (1-based).
func (e *Engine) Universe(u int) ([ChannelsPerUniverse]byte, bool) {
	snap := e.snap.Load()
	if snap == nil || u < 1 || u > len(snap.universes) {
		return [ChannelsPerUniverse]byte{}, false
	}
	return snap.universes[u-1], true
}

// UniverseCount returns the number of universes in the last rendered frame.
func (e *Engine) UniverseCount() int {
	if snap := e.snap.Load(); snap != nil {
		return len(snap.universes)
	}
	return 0
}

// Stats returns engine statistics.
func (e *Engine) Stats() Stats {
	st := Stats{
		FPS:        e.FPS(),
		TargetFPS:  float64(e.opts.RefreshRate),
		Frames:     e.frames.Load(),
		SinkErrors: e.sinkErrors.Load(),
		Dropped:    e.dropped.Load(),
	}
	if snap := e.snap.Load(); snap != nil {
		st.Universes = len(snap.universes)
		st.GrandMaster = snap.grandMaster
		st.Blackout = snap.blackout
	}
	return st
}

// SourceSlot is one contribution of a source, as returned by SourceValues.
type SourceSlot struct {
	Address Address `json:"address"`
	Value   float64 `json:"value"`
}

// SourceValues returns the current contributions of a source. When the engine
// is running the query is executed on the render goroutine.
func (e *Engine) SourceValues(name string) []SourceSlot {
	res := make(chan []SourceSlot, 1)
	ok := e.query(func(s *state) {
		var out []SourceSlot
		if src, ok := s.sources[name]; ok {
			for k, v := range src.values {
				out = append(out, SourceSlot{Address: keyAddress(k), Value: v.value})
			}
		}
		res <- out
	})
	if !ok {
		return nil
	}
	return <-res
}

// query runs fn against the engine state, synchronised with the render loop.
// fn must only communicate its result through channels it owns. Returns false
// if the engine did not process the query in time.
func (e *Engine) query(fn func(s *state)) bool {
	e.mu.Lock()
	running := e.running
	e.mu.Unlock()
	if !running {
		e.drain()
		fn(e.st)
		return true
	}
	done := make(chan struct{})
	e.Dispatch(commandFunc(func(s *state) {
		fn(s)
		close(done)
	}))
	select {
	case <-done:
		return true
	case <-time.After(time.Second):
		return false
	}
}
