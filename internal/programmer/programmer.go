package programmer

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"sync"

	"lumenos/internal/engine"
	"lumenos/internal/showfile"
)

// FixtureState is the programmer content of one fixture.
type FixtureState struct {
	FixtureID int                `json:"fixtureId"`
	Look      showfile.Look      `json:"look"`
	Raw       map[string]float64 `json:"raw"`
}

// LiveEffect is an effect running from the programmer.
type LiveEffect struct {
	ID         int                 `json:"id"`
	Spec       showfile.EffectSpec `json:"spec"`
	FixtureIDs []int               `json:"fixtureIds"`
	// base holds the attributes the effect took over from the programmer
	// (restored when it stops).
	base map[int]showfile.Look
}

// EffectRun is what the effect engine needs to run a live effect: the spec,
// its fixtures and their base values (dimmer level, colour level, pan/tilt
// centre) resolved for the current rig.
type EffectRun struct {
	ID         int
	Spec       showfile.EffectSpec
	FixtureIDs []int
	Base       map[int]Values
}

// State is a snapshot for the UI.
type State struct {
	Fixtures  []FixtureState `json:"fixtures"`
	Effects   []LiveEffect   `json:"effects"`
	Selection []int          `json:"selection"`
}

// Programmer holds the operator's live values. It owns one engine source and
// rewrites only the slots of fixtures that changed.
type Programmer struct {
	source   string
	dispatch func(engine.Command)

	mu        sync.Mutex
	rig       *Rig
	looks     map[int]showfile.Look
	raw       map[int]map[string]float64
	resolved  map[int]Values
	written   map[int][]engine.Address
	effects   []*LiveEffect
	nextFx    int
	selection []int

	onChange    func()
	onSelection func([]int)
	onEffects   func([]EffectRun)
}

// New creates a programmer writing to the given engine source.
func New(source string, dispatch func(engine.Command)) *Programmer {
	return &Programmer{
		source:   source,
		dispatch: dispatch,
		rig:      &Rig{Profiles: map[int]*Profile{}},
		looks:    map[int]showfile.Look{},
		raw:      map[int]map[string]float64{},
		resolved: map[int]Values{},
		written:  map[int][]engine.Address{},
	}
}

// OnChange is called (without locks held) after programmer content changed.
func (p *Programmer) OnChange(fn func()) { p.onChange = fn }

// OnSelection is called after the selection changed.
func (p *Programmer) OnSelection(fn func([]int)) { p.onSelection = fn }

// OnEffects is called with the complete list of live effects whenever it or
// the rig changes.
func (p *Programmer) OnEffects(fn func([]EffectRun)) { p.onEffects = fn }

func (p *Programmer) changed(effects bool) {
	var runs []EffectRun
	if effects {
		p.mu.Lock()
		runs = p.effectRunsLocked()
		p.mu.Unlock()
		if p.onEffects != nil {
			p.onEffects(runs)
		}
	}
	if p.onChange != nil {
		p.onChange()
	}
}

// SetRig installs a new rig: fixtures that no longer exist are dropped and
// everything is re-encoded (positions may have moved, so targets re-aim).
func (p *Programmer) SetRig(r *Rig) {
	p.mu.Lock()
	p.rig = r
	for id := range p.looks {
		if _, ok := r.Profiles[id]; !ok {
			delete(p.looks, id)
		}
	}
	for id := range p.raw {
		if _, ok := r.Profiles[id]; !ok {
			delete(p.raw, id)
		}
	}
	sel := p.selection[:0]
	for _, id := range p.selection {
		if _, ok := r.Profiles[id]; ok {
			sel = append(sel, id)
		}
	}
	p.selection = sel
	for _, fx := range p.effects {
		fx.FixtureIDs = slices.DeleteFunc(fx.FixtureIDs, func(id int) bool { return r.Profiles[id] == nil })
	}
	ids := slices.Collect(maps.Keys(p.written))
	for id := range p.looks {
		ids = append(ids, id)
	}
	for id := range p.raw {
		ids = append(ids, id)
	}
	p.outputLocked(ids)
	p.mu.Unlock()
	p.changed(true)
}

