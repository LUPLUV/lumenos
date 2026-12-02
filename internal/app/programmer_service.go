package app

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"lumenos/internal/programmer"
	"lumenos/internal/showfile"
)

// ProgrammerService is the live programmer: selection (shared by all
// windows), semantic looks, raw channels, aiming and live effects.
type ProgrammerService struct {
	c *Console
}

// NewProgrammerService creates the service.
func NewProgrammerService(c *Console) *ProgrammerService { return &ProgrammerService{c: c} }

// FixtureCaps describes what a patched fixture can do.
type FixtureCaps struct {
	FixtureID   int      `json:"fixtureId"`
	Kind        string   `json:"kind"`
	Caps        []string `json:"caps"`
	ColorSystem string   `json:"colorSystem"`
}

// GetState returns the programmer content, live effects and selection.
func (s *ProgrammerService) GetState() programmer.State { return s.c.Programmer.State() }

// GetCapabilities returns the semantic capabilities of every fixture.
func (s *ProgrammerService) GetCapabilities() []FixtureCaps {
	rig := s.c.Rig()
	out := make([]FixtureCaps, 0, len(rig.IDs))
	for _, id := range rig.IDs {
		p := rig.Profiles[id]
		out = append(out, FixtureCaps{FixtureID: id, Kind: string(p.Kind), Caps: p.Caps(), ColorSystem: p.ColorSystem()})
	}
	return out
}

// GetSelection returns the selected fixtures.
func (s *ProgrammerService) GetSelection() []int { return s.c.Programmer.Selection() }

// SetSelection replaces the selection (broadcast to all windows).
func (s *ProgrammerService) SetSelection(ids []int) []int { return s.c.Programmer.SetSelection(ids) }

func (s *ProgrammerService) targets(ids []int) ([]int, error) {
	if len(ids) == 0 {
		ids = s.c.Programmer.Selection()
	}
	if len(ids) == 0 {
		return nil, errors.New("select fixtures first")
	}
	return ids, nil
}

// SetLook merges semantic attributes into the programmer for fixtures (the
// selection if ids is empty).
func (s *ProgrammerService) SetLook(ids []int, look showfile.Look) error {
	ids, err := s.targets(ids)
	if err != nil {
		return err
	}
	return s.c.Programmer.SetLook(ids, look)
}

// SetChannel sets a raw channel by name (for attributes without a semantic
// meaning, e.g. "Gobo Rotation").
func (s *ProgrammerService) SetChannel(ids []int, channel string, value float64) error {
	ids, err := s.targets(ids)
	if err != nil {
		return err
	}
	s.c.Programmer.SetRaw(ids, channel, value)
	return nil
}

// SetCellColor sets the colour (#rrggbb) of specific 1-based pixel cells on
// multi-cell fixtures (the selection if ids is empty).
func (s *ProgrammerService) SetCellColor(ids []int, cells []int, hex string) error {
	ids, err := s.targets(ids)
	if err != nil {
		return err
	}
	return s.c.Programmer.SetCellColor(ids, cells, hex)
}

// AimAt points the selected moving heads (or ids) at a 3D point.
func (s *ProgrammerService) AimAt(ids []int, point showfile.Vec3) error {
	ids, err := s.targets(ids)
	if err != nil {
		return err
	}
	return s.c.Programmer.AimAt(ids, showfile.Target{Point: &point})
}

// AimAtPOI points the selected moving heads (or ids) at a point of interest.
func (s *ProgrammerService) AimAtPOI(ids []int, poiID int) error {
	ids, err := s.targets(ids)
	if err != nil {
		return err
	}
	return s.c.Programmer.AimAt(ids, showfile.Target{POI: poiID})
}

// Highlight puts fixtures (selection if empty) at full white.
func (s *ProgrammerService) Highlight(ids []int) error {
	ids, err := s.targets(ids)
	if err != nil {
		return err
	}
	s.c.Programmer.Highlight(ids)
	return nil
}

// Release removes fixtures from the programmer (their values and effects).
func (s *ProgrammerService) Release(ids []int) {
	if len(ids) > 0 {
		s.c.Programmer.Release(ids)
	}
}

// Clear empties the programmer: all values and live effects.
func (s *ProgrammerService) Clear() { s.c.Programmer.Release(nil) }

// StartEffect runs a parametric effect live. If the effect's fixture set is
// empty, the selection is used. Returns the effect ID.
func (s *ProgrammerService) StartEffect(spec showfile.EffectSpec) (int, error) {
	if spec.Fixtures.IsAll() {
		sel := s.c.Programmer.Selection()
		if len(sel) == 0 {
			return 0, errors.New("select fixtures first")
		}
		spec.Fixtures = showfile.FixtureSet{FixtureIDs: sel}
	}
	return s.c.Programmer.StartEffect(spec)
}

// StopEffect stops a live effect (0 = all).
func (s *ProgrammerService) StopEffect(id int) { s.c.Programmer.StopEffect(id) }

/* ---------------------------------------------------------------- tempo */

// TempoService is the global tempo for live effects (tap tempo included).
type TempoService struct {
	c *Console
}

// NewTempoService creates the service.
func NewTempoService(c *Console) *TempoService { return &TempoService{c: c} }

// GetTempo returns the global tempo.
func (s *TempoService) GetTempo() TempoInfo {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	return TempoInfo{BPM: s.c.show.BPM}
}

