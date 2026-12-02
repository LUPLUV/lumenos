package app

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"lumenos/internal/engine"
	"lumenos/internal/fixture"
	"lumenos/internal/showfile"
)

// PatchService manages the fixture library, the patch, groups and presets.
type PatchService struct {
	c *Console
}

// NewPatchService creates the service.
func NewPatchService(c *Console) *PatchService { return &PatchService{c: c} }

// PatchEntry is a patched fixture enriched with its type information.
type PatchEntry struct {
	showfile.PatchedFixture
	Manufacturer string            `json:"manufacturer"`
	Model        string            `json:"model"`
	Footprint    int               `json:"footprint"`
	Channels     []fixture.Channel `json:"channels"`
	Missing      bool              `json:"missing"` // fixture type not in library
	// Kind and Caps come from the semantic layer (see programmer.Profile);
	// PanRange/TiltRange are the movement ranges in degrees, shared with
	// the 3D visualizer so it moves heads exactly like the kinematics.
	Kind      string                `json:"kind"`
	Caps      []string              `json:"caps"`
	PanRange  float64               `json:"panRange"`
	TiltRange float64               `json:"tiltRange"`
	Matrix    *fixture.MatrixLayout `json:"matrix,omitempty"`
	CellCount int                   `json:"cellCount,omitempty"`
}

// ListDefinitions returns all fixture types in the library.
func (s *PatchService) ListDefinitions() []fixture.Summary {
	defs := s.c.Library.List()
	out := make([]fixture.Summary, len(defs))
	for i, d := range defs {
		out[i] = d.Summary()
	}
	return out
}

// GetDefinition returns the full definition of a fixture type.
func (s *PatchService) GetDefinition(id string) (*fixture.FixtureDefinition, error) {
	d, ok := s.c.Library.Get(id)
	if !ok {
		return nil, fmt.Errorf("unknown fixture type %q", id)
	}
	return d, nil
}

// ImportFixture shows a file dialog and imports an OFL (.json) or GDTF
// (.gdtf) file. Returns nil if the dialog was cancelled.
func (s *PatchService) ImportFixture() (*fixture.Summary, error) {
	app := application.Get()
	if app == nil {
		return nil, errors.New("application not running")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle("Import Fixture").
		CanChooseFiles(true).
		AddFilter("Fixture files (*.json, *.gdtf)", "*.json;*.gdtf").
		AddFilter("Open Fixture Library (*.json)", "*.json").
		AddFilter("GDTF (*.gdtf)", "*.gdtf").
		PromptForSingleSelection()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil
	}
	return s.ImportFixtureFile(path)
}

// ImportFixtureFile imports a fixture file from a path.
func (s *PatchService) ImportFixtureFile(path string) (*fixture.Summary, error) {
	def, err := s.c.Library.ImportFile(path)
	if err != nil {
		return nil, err
	}
	sum := def.Summary()
	return &sum, nil
}

// SaveDefinition creates or updates a custom/imported fixture definition in
// the library, persists it to disk, and immediately rebuilds the live patch,
// rig, programmer, and timelines so patched fixtures reflect the change.
func (s *PatchService) SaveDefinition(def fixture.FixtureDefinition) (*fixture.FixtureDefinition, error) {
	saved, err := s.c.Library.Save(&def)
	if err != nil {
		return nil, err
	}
	s.c.mu.Lock()
	s.c.rebuildLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return saved, nil
}

// DuplicateDefinition clones any fixture definition (including built-ins) as
// a new editable user fixture in the library.
func (s *PatchService) DuplicateDefinition(id, name string) (*fixture.FixtureDefinition, error) {
	return s.c.Library.Duplicate(id, name)
}

// DeleteDefinition removes a custom or imported fixture definition if no
// patched fixtures currently reference it.
func (s *PatchService) DeleteDefinition(id string) error {
	s.c.mu.RLock()
	used := 0
	for _, p := range s.c.show.Patch {
		if p.DefinitionID == id {
			used++
		}
	}
	s.c.mu.RUnlock()
	if used > 0 {
		return fmt.Errorf("cannot delete: %d patched fixture(s) currently use this definition", used)
	}
	return s.c.Library.Delete(id)
}