// Rig returns the current rig.
func (p *Programmer) Rig() *Rig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rig
}

/* -------------------------------------------------------------- values */

// effectAttrs are the look attributes an effect type takes over.
func effectTakes(t showfile.EffectType, prof *Profile) func(showfile.Look) (taken, rest showfile.Look) {
	return func(l showfile.Look) (taken, rest showfile.Look) {
		rest = l
		switch t {
		case showfile.EffectDimmerWave, showfile.EffectStrobePulse:
			taken.Dimmer, rest.Dimmer = l.Dimmer, nil
		case showfile.EffectColorChase:
			taken.Color, taken.CCT, rest.Color, rest.CCT = l.Color, l.CCT, nil, nil
			if prof != nil && prof.VirtualDimmer() {
				taken.Dimmer, rest.Dimmer = l.Dimmer, nil
			}
		case showfile.EffectPanTiltCircle, showfile.EffectPanTiltSweep:
			taken.Pan, taken.Tilt, taken.Target = l.Pan, l.Tilt, l.Target
			rest.Pan, rest.Tilt, rest.Target = nil, nil, nil
		}
		return taken, rest
	}
}

// SetLook merges a look into the programmer for the given fixtures.
// Attributes currently driven by a live effect update that effect's base
// instead (e.g. moving the dimmer of a dimmer wave scales the wave).
func (p *Programmer) SetLook(ids []int, look showfile.Look) error {
	if err := look.Validate(); err != nil {
		return err
	}
	p.mu.Lock()
	effects := false
	var touched []int
	for _, id := range ids {
		prof, ok := p.rig.Profiles[id]
		if !ok {
			continue
		}
		rest := prof.Restrict(look)
		if rest.IsEmpty() {
			continue
		}
		for _, fx := range p.effects {
			if !slices.Contains(fx.FixtureIDs, id) {
				continue
			}
			var taken showfile.Look
			taken, rest = effectTakes(fx.Spec.Type, prof)(rest)
			if !taken.IsEmpty() {
				fx.base[id] = fx.base[id].Merge(taken)
				effects = true
			}
		}
		p.looks[id] = p.looks[id].Merge(rest)
		// Setting a whole-fixture colour clears per-cell raw colour overrides so
		// switching back from individual pixels to the whole fixture is seamless.
		if (look.Color != nil || look.CCT != nil) && prof.CellCount() > 0 && p.raw[id] != nil {
			for _, name := range prof.CellChannelNames() {
				delete(p.raw[id], name)
			}
			if len(p.raw[id]) == 0 {
				delete(p.raw, id)
			}
		}
		touched = append(touched, id)
	}
	p.outputLocked(touched)
	p.mu.Unlock()
	p.changed(effects)
	return nil
}

// SetRaw sets a raw channel (by name) on fixtures that have it.
func (p *Programmer) SetRaw(ids []int, channel string, value float64) {
	p.mu.Lock()
	var touched []int
	for _, id := range ids {
		prof, ok := p.rig.Profiles[id]
		if !ok {
			continue
		}
		if _, ch, ok := prof.Channel(channel); ok {
			if p.raw[id] == nil {
				p.raw[id] = map[string]float64{}
			}
			p.raw[id][ch.Name] = engine.Clamp01(value)
			touched = append(touched, id)
		}
	}
	p.outputLocked(touched)
	p.mu.Unlock()
	p.changed(false)
}