// SetBPM sets the global tempo (stored in the show).
func (s *TempoService) SetBPM(bpm float64) (TempoInfo, error) {
	if math.IsNaN(bpm) || bpm < showfile.MinBPM || bpm > showfile.MaxBPM {
		return s.GetTempo(), fmt.Errorf("bpm must be %d–%d", showfile.MinBPM, showfile.MaxBPM)
	}
	bpm = math.Round(bpm*10) / 10
	err := s.c.mutate(func(show *showfile.Show) error {
		show.BPM = bpm
		return nil
	})
	info := TempoInfo{BPM: bpm}
	if err == nil {
		s.c.emitEvent(EventTempo, info)
	}
	return info, err
}

// Tap registers a tap; after two taps the tempo follows the tapping.
func (s *TempoService) Tap() TempoInfo {
	if bpm, ok := s.c.Tapper.Tap(time.Now()); ok {
		info, _ := s.SetBPM(bpm)
		return info
	}
	return s.GetTempo()
}

// Beat returns the live effect beat position (for a beat LED).
func (s *TempoService) Beat() float64 { return s.c.FX.Beat() }

/* -------------------------------------------------------------- presets */

// PresetService manages typed presets (palettes and scenes).
type PresetService struct {
	c *Console
}

// NewPresetService creates the service.
func NewPresetService(c *Console) *PresetService { return &PresetService{c: c} }

// ListPresets returns all presets.
func (s *PresetService) ListPresets() []showfile.Preset {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	return slices.Clone(s.c.show.Presets)
}

func validType(t showfile.PresetType) bool {
	switch t {
	case showfile.PresetIntensity, showfile.PresetColor, showfile.PresetPosition, showfile.PresetBeam, showfile.PresetAll:
		return true
	}
	return false
}

// SavePreset creates (ID 0) or updates a generic preset: a look that works
// on any fixture (e.g. a colour, a point of interest, a beam setting).
// Recorded content of an existing preset is kept.
func (s *PresetService) SavePreset(p showfile.Preset) (showfile.Preset, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || !validType(p.Type) {
		return p, errors.New("preset needs a name and a valid type")
	}
	if p.Look != nil {
		l := p.Look.Filter(p.Type)
		if err := l.Validate(); err != nil {
			return p, err
		}
		p.Look = &l
	}
	err := s.c.mutate(func(show *showfile.Show) error {
		if p.ID == 0 {
			if p.Look.IsEmpty() {
				return errors.New("the preset has no attributes of its type")
			}
			p.ID = nextID(show.Presets, func(x showfile.Preset) int { return x.ID })
			p.Fixtures, p.Values = []showfile.FixtureLook{}, []showfile.PresetValue{}
			show.Presets = append(show.Presets, p)
			return nil
		}
		for i := range show.Presets {
			if show.Presets[i].ID == p.ID {
				ex := &show.Presets[i]
				ex.Name, ex.Type, ex.Look = p.Name, p.Type, p.Look
				p = *ex
				return nil
			}
		}
		return fmt.Errorf("preset %d not found", p.ID)
	})
	return p, err
}

// RecordPreset stores the programmer content of fixtures (all programmer
// fixtures if ids is empty) as a new preset of the given type.
func (s *PresetService) RecordPreset(name string, typ showfile.PresetType, ids []int) (showfile.Preset, error) {
	if !validType(typ) {
		return showfile.Preset{}, fmt.Errorf("unknown preset type %q", typ)
	}
	looks, raw := s.c.Programmer.Record(ids, typ)
	if len(looks) == 0 && len(raw) == 0 {
		return showfile.Preset{}, fmt.Errorf("the programmer holds no %s values for these fixtures", typ)
	}
	p := showfile.Preset{Name: strings.TrimSpace(name), Type: typ, Fixtures: looks, Values: raw}
	err := s.c.mutate(func(show *showfile.Show) error {
		p.ID = nextID(show.Presets, func(x showfile.Preset) int { return x.ID })
		if p.Name == "" {
			p.Name = fmt.Sprintf("%s %d", strings.ToUpper(string(typ[:1]))+string(typ[1:]), p.ID)
		}
		show.Presets = append(show.Presets, p)
		return nil
	})
	return p, err
}

// ApplyPreset loads a preset into the programmer: generic looks go to the
// fixtures given (the selection if empty), recorded content to its own
// fixtures.
func (s *PresetService) ApplyPreset(id int, ids []int) error {
	s.c.mu.RLock()
	var pr *showfile.Preset
	for i := range s.c.show.Presets {
		if s.c.show.Presets[i].ID == id {
			cp := s.c.show.Presets[i]
			pr = &cp
		}
	}
	s.c.mu.RUnlock()
	if pr == nil {
		return fmt.Errorf("preset %d not found", id)
	}
	if len(ids) == 0 {
		ids = s.c.Programmer.Selection()
	}
	return s.c.Programmer.ApplyPreset(pr, ids)
}

// DeletePreset removes a preset. Timeline clips using it are removed too.
func (s *PresetService) DeletePreset(id int) error {
	return s.c.mutate(func(show *showfile.Show) error {
		show.Presets = slices.DeleteFunc(show.Presets, func(p showfile.Preset) bool { return p.ID == id })
		for ti := range show.Timelines {
			for tri := range show.Timelines[ti].Tracks {
				tr := &show.Timelines[ti].Tracks[tri]
				tr.Clips = slices.DeleteFunc(tr.Clips, func(c showfile.Clip) bool { return c.PresetID == id && c.Look.IsEmpty() })
				for ci := range tr.Clips {
					if tr.Clips[ci].PresetID == id {
						tr.Clips[ci].PresetID = 0 // keep the clip's own look
					}
				}
			}
		}
		return nil
	})
}
