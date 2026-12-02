package engine

// Command is an action submitted to the engine via Dispatch. Commands are
// applied sequentially by the render goroutine, so implementations may mutate
// state without synchronisation.
type Command interface {
	apply(s *state)
}

// SetFaderValue sets the contribution of a source (e.g. "channels", "programmer",
// "playback:1", "midi") to a single slot. Contributions are merged per slot with
// HTP/LTP semantics.
type SetFaderValue struct {
	Source  string
	Address Address
	Value   float64
}

func (c SetFaderValue) apply(s *state) {
	if !c.Address.Valid(len(s.universes)) {
		return
	}
	src := s.source(c.Source)
	s.clock++
	src.values[slotKey(c.Address)] = sourceValue{value: Clamp01(c.Value), stamp: s.clock}
}

// ReleaseFaderValue removes a source contribution from one slot.
type ReleaseFaderValue struct {
	Source  string
	Address Address
}

func (c ReleaseFaderValue) apply(s *state) {
	if src, ok := s.sources[c.Source]; ok {
		delete(src.values, slotKey(c.Address))
	}
}

// SetSourceLevel sets a source's master level (like a submaster/playback
// fader). The level scales the source's contribution to intensity slots only.
type SetSourceLevel struct {
	Source string
	Level  float64
}

func (c SetSourceLevel) apply(s *state) {
	s.source(c.Source).level = Clamp01(c.Level)
}

// ReleaseSource removes all contributions of a source.
type ReleaseSource struct {
	Source string
}

func (c ReleaseSource) apply(s *state) {
	delete(s.sources, c.Source)
}

// SetChannelOverride forces a slot to a value, bypassing merging, grand master
// and blackout. Used for parking channels and for hardware tests.
type SetChannelOverride struct {
	Address Address
	Value   float64
}

func (c SetChannelOverride) apply(s *state) {
	if !c.Address.Valid(len(s.universes)) {
		return
	}
	s.overrides[slotKey(c.Address)] = Clamp01(c.Value)
}

// ClearChannelOverride removes an override from one slot.
type ClearChannelOverride struct {
	Address Address
}

func (c ClearChannelOverride) apply(s *state) {
	delete(s.overrides, slotKey(c.Address))
}

// ClearAllOverrides removes all overrides.
type ClearAllOverrides struct{}

func (ClearAllOverrides) apply(s *state) {
	clear(s.overrides)
}

// SetGrandMaster sets the grand master level (0..1) applied to intensity slots.
type SetGrandMaster struct {
	Level float64
}

func (c SetGrandMaster) apply(s *state) {
	s.grandMaster = Clamp01(c.Level)
}

// Blackout enables or disables the blackout state.
type Blackout struct {
	On bool
}

func (c Blackout) apply(s *state) {
	s.blackout = c.On
}

// ToggleBlackout flips the blackout state.
type ToggleBlackout struct{}

func (ToggleBlackout) apply(s *state) {
	s.blackout = !s.blackout
}

// SetUniverseCount changes the number of rendered universes. Contributions on
// removed universes are discarded.
type SetUniverseCount struct {
	Count int
}

func (c SetUniverseCount) apply(s *state) {
	n := max(1, min(c.Count, MaxUniverses))
	s.resize(n)
}

// SetChannelLayout replaces the per-slot behaviour of a universe. Slots beyond
// len(Infos) fall back to DefaultChannelInfo.
type SetChannelLayout struct {
	Universe int
	Infos    []ChannelInfo
}

func (c SetChannelLayout) apply(s *state) {
	if c.Universe < 1 || c.Universe > len(s.universes) {
		return
	}
	u := &s.universes[c.Universe-1]
	for i := range u.info {
		if i < len(c.Infos) {
			u.info[i] = c.Infos[i]
		} else {
			u.info[i] = DefaultChannelInfo()
		}
	}
}

// SetSourcePriority sets the LTP priority of a source. When several sources
// contribute to an LTP slot, the highest priority wins; intensity (HTP) slots
// are unaffected. Sources default to priority 0.
type SetSourcePriority struct {
	Source   string
	Priority int
}

func (c SetSourcePriority) apply(s *state) {
	s.priorities[c.Source] = c.Priority
	if src, ok := s.sources[c.Source]; ok {
		src.priority = c.Priority
	}
}

// AddGenerator registers a generator that rewrites Source every frame. The
// source's previous values are cleared before each Generate call.
type AddGenerator struct {
	Source    string
	Generator Generator
}

func (c AddGenerator) apply(s *state) {
	if c.Generator != nil {
		s.generators = append(s.generators, generatorEntry{source: c.Source, gen: c.Generator})
	}
}

// Batch applies several commands atomically within one frame.
type Batch []Command

func (b Batch) apply(s *state) {
	for _, c := range b {
		if c != nil {
			c.apply(s)
		}
	}
}

// commandFunc lets internal code run arbitrary functions on the render goroutine.
type commandFunc func(s *state)

func (f commandFunc) apply(s *state) { f(s) }