// SetCellColor sets the colour (#rrggbb) of specific 1-based pixel cells on
// multi-cell fixtures, encoding RGB/RGBW/CMY automatically into raw overrides.
func (p *Programmer) SetCellColor(ids []int, cells []int, hex string) error {
	r, g, b, err := showfile.ParseHex(hex)
	if err != nil {
		return err
	}
	p.mu.Lock()
	var touched []int
	v := Values{Has: AttrColor | AttrDimmer, Dimmer: 1, R: r, G: g, B: b}
	for _, id := range ids {
		prof, ok := p.rig.Profiles[id]
		if !ok || prof.CellCount() == 0 {
			continue
		}
		if p.raw[id] == nil {
			p.raw[id] = map[string]float64{}
		}
		if prof.HasMasterDimmer() && p.looks[id].Dimmer == nil {
			p.looks[id] = p.looks[id].Merge(showfile.Look{Dimmer: showfile.F(1)})
		}
		for _, cell := range cells {
			if cell < 1 || cell > prof.CellCount() {
				continue
			}
			prof.EncodeCell(cell-1, &v, func(a engine.Address, x float64) {
				if name, ok := prof.ChannelNameByAddr(a); ok {
					p.raw[id][name] = engine.Clamp01(x)
				}
			})
		}
		touched = append(touched, id)
	}
	p.outputLocked(touched)
	p.mu.Unlock()
	p.changed(false)
	return nil
}

// AimAt points the moving heads among ids at a target.
func (p *Programmer) AimAt(ids []int, target showfile.Target) error {
	if err := target.Validate(); err != nil {
		return err
	}
	p.mu.Lock()
	_, ok := p.rig.TargetPoint(&target)
	p.mu.Unlock()
	if !ok {
		return fmt.Errorf("unknown point of interest %d", target.POI)
	}
	return p.SetLook(ids, showfile.Look{Target: &target})
}

// Highlight sets fixtures to full white, open shutter.
func (p *Programmer) Highlight(ids []int) {
	_ = p.SetLook(ids, showfile.Look{Dimmer: showfile.F(1), Color: showfile.S("#ffffff"), Strobe: showfile.F(0)})
}

// Release removes fixtures from the programmer (values and live effects on
// them). Empty ids releases everything.
func (p *Programmer) Release(ids []int) {
	p.mu.Lock()
	all := len(ids) == 0
	if all {
		ids = slices.Collect(maps.Keys(p.written))
	}
	effects := false
	for _, id := range ids {
		delete(p.looks, id)
		delete(p.raw, id)
		delete(p.resolved, id)
	}
	if all {
		effects = len(p.effects) > 0
		p.effects = nil
		p.looks = map[int]showfile.Look{}
		p.raw = map[int]map[string]float64{}
	} else {
		for _, fx := range p.effects {
			n := len(fx.FixtureIDs)
			fx.FixtureIDs = slices.DeleteFunc(fx.FixtureIDs, func(id int) bool { return slices.Contains(ids, id) })
			effects = effects || n != len(fx.FixtureIDs)
		}
		p.effects = slices.DeleteFunc(p.effects, func(fx *LiveEffect) bool { return len(fx.FixtureIDs) == 0 })
	}
	p.outputLocked(ids)
	p.mu.Unlock()
	p.changed(effects)
}

// outputLocked re-encodes fixtures and sends the slot changes to the engine.
func (p *Programmer) outputLocked(ids []int) {
	batch := engine.Batch{}
	seen := map[int]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		next := map[engine.Address]float64{}
		if prof, ok := p.rig.Profiles[id]; ok {
			look, hasLook := p.looks[id]
			if hasLook {
				prev, had := p.resolved[id]
				pp, pt := 0.5, 0.5
				if had && prev.Is(AttrPanTilt) {
					pp, pt = prev.Pan, prev.Tilt
				}
				v := p.rig.ResolveLook(id, &look, pp, pt)
				p.resolved[id] = v
				prof.Encode(&v, func(a engine.Address, x float64) { next[a] = x })
			}
			for name, x := range p.raw[id] {
				if a, _, ok := prof.Channel(name); ok {
					next[a] = x
				}
			}
		}
		for _, a := range p.written[id] {
			if _, keep := next[a]; !keep {
				batch = append(batch, engine.ReleaseFaderValue{Source: p.source, Address: a})
			}
		}
		addrs := make([]engine.Address, 0, len(next))
		for a, x := range next {
			batch = append(batch, engine.SetFaderValue{Source: p.source, Address: a, Value: x})
			addrs = append(addrs, a)
		}
		if len(addrs) > 0 {
			p.written[id] = addrs
		} else {
			delete(p.written, id)
		}
	}
	if len(batch) > 0 {
		p.dispatch(batch)
	}
}

