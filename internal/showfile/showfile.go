// Package showfile implements persistence of LumenOS shows in the .lshow
// format: indented JSON with an explicit schema version.
package showfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lumenos/internal/fixture"
	"lumenos/internal/output"
)

// Extension is the show file extension, including the dot.
const Extension = ".lshow"

// SchemaVersion is the current show file schema version.
//
// History:
//   - 1: initial format
//   - 2: 3D transform per patched fixture (position, rotation, riggingType)
//     and the stage / room configuration (dimensions, trusses, haze)
//   - 3: semantic looks, typed presets with per-fixture looks, group tags and
//     colours, stage points of interest, global BPM, timelines with cue / FX /
//     master tracks
const SchemaVersion = 3

// PatchedFixture is a fixture instance placed in the DMX address space.
type PatchedFixture struct {
	ID           int    `json:"id"` // user-facing fixture number, unique
	Name         string `json:"name"`
	DefinitionID string `json:"definitionId"`
	Mode         string `json:"mode"`
	Universe     int    `json:"universe"` // 1-based
	Address      int    `json:"address"`  // 1-based start address

	// Layout is the fixture's place on the 2D stage plot; nil while the
	// fixture has not been placed yet.
	Layout *Placement `json:"layout,omitempty"`

	// Position and Rotation place the fixture in the 3D visualizer (see Vec3
	// for the coordinate system). Rotation is in degrees, Euler order XYZ.
	// At zero rotation the beam points along +Y (straight up), so a fixture
	// hanging from a truss typically has Rotation.X = 180.
	Position Vec3 `json:"position"`
	Rotation Vec3 `json:"rotation"`
	// RiggingType says how the fixture is mounted; empty if unspecified.
	RiggingType RiggingType `json:"riggingType,omitempty"`
}

// Placement is a fixture's position on the stage plot. Units are metres,
// with X to the right and Y towards the audience (downstage); the origin is
// downstage centre. Rotation is in degrees, clockwise, 0 = facing the audience.
type Placement struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
}

// Group is a named selection of fixtures. The order of FixtureIDs is
// significant: chases and waves run in this order.
type Group struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	FixtureIDs []int  `json:"fixtureIds"`
	// Tags describe the role of the group ("wash", "spot", "beam", "front",
	// "truss", …) so users and AI can address fixtures by purpose.
	Tags []string `json:"tags"`
	// Color is the tile colour in the UI ("#rrggbb"), empty = automatic.
	Color string `json:"color,omitempty"`
}

// Well-known group tags (free-form tags are allowed as well).
var GroupTags = []string{"wash", "spot", "beam", "blinder", "strobe", "pixel", "front", "back", "side", "top", "truss", "floor", "audience"}

// PresetValue is one raw channel value stored in a preset.
type PresetValue struct {
	FixtureID int     `json:"fixtureId"`
	Attribute string  `json:"attribute"` // channel name within the fixture mode
	Value     float64 `json:"value"`     // 0..1
}

// FixtureLook is the semantic state of one fixture in a preset.
type FixtureLook struct {
	FixtureID int  `json:"fixtureId"`
	Look      Look `json:"look"`
}

// PresetType categorises presets like most lighting consoles do.
type PresetType string

const (
	PresetIntensity PresetType = "intensity"
	PresetColor     PresetType = "color"
	PresetPosition  PresetType = "position"
	PresetBeam      PresetType = "beam"
	PresetAll       PresetType = "all"
)

// Preset (palette) stores attributes of one category.
//
// A preset can hold a generic Look, which applies to any fixture it is
// used on ("Red", "Center stage"), and/or recorded per-fixture content
// (Fixtures: semantic looks, Values: raw channels without a semantic
// meaning). Scenes ("all") are usually recorded.
type Preset struct {
	ID       int           `json:"id"`
	Name     string        `json:"name"`
	Type     PresetType    `json:"type"`
	Look     *Look         `json:"look,omitempty"`
	Fixtures []FixtureLook `json:"fixtures"`
	Values   []PresetValue `json:"values"`
}

// IsGeneric reports whether the preset can be applied to any fixtures.
func (p *Preset) IsGeneric() bool { return !p.Look.IsEmpty() }

// Show is the persisted show document.
type Show struct {
	SchemaVersion int       `json:"schemaVersion"`
	Name          string    `json:"name"`
	CreatedAt     time.Time `json:"createdAt"`
	ModifiedAt    time.Time `json:"modifiedAt"`
	Universes     int       `json:"universes"`
	// BPM is the global tempo for live effects.
	BPM float64 `json:"bpm"`

	Patch   []PatchedFixture      `json:"patch"`
	Outputs []output.OutputConfig `json:"outputs"`
	Groups  []Group               `json:"groups"`
	Presets []Preset              `json:"presets"`
	// Stage is the performance space shown in the 3D visualizer.
	Stage     Stage      `json:"stage"`
	Timelines []Timeline `json:"timelines"`
	// Fixtures embeds every non-builtin definition used by the patch, so a show
	// file is self-contained and portable between machines.
	Fixtures []fixture.FixtureDefinition `json:"fixtures"`
}

// New returns an empty show with sensible defaults.
func New(name string) *Show {
	now := time.Now().UTC().Truncate(time.Second)
	return &Show{
		SchemaVersion: SchemaVersion,
		Name:          name,
		CreatedAt:     now,
		ModifiedAt:    now,
		Universes:     4,
		BPM:           DefaultBPM,
		Patch:         []PatchedFixture{},
		Outputs:       []output.OutputConfig{},
		Groups:        []Group{},
		Presets:       []Preset{},
		Stage:         DefaultStage(),
		Timelines:     []Timeline{},
		Fixtures:      []fixture.FixtureDefinition{},
	}
}