// GetPatch returns all patched fixtures, ordered by fixture ID.
func (s *PatchService) GetPatch() []PatchEntry {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	out := make([]PatchEntry, 0, len(s.c.show.Patch))
	rig := s.c.Rig()
	for _, p := range s.c.show.Patch {
		e := PatchEntry{PatchedFixture: p, Channels: []fixture.Channel{}, Kind: "other", Caps: []string{}}
		if prof, ok := rig.Profiles[p.ID]; ok {
			e.Kind, e.Caps = string(prof.Kind), prof.Caps()
		}
		if def, ok := s.c.Library.Get(p.DefinitionID); ok {
			e.PanRange, e.TiltRange = def.PanTiltRange()
			e.Manufacturer, e.Model = def.Manufacturer, def.Name
			if m, ok := def.Mode(p.Mode); ok {
				e.Footprint, e.Channels = m.Footprint, m.Channels
				e.Matrix = m.Matrix
				e.CellCount = m.CellCount()
				if e.CellCount > 1 && e.Matrix == nil {
					e.Matrix = &fixture.MatrixLayout{Cols: e.CellCount, Rows: 1}
				}
			} else {
				e.Missing = true
			}
		} else {
			e.Missing = true
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AddFixturesRequest describes fixtures to patch.
type AddFixturesRequest struct {
	DefinitionID string `json:"definitionId"`
	Mode         string `json:"mode"`
	Count        int    `json:"count"`
	Name         string `json:"name"`     // base name; numbered if Count > 1
	FirstID      int    `json:"firstId"`  // 0 = next free fixture number
	Universe     int    `json:"universe"` // 1-based
	Address      int    `json:"address"`  // 0 = first free address
	Gap          int    `json:"gap"`      // extra slots between fixtures
}

// AddFixtures patches one or more fixtures of the same type consecutively.
func (s *PatchService) AddFixtures(req AddFixturesRequest) ([]showfile.PatchedFixture, error) {
	def, ok := s.c.Library.Get(req.DefinitionID)
	if !ok {
		return nil, fmt.Errorf("unknown fixture type %q", req.DefinitionID)
	}
	mode, ok := def.Mode(req.Mode)
	if !ok {
		return nil, fmt.Errorf("fixture type %q has no mode %q", def.Name, req.Mode)
	}
	count := max(req.Count, 1)
	if count > 512 {
		return nil, errors.New("too many fixtures")
	}

	s.c.mu.Lock()
	if req.Universe < 1 || req.Universe > s.c.show.Universes {
		s.c.mu.Unlock()
		return nil, fmt.Errorf("universe %d does not exist (1–%d)", req.Universe, s.c.show.Universes)
	}
	occ := s.occupancyLocked(req.Universe, 0)
	addr := req.Address
	if addr == 0 {
		addr = findFree(occ, mode.Footprint)
		if addr == 0 {
			s.c.mu.Unlock()
			return nil, fmt.Errorf("no free range of %d channels in universe %d", mode.Footprint, req.Universe)
		}
	}
	nextID := req.FirstID
	if nextID <= 0 {
		nextID = s.nextFixtureIDLocked()
	}
	usedIDs := map[int]bool{}
	for _, p := range s.c.show.Patch {
		usedIDs[p.ID] = true
	}

	var added []showfile.PatchedFixture
	for i := 0; i < count; i++ {
		for usedIDs[nextID] {
			nextID++
		}
		if addr < 1 || addr+mode.Footprint-1 > engine.ChannelsPerUniverse {
			s.c.mu.Unlock()
			return nil, fmt.Errorf("fixture %d does not fit: address %d + %d channels exceeds 512", i+1, addr, mode.Footprint)
		}
		for a := addr; a < addr+mode.Footprint; a++ {
			if occ[a] != 0 {
				s.c.mu.Unlock()
				return nil, fmt.Errorf("address %d.%d is already used by fixture %d", req.Universe, a, occ[a])
			}
		}
		name := req.Name
		if name == "" {
			name = def.Name
		}
		if count > 1 {
			name = fmt.Sprintf("%s %d", name, i+1)
		}
		pf := showfile.PatchedFixture{
			ID: nextID, Name: name, DefinitionID: def.ID, Mode: mode.Name,
			Universe: req.Universe, Address: addr,
		}
		for a := addr; a < addr+mode.Footprint; a++ {
			occ[a] = pf.ID
		}
		usedIDs[pf.ID] = true
		added = append(added, pf)
		addr += mode.Footprint + max(req.Gap, 0)
		nextID++
	}
	s.c.autoRigLocked(added)
	s.c.show.Patch = append(s.c.show.Patch, added...)
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return added, nil
}

// UpdateFixture changes name and/or address of a patched fixture.
func (s *PatchService) UpdateFixture(id int, name string, universe, address int) error {
	s.c.mu.Lock()
	idx := -1
	for i, p := range s.c.show.Patch {
		if p.ID == id {
			idx = i
		}
	}
	if idx < 0 {
		s.c.mu.Unlock()
		return fmt.Errorf("fixture %d not patched", id)
	}
	p := s.c.show.Patch[idx]
	mode, ok := s.c.modeOf(p)
	if !ok {
		s.c.mu.Unlock()
		return fmt.Errorf("fixture %d: unknown type", id)
	}
	if universe < 1 || universe > s.c.show.Universes || address < 1 || address+mode.Footprint-1 > engine.ChannelsPerUniverse {
		s.c.mu.Unlock()
		return fmt.Errorf("invalid address %d.%d for a %d-channel fixture", universe, address, mode.Footprint)
	}
	occ := s.occupancyLocked(universe, id)
	for a := address; a < address+mode.Footprint; a++ {
		if occ[a] != 0 {
			s.c.mu.Unlock()
			return fmt.Errorf("address %d.%d is already used by fixture %d", universe, a, occ[a])
		}
	}
	if name != "" {
		p.Name = name
	}
	p.Universe, p.Address = universe, address
	s.c.show.Patch[idx] = p
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return nil
}

// LayoutUpdate places, moves or unplaces one fixture on the stage plot.
type LayoutUpdate struct {
	ID     int                 `json:"id"`
	Layout *showfile.Placement `json:"layout"` // nil removes it from the plot
}

// SetFixtureLayout applies several stage plot changes at once (one undo step
// in the UI). Unknown fixtures are rejected without changing anything.
func (s *PatchService) SetFixtureLayout(updates []LayoutUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	s.c.mu.Lock()
	index := make(map[int]int, len(s.c.show.Patch))
	for i, p := range s.c.show.Patch {
		index[p.ID] = i
	}
	for _, u := range updates {
		if _, ok := index[u.ID]; !ok {
			s.c.mu.Unlock()
			return fmt.Errorf("fixture %d not patched", u.ID)
		}
		if l := u.Layout; l != nil && (math.IsNaN(l.X) || math.IsNaN(l.Y) || math.IsNaN(l.Rotation) ||
			math.IsInf(l.X, 0) || math.IsInf(l.Y, 0) || math.IsInf(l.Rotation, 0)) {
			s.c.mu.Unlock()
			return fmt.Errorf("fixture %d: invalid position", u.ID)
		}
	}
	for _, u := range updates {
		var l *showfile.Placement
		if u.Layout != nil {
			v := *u.Layout
			v.Rotation = math.Mod(math.Mod(v.Rotation, 360)+360, 360)
			l = &v
		}
		s.c.show.Patch[index[u.ID]].Layout = l
	}
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return nil
}

// RemoveFixtures unpatches fixtures and removes them from groups and presets.
func (s *PatchService) RemoveFixtures(ids []int) {
	rm := map[int]bool{}
	for _, id := range ids {
		rm[id] = true
	}
	s.c.mu.Lock()
	patch := s.c.show.Patch[:0]
	for _, p := range s.c.show.Patch {
		if !rm[p.ID] {
			patch = append(patch, p)
		}
	}
	s.c.show.Patch = patch
	for gi := range s.c.show.Groups {
		g := &s.c.show.Groups[gi]
		ids := g.FixtureIDs[:0]
		for _, id := range g.FixtureIDs {
			if !rm[id] {
				ids = append(ids, id)
			}
		}
		g.FixtureIDs = ids
	}
	for pi := range s.c.show.Presets {
		pr := &s.c.show.Presets[pi]
		vals := pr.Values[:0]
		for _, v := range pr.Values {
			if !rm[v.FixtureID] {
				vals = append(vals, v)
			}
		}
		pr.Values = vals
		pr.Fixtures = slices.DeleteFunc(pr.Fixtures, func(f showfile.FixtureLook) bool { return rm[f.FixtureID] })
	}
	for ti := range s.c.show.Timelines {
		for tri := range s.c.show.Timelines[ti].Tracks {
			tr := &s.c.show.Timelines[ti].Tracks[tri]
			for ci := range tr.Clips {
				cl := &tr.Clips[ci]
				cl.Fixtures.FixtureIDs = slices.DeleteFunc(cl.Fixtures.FixtureIDs, func(id int) bool { return rm[id] })
				if cl.Effect != nil {
					cl.Effect.Fixtures.FixtureIDs = slices.DeleteFunc(cl.Effect.Fixtures.FixtureIDs, func(id int) bool { return rm[id] })
				}
			}
		}
	}
	// The rebuild drops the removed fixtures from the programmer, which
	// releases their values.
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
}

// FindFreeAddress returns the first address in a universe where footprint
// consecutive channels are free, or 0 if there is none.
func (s *PatchService) FindFreeAddress(universe, footprint int) int {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	return findFree(s.occupancyLocked(universe, 0), max(footprint, 1))
}

// SetUniverseCount changes how many universes the show uses.
func (s *PatchService) SetUniverseCount(n int) error {
	if n < 1 || n > engine.MaxUniverses {
		return fmt.Errorf("universe count must be 1–%d", engine.MaxUniverses)
	}
	s.c.mu.Lock()
	for _, p := range s.c.show.Patch {
		if p.Universe > n {
			s.c.mu.Unlock()
			return fmt.Errorf("fixture %d is patched in universe %d", p.ID, p.Universe)
		}
	}
	s.c.show.Universes = n
	s.c.markDirtyLocked()
	s.c.Engine.Dispatch(engine.SetUniverseCount{Count: n})
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
	return nil
}

// occupancyLocked maps 1-based addresses to fixture IDs (index 0 unused).
// Fixture `ignore` is left out (for moving a fixture).
func (s *PatchService) occupancyLocked(universe, ignore int) []int {
	occ := make([]int, engine.ChannelsPerUniverse+1)
	for _, p := range s.c.show.Patch {
		if p.Universe != universe || p.ID == ignore {
			continue
		}
		mode, ok := s.c.modeOf(p)
		if !ok {
			continue
		}
		for a := p.Address; a < p.Address+mode.Footprint && a <= engine.ChannelsPerUniverse; a++ {
			occ[a] = p.ID
		}
	}
	return occ
}

func findFree(occ []int, footprint int) int {
	run := 0
	for a := 1; a <= engine.ChannelsPerUniverse; a++ {
		if occ[a] != 0 {
			run = 0
			continue
		}
		run++
		if run == footprint {
			return a - footprint + 1
		}
	}
	return 0
}

func (s *PatchService) nextFixtureIDLocked() int {
	next := 1
	for _, p := range s.c.show.Patch {
		next = max(next, p.ID+1)
	}
	return next
}

// ---- Groups -----------------------------------------------------------------

// ListGroups returns all groups.
func (s *PatchService) ListGroups() []showfile.Group {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	return append([]showfile.Group{}, s.c.show.Groups...)
}

// SaveGroup creates (ID 0) or replaces a group. The fixture order is kept
// (it is the chase / wave order); tags are normalised to lower case.
func (s *PatchService) SaveGroup(g showfile.Group) (showfile.Group, error) {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return g, errors.New("group name required")
	}
	if g.Color != "" {
		if _, _, _, err := showfile.ParseHex(g.Color); err != nil {
			return g, err
		}
	}
	g.Tags = showfile.NormaliseTags(g.Tags)
	ids := []int{}
	for _, id := range g.FixtureIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	g.FixtureIDs = ids
	err := s.c.mutate(func(show *showfile.Show) error {
		for _, id := range g.FixtureIDs {
			if _, ok := s.c.fixtureLocked(id); !ok {
				return fmt.Errorf("fixture %d not patched", id)
			}
		}
		if g.ID == 0 {
			g.ID = nextID(show.Groups, func(x showfile.Group) int { return x.ID })
			show.Groups = append(show.Groups, g)
			return nil
		}
		for i := range show.Groups {
			if show.Groups[i].ID == g.ID {
				show.Groups[i] = g
				return nil
			}
		}
		return fmt.Errorf("group %d not found", g.ID)
	})
	return g, err
}

// DeleteGroup removes a group.
func (s *PatchService) DeleteGroup(id int) {
	s.c.mu.Lock()
	groups := s.c.show.Groups[:0]
	for _, g := range s.c.show.Groups {
		if g.ID != id {
			groups = append(groups, g)
		}
	}
	s.c.show.Groups = groups
	s.c.markDirtyLocked()
	s.c.mu.Unlock()
	s.c.notifyShowChanged()
}