/* ------------------------------------------------------------- effects */

// StartEffect runs an effect live. Attributes it drives are taken over from
// the programmer (and given back by StopEffect). Returns the effect ID.
func (p *Programmer) StartEffect(spec showfile.EffectSpec) (int, error) {
	if err := spec.Validate(); err != nil {
		return 0, err
	}
	p.mu.Lock()
	ids := p.rig.Resolve(spec.Fixtures)
	if len(ids) == 0 {
		p.mu.Unlock()
		return 0, errors.New("the effect addresses no fixtures")
	}
	p.nextFx++
	fx := &LiveEffect{ID: p.nextFx, Spec: spec, FixtureIDs: ids, base: map[int]showfile.Look{}}
	take := func(id int) {
		taken, rest := effectTakes(spec.Type, p.rig.Profiles[id])(p.looks[id])
		if !taken.IsEmpty() {
			fx.base[id] = taken
		}
		if rest.IsEmpty() {
			delete(p.looks, id)
		} else {
			p.looks[id] = rest
		}
	}
	for _, id := range ids {
		take(id)
	}
	p.effects = append(p.effects, fx)
	p.outputLocked(ids)
	p.mu.Unlock()
	p.changed(true)
	return fx.ID, nil
}

// StopEffect stops a live effect and restores the attributes it took over.
// id 0 stops all effects.
func (p *Programmer) StopEffect(id int) {
	p.mu.Lock()
	var touched []int
	p.effects = slices.DeleteFunc(p.effects, func(fx *LiveEffect) bool {
		if id != 0 && fx.ID != id {
			return false
		}
		for fid, base := range fx.base {
			p.looks[fid] = base.Merge(p.looks[fid])
			touched = append(touched, fid)
		}
		return true
	})
	p.outputLocked(touched)
	p.mu.Unlock()
	p.changed(true)
}

func (p *Programmer) effectRunsLocked() []EffectRun {
	runs := make([]EffectRun, 0, len(p.effects))
	for _, fx := range p.effects {
		run := EffectRun{ID: fx.ID, Spec: fx.Spec, FixtureIDs: slices.Clone(fx.FixtureIDs), Base: map[int]Values{}}
		for _, id := range fx.FixtureIDs {
			if b, ok := fx.base[id]; ok {
				run.Base[id] = p.rig.ResolveLook(id, &b, 0.5, 0.5)
			}
		}
		runs = append(runs, run)
	}
	return runs
}

/* ----------------------------------------------------------- selection */

// SetSelection replaces the selection (unknown fixtures are dropped).
func (p *Programmer) SetSelection(ids []int) []int {
	p.mu.Lock()
	sel := []int{}
	for _, id := range ids {
		if _, ok := p.rig.Profiles[id]; ok && !slices.Contains(sel, id) {
			sel = append(sel, id)
		}
	}
	p.selection = sel
	p.mu.Unlock()
	if p.onSelection != nil {
		p.onSelection(slices.Clone(sel))
	}
	return slices.Clone(sel)
}

// Selection returns the selected fixtures in selection order.
func (p *Programmer) Selection() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.selection)
}

/* ------------------------------------------------- snapshot & presets */