// Validate performs structural checks independent of the fixture library.
func (s *Show) Validate() error {
	ids := map[int]bool{}
	for _, p := range s.Patch {
		if p.ID <= 0 {
			return fmt.Errorf("fixture %q has invalid id %d", p.Name, p.ID)
		}
		if ids[p.ID] {
			return fmt.Errorf("duplicate fixture id %d", p.ID)
		}
		ids[p.ID] = true
		if p.Universe < 1 || p.Address < 1 || p.Address > 512 {
			return fmt.Errorf("fixture %d has invalid address %d.%d", p.ID, p.Universe, p.Address)
		}
		if !p.Position.Finite() || !p.Rotation.Finite() {
			return fmt.Errorf("fixture %d has an invalid 3D position", p.ID)
		}
		if !p.RiggingType.Valid() {
			return fmt.Errorf("fixture %d has unknown rigging type %q", p.ID, p.RiggingType)
		}
	}
	if math.IsNaN(s.BPM) || s.BPM < MinBPM || s.BPM > MaxBPM {
		return fmt.Errorf("bpm must be %d–%d", MinBPM, MaxBPM)
	}
	if err := s.Stage.Validate(); err != nil {
		return err
	}
	groupIDs := map[int]bool{}
	for _, g := range s.Groups {
		if g.ID <= 0 || groupIDs[g.ID] {
			return fmt.Errorf("group %q has an invalid or duplicate id", g.Name)
		}
		groupIDs[g.ID] = true
		if g.Color != "" {
			if _, _, _, err := ParseHex(g.Color); err != nil {
				return fmt.Errorf("group %q: %w", g.Name, err)
			}
		}
	}
	presetIDs := map[int]bool{}
	for _, p := range s.Presets {
		if p.ID <= 0 || presetIDs[p.ID] {
			return fmt.Errorf("preset %q has an invalid or duplicate id", p.Name)
		}
		presetIDs[p.ID] = true
		if err := p.Look.Validate(); err != nil {
			return fmt.Errorf("preset %q: %w", p.Name, err)
		}
		for _, f := range p.Fixtures {
			if err := f.Look.Validate(); err != nil {
				return fmt.Errorf("preset %q, fixture %d: %w", p.Name, f.FixtureID, err)
			}
		}
	}
	timelineIDs := map[int]bool{}
	for i := range s.Timelines {
		t := &s.Timelines[i]
		if t.ID <= 0 || timelineIDs[t.ID] {
			return fmt.Errorf("timeline %q has an invalid or duplicate id", t.Name)
		}
		timelineIDs[t.ID] = true
		if err := t.Validate(); err != nil {
			return err
		}
		for _, tr := range t.Tracks {
			for _, c := range tr.Clips {
				if c.PresetID != 0 && !presetIDs[c.PresetID] {
					return fmt.Errorf("timeline %q, clip %d: unknown preset %d", t.Name, c.ID, c.PresetID)
				}
			}
		}
	}
	return nil
}

// WithExtension appends .lshow to path if it has no or a different extension.
func WithExtension(path string) string {
	if strings.EqualFold(filepath.Ext(path), Extension) {
		return path
	}
	return path + Extension
}

// Marshal encodes the show as indented JSON.
func Marshal(s *Show) ([]byte, error) {
	if s == nil {
		return nil, errors.New("showfile: nil show")
	}
	s.SchemaVersion = SchemaVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Unmarshal decodes and migrates a show document.
func Unmarshal(data []byte) (*Show, error) {
	var head struct {
		SchemaVersion *int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("showfile: invalid JSON: %w", err)
	}
	if head.SchemaVersion == nil {
		return nil, errors.New("showfile: missing schemaVersion (not a LumenOS show file?)")
	}
	version := *head.SchemaVersion
	switch {
	case version > SchemaVersion:
		return nil, fmt.Errorf("showfile: schema version %d is newer than supported version %d", version, SchemaVersion)
	case version < 1:
		return nil, fmt.Errorf("showfile: invalid schema version %d", version)
	}

	s := New("")
	// POIs depend on the stage size: older files get them from migrateV2,
	// placed on the show's own stage, not the default one.
	s.Stage.POIs = nil
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("showfile: %w", err)
	}
	if s.Universes < 1 {
		s.Universes = 4
	}
	// Migrations. Every version up to the current one only adds fields, so
	// they run on the decoded document, oldest first.
	if version < 2 {
		migrateV1(s)
	}
	if version < 3 {
		migrateV2(s)
	}
	s.applyDefaults()
	s.SchemaVersion = SchemaVersion
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("showfile: %w", err)
	}
	return s, nil
}

// Save writes the show atomically: the data is written to "<path>.tmp",
// flushed to disk, and then renamed over the destination. A crash at any point
// leaves either the old or the new file intact, never a truncated one.
func Save(path string, s *Show) (err error) {
	if path == "" {
		return errors.New("showfile: empty path")
	}
	s.ModifiedAt = time.Now().UTC().Truncate(time.Second)
	if s.CreatedAt.IsZero() {
		s.CreatedAt = s.ModifiedAt
	}
	data, err := Marshal(s)
	if err != nil {
		return err
	}

	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("showfile: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("showfile: write: %w", err)
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("showfile: sync: %w", err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("showfile: close: %w", err)
	}
	if err = os.Rename(tmp, path); err != nil {
		return fmt.Errorf("showfile: rename: %w", err)
	}
	syncDir(filepath.Dir(path))
	return nil
}

// syncDir makes the rename durable on POSIX systems (best effort).
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}

// Load reads and validates a show file.
func Load(path string) (*Show, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("showfile: %w", err)
	}
	return Unmarshal(data)
}