// Snapshot is an opaque copy of the programmer's live state for undo/restore.
type Snapshot struct {
	looks     map[int]showfile.Look
	raw       map[int]map[string]float64
	effects   []*LiveEffect
	nextFx    int
	selection []int
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneStringPtr(v *string) *string {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneTargetPtr(t *showfile.Target) *showfile.Target {
	if t == nil {
		return nil
	}
	cp := *t
	if t.Point != nil {
		pt := *t.Point
		cp.Point = &pt
	}
	return &cp
}

func cloneLook(l showfile.Look) showfile.Look {
	return showfile.Look{
		Dimmer: cloneFloatPtr(l.Dimmer),
		Color:  cloneStringPtr(l.Color),
		CCT:    cloneFloatPtr(l.CCT),
		Pan:    cloneFloatPtr(l.Pan),
		Tilt:   cloneFloatPtr(l.Tilt),
		Target: cloneTargetPtr(l.Target),
		Zoom:   cloneFloatPtr(l.Zoom),
		Focus:  cloneFloatPtr(l.Focus),
		Iris:   cloneFloatPtr(l.Iris),
		Frost:  cloneFloatPtr(l.Frost),
		Strobe: cloneFloatPtr(l.Strobe),
		Gobo:   cloneFloatPtr(l.Gobo),
	}
}

func cloneEffectList(src []*LiveEffect) []*LiveEffect {
	out := make([]*LiveEffect, 0, len(src))
	for _, fx := range src {
		spec := fx.Spec
		spec.Colors = slices.Clone(fx.Spec.Colors)
		spec.Fixtures.FixtureIDs = slices.Clone(fx.Spec.Fixtures.FixtureIDs)
		spec.Center = cloneTargetPtr(fx.Spec.Center)

		base := make(map[int]showfile.Look, len(fx.base))
		for id, l := range fx.base {
			base[id] = cloneLook(l)
		}
		out = append(out, &LiveEffect{
			ID:         fx.ID,
			Spec:       spec,
			FixtureIDs: slices.Clone(fx.FixtureIDs),
			base:       base,
		})
	}
	return out
}

// Snapshot captures a deep copy of the programmer's looks, raw channels,
// live effects, and selection.
func (p *Programmer) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	looks := make(map[int]showfile.Look, len(p.looks))
	for id, l := range p.looks {
		looks[id] = cloneLook(l)
	}
	raw := make(map[int]map[string]float64, len(p.raw))
	for id, chs := range p.raw {
		raw[id] = maps.Clone(chs)
	}
	return Snapshot{
		looks:     looks,
		raw:       raw,
		effects:   cloneEffectList(p.effects),
		nextFx:    p.nextFx,
		selection: slices.Clone(p.selection),
	}
}

// Restore replaces the programmer's state with s and re-encodes DMX outputs.
func (p *Programmer) Restore(s Snapshot) {
	p.mu.Lock()
	touched := map[int]bool{}
	for id := range p.written {
		touched[id] = true
	}
	for id := range p.looks {
		touched[id] = true
	}
	for id := range p.raw {
		touched[id] = true
	}

	p.looks = make(map[int]showfile.Look, len(s.looks))
	for id, l := range s.looks {
		if _, ok := p.rig.Profiles[id]; ok {
			p.looks[id] = cloneLook(l)
			touched[id] = true
		}
	}
	p.raw = make(map[int]map[string]float64, len(s.raw))
	for id, chs := range s.raw {
		if _, ok := p.rig.Profiles[id]; ok {
			p.raw[id] = maps.Clone(chs)
			touched[id] = true
		}
	}
	p.resolved = map[int]Values{}

	hadFx := len(p.effects) > 0
	p.effects = cloneEffectList(s.effects)
	for _, fx := range p.effects {
		fx.FixtureIDs = slices.DeleteFunc(fx.FixtureIDs, func(id int) bool { return p.rig.Profiles[id] == nil })
	}
	p.effects = slices.DeleteFunc(p.effects, func(fx *LiveEffect) bool { return len(fx.FixtureIDs) == 0 })
	if s.nextFx > p.nextFx {
		p.nextFx = s.nextFx
	}

	sel := make([]int, 0, len(s.selection))
	for _, id := range s.selection {
		if _, ok := p.rig.Profiles[id]; ok && !slices.Contains(sel, id) {
			sel = append(sel, id)
		}
	}
	selChanged := !slices.Equal(p.selection, sel)
	p.selection = sel

	p.outputLocked(sortedKeys(touched))
	effectsChanged := hadFx || len(p.effects) > 0
	p.mu.Unlock()

	p.changed(effectsChanged)
	if selChanged && p.onSelection != nil {
		p.onSelection(slices.Clone(sel))
	}
}

// State returns a snapshot of the programmer.
func (p *Programmer) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := State{Fixtures: []FixtureState{}, Effects: []LiveEffect{}, Selection: slices.Clone(p.selection)}
	ids := map[int]bool{}
	for id := range p.looks {
		ids[id] = true
	}
	for id := range p.raw {
		ids[id] = true
	}
	for _, id := range sortedKeys(ids) {
		fs := FixtureState{FixtureID: id, Look: p.looks[id], Raw: maps.Clone(p.raw[id])}
		if fs.Raw == nil {
			fs.Raw = map[string]float64{}
		}
		st.Fixtures = append(st.Fixtures, fs)
	}
	for _, fx := range p.effects {
		st.Effects = append(st.Effects, LiveEffect{ID: fx.ID, Spec: fx.Spec, FixtureIDs: slices.Clone(fx.FixtureIDs)})
	}
	return st
}

func sortedKeys(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// Record returns the programmer content of fixtures (all programmer fixtures
// if ids is empty) filtered to a preset type. Raw channels are recorded only
// for scenes (PresetAll).
func (p *Programmer) Record(ids []int, typ showfile.PresetType) ([]showfile.FixtureLook, []showfile.PresetValue) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(ids) == 0 {
		all := map[int]bool{}
		for id := range p.looks {
			all[id] = true
		}
		for id := range p.raw {
			all[id] = true
		}
		ids = sortedKeys(all)
	}
	looks := []showfile.FixtureLook{}
	raw := []showfile.PresetValue{}
	for _, id := range ids {
		if l := p.looks[id].Filter(typ); !l.IsEmpty() {
			looks = append(looks, showfile.FixtureLook{FixtureID: id, Look: l})
		}
		if typ == showfile.PresetAll {
			names := slices.Sorted(maps.Keys(p.raw[id]))
			for _, name := range names {
				raw = append(raw, showfile.PresetValue{FixtureID: id, Attribute: name, Value: p.raw[id][name]})
			}
		}
	}
	return looks, raw
}

// ApplyPreset loads a preset into the programmer. A generic look goes to
// ids; recorded content goes to its own fixtures (restricted to ids when
// given). Legacy raw values are lifted to semantic attributes where possible.
func (p *Programmer) ApplyPreset(pr *showfile.Preset, ids []int) error {
	if pr.IsGeneric() {
		if len(ids) == 0 && len(pr.Fixtures) == 0 && len(pr.Values) == 0 {
			return errors.New("select fixtures to apply this preset to")
		}
		if err := p.SetLook(ids, *pr.Look); err != nil {
			return err
		}
	}
	use := func(id int) bool { return len(ids) == 0 || slices.Contains(ids, id) }
	for _, f := range pr.Fixtures {
		if use(f.FixtureID) {
			if err := p.SetLook([]int{f.FixtureID}, f.Look); err != nil {
				return err
			}
		}
	}
	lifted := map[int]*showfile.Look{}
	var order []int
	for _, v := range pr.Values {
		if !use(v.FixtureID) {
			continue
		}
		p.mu.Lock()
		prof, ok := p.rig.Profiles[v.FixtureID]
		p.mu.Unlock()
		if !ok {
			continue
		}
		l := lifted[v.FixtureID]
		if l == nil {
			l = &showfile.Look{}
			lifted[v.FixtureID] = l
			order = append(order, v.FixtureID)
		}
		if !prof.Lift(v.Attribute, v.Value, l) {
			p.SetRaw([]int{v.FixtureID}, v.Attribute, v.Value)
		}
	}
	for _, id := range order {
		if l := lifted[id]; !l.IsEmpty() {
			if err := p.SetLook([]int{id}, *l); err != nil {
				return err
			}
		}
	}
	return nil
}
