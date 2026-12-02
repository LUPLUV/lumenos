// Package fixture defines LumenOS' canonical fixture model and importers that
// convert third-party formats (Open Fixture Library, GDTF) into it.
package fixture

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ChannelType is the canonical attribute of a DMX channel.
type ChannelType string

const (
	TypeDimmer       ChannelType = "Dimmer"
	TypeRed          ChannelType = "Red"
	TypeGreen        ChannelType = "Green"
	TypeBlue         ChannelType = "Blue"
	TypeWhite        ChannelType = "White"
	TypeAmber        ChannelType = "Amber"
	TypeUV           ChannelType = "UV"
	TypeCyan         ChannelType = "Cyan"
	TypeMagenta      ChannelType = "Magenta"
	TypeYellow       ChannelType = "Yellow"
	TypeCTO          ChannelType = "CTO"
	TypePan          ChannelType = "Pan"
	TypeTilt         ChannelType = "Tilt"
	TypeSpeed        ChannelType = "Speed"
	TypeStrobe       ChannelType = "Strobe"
	TypeShutter      ChannelType = "Shutter"
	TypeColorWheel   ChannelType = "ColorWheel"
	TypeGobo          ChannelType = "Gobo"
	TypeGoboRotation  ChannelType = "GoboRotation"
	TypePrism         ChannelType = "Prism"
	TypePrismRotation ChannelType = "PrismRotation"
	TypeFocus         ChannelType = "Focus"
	TypeZoom         ChannelType = "Zoom"
	TypeIris         ChannelType = "Iris"
	TypeFrost        ChannelType = "Frost"
	TypeEffect       ChannelType = "Effect"
	TypeControl      ChannelType = "Control"
	TypeGeneric      ChannelType = "Generic"
)

// AllChannelTypes lists every known channel type (for UIs and validation).
var AllChannelTypes = []ChannelType{
	TypeDimmer, TypeRed, TypeGreen, TypeBlue, TypeWhite, TypeAmber, TypeUV,
	TypeCyan, TypeMagenta, TypeYellow, TypeCTO, TypePan, TypeTilt, TypeSpeed,
	TypeStrobe, TypeShutter, TypeColorWheel, TypeGobo, TypeGoboRotation,
	TypePrism, TypePrismRotation, TypeFocus, TypeZoom, TypeIris, TypeFrost, TypeEffect, TypeControl,
	TypeGeneric,
}

// IsColorMix reports whether the type is an additive/subtractive colour emitter.
func (t ChannelType) IsColorMix() bool {
	switch t {
	case TypeRed, TypeGreen, TypeBlue, TypeWhite, TypeAmber, TypeUV:
		return true
	}
	return false
}

// Resolution is the number of bytes a channel occupies.
type Resolution int

const (
	Bit8  Resolution = 1
	Bit16 Resolution = 2
)

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Capability describes a DMX value range of a channel.
type Capability struct {
	From        int    `json:"from"`
	To          int    `json:"to"`
	Description string `json:"description"`
	// Color is an optional "#rrggbb" hex colour for ColorWheel capabilities,
	// used for nearest-RGB matching across mixed fixtures and UI swatches.
	Color string `json:"color,omitempty"`
	// Color2 is an optional second "#rrggbb" hex colour for split-colour
	// ColorWheel slots (half Color / half Color2).
	Color2 string `json:"color2,omitempty"`
	// WheelMode classifies ColorWheel capabilities:
	// "" / "solid", "split", "scroll_cw", "scroll_ccw".
	WheelMode string `json:"wheelMode,omitempty"`
	// Image is an optional compact data URI (e.g. data:image/png;base64,...)
	// for Gobo or Prism capabilities, shown in the programmer and projected in 3D.
	Image string `json:"image,omitempty"`
	// ShutterKind optionally classifies Shutter/Strobe capabilities as
	// "open", "closed", or "strobe".
	ShutterKind string `json:"shutterKind,omitempty"`
	// RotationMode classifies Gobo / GoboRotation capabilities:
	// "", "stop", "index", "cw", "ccw", "shake".
	RotationMode string `json:"rotationMode,omitempty"`
	// PrismKind classifies Prism capabilities:
	// "", "none", "circular", "linear", "random".
	PrismKind string `json:"prismKind,omitempty"`
	// PrismFacets is the number of beams/spots for a prism (e.g. 3, 5, 8).
	PrismFacets int `json:"prismFacets,omitempty"`
}

// MatrixLayout describes the 2D pixel grid of a multi-cell fixture mode.
type MatrixLayout struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// Channel is one logical attribute of a mode. A 16-bit channel occupies two DMX
// slots: Offset (coarse) and FineOffset (fine), which need not be adjacent.
type Channel struct {
	Name         string       `json:"name"`
	Type         ChannelType  `json:"type"`
	Resolution   Resolution   `json:"resolution"`
	Offset       int          `json:"offset"`               // 0-based slot of the coarse byte
	FineOffset   int          `json:"fineOffset,omitempty"` // 0-based slot of the fine byte (16-bit only)
	Default      float64      `json:"default"`              // 0..1
	Highlight    float64      `json:"highlight"`            // 0..1
	// Cell is 0 for main/master fixture channels, or 1..N for pixel/segment channels.
	Cell         int          `json:"cell,omitempty"`
	Capabilities []Capability `json:"capabilities,omitempty"`
}

// Is16Bit reports whether the channel has a fine byte.
func (c Channel) Is16Bit() bool { return c.Resolution == Bit16 }

// Mode is a DMX personality of a fixture.
type Mode struct {
	Name      string        `json:"name"`
	ShortName string        `json:"shortName,omitempty"`
	Footprint int           `json:"footprint"` // number of DMX slots
	Matrix    *MatrixLayout `json:"matrix,omitempty"`
	Channels  []Channel     `json:"channels"`
}

// CellCount returns the number of pixel/segment cells in the mode (0 if single-cell).
func (m Mode) CellCount() int {
	maxCell := 0
	for _, c := range m.Channels {
		if c.Cell > maxCell {
			maxCell = c.Cell
		}
	}
	return maxCell
}

// HasDimmer reports whether the mode has a dedicated intensity channel.
func (m Mode) HasDimmer() bool {
	for _, c := range m.Channels {
		if c.Type == TypeDimmer {
			return true
		}
	}
	return false
}

// IsIntensity reports whether a channel of this mode should be treated as
// intensity (HTP, scaled by grand master). Without a dedicated dimmer, colour
// mixing channels act as a virtual dimmer.
func (m Mode) IsIntensity(c Channel) bool {
	if c.Type == TypeDimmer {
		return true
	}
	return c.Type.IsColorMix() && !m.HasDimmer()
}

// Channel returns the channel with the given name.
func (m Mode) Channel(name string) (Channel, bool) {
	for _, c := range m.Channels {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return Channel{}, false
}

// Validate checks that the mode's channels fit its footprint and don't overlap.
func (m Mode) Validate() error {
	if m.Footprint < 1 || m.Footprint > 512 {
		return fmt.Errorf("mode %q: invalid footprint %d", m.Name, m.Footprint)
	}
	used := make([]string, m.Footprint)
	claim := func(off int, name string) error {
		if off < 0 || off >= m.Footprint {
			return fmt.Errorf("mode %q: channel %q offset %d outside footprint %d", m.Name, name, off+1, m.Footprint)
		}
		if used[off] != "" {
			return fmt.Errorf("mode %q: channels %q and %q overlap at offset %d", m.Name, used[off], name, off+1)
		}
		used[off] = name
		return nil
	}
	for _, c := range m.Channels {
		if err := claim(c.Offset, c.Name); err != nil {
			return err
		}
		if c.Is16Bit() {
			if err := claim(c.FineOffset, c.Name+" fine"); err != nil {
				return err
			}
		}
		maxDMX := 255
		if c.Is16Bit() {
			maxDMX = 65535
		}
		for _, cap := range c.Capabilities {
			if cap.From < 0 || cap.To > maxDMX || cap.From > cap.To {
				return fmt.Errorf("mode %q: channel %q capability %q has invalid DMX range %d–%d", m.Name, c.Name, cap.Description, cap.From, cap.To)
			}
			if cap.Color != "" && !hexColorRe.MatchString(cap.Color) {
				return fmt.Errorf("mode %q: channel %q capability %q has invalid colour %q (expected #rrggbb)", m.Name, c.Name, cap.Description, cap.Color)
			}
			if cap.Color2 != "" && !hexColorRe.MatchString(cap.Color2) {
				return fmt.Errorf("mode %q: channel %q capability %q has invalid second colour %q (expected #rrggbb)", m.Name, c.Name, cap.Description, cap.Color2)
			}
			switch cap.WheelMode {
			case "", "solid", "split", "scroll_cw", "scroll_ccw":
			default:
				return fmt.Errorf("mode %q: channel %q capability %q has invalid wheel mode %q", m.Name, c.Name, cap.Description, cap.WheelMode)
			}
			switch cap.ShutterKind {
			case "", "open", "closed", "strobe":
			default:
				return fmt.Errorf("mode %q: channel %q capability %q has invalid shutter kind %q", m.Name, c.Name, cap.Description, cap.ShutterKind)
			}
			switch cap.RotationMode {
			case "", "stop", "index", "cw", "ccw", "shake":
			default:
				return fmt.Errorf("mode %q: channel %q capability %q has invalid rotation mode %q", m.Name, c.Name, cap.Description, cap.RotationMode)
			}
			switch cap.PrismKind {
			case "", "none", "circular", "linear", "random":
			default:
				return fmt.Errorf("mode %q: channel %q capability %q has invalid prism kind %q", m.Name, c.Name, cap.Description, cap.PrismKind)
			}
			if cap.PrismFacets < 0 || cap.PrismFacets > 64 {
				return fmt.Errorf("mode %q: channel %q capability %q has invalid prism facets %d (0–64)", m.Name, c.Name, cap.Description, cap.PrismFacets)
			}
		}
	}
	return nil
}

// Source identifies where a definition came from.
type Source string

const (
	SourceBuiltin Source = "builtin"
	SourceOFL     Source = "ofl"
	SourceGDTF    Source = "gdtf"
	SourceUser    Source = "user"
)

// FixtureDefinition is the canonical fixture type description.
type FixtureDefinition struct {
	ID           string `json:"id"`
	Manufacturer string `json:"manufacturer"`
	Name         string `json:"name"`
	ShortName    string `json:"shortName,omitempty"`
	Category     string `json:"category,omitempty"`
	Source       Source `json:"source"`
	Modes        []Mode `json:"modes"`
	// PanRange and TiltRange are the mechanical movement ranges in degrees
	// (full DMX range). Zero means unknown; see PanTiltRange.
	PanRange  float64 `json:"panRange,omitempty"`
	TiltRange float64 `json:"tiltRange,omitempty"`
}

// Default movement ranges for fixtures that do not specify them, in degrees.
const (
	DefaultPanRange  = 540
	DefaultTiltRange = 270
)

// PanTiltRange returns the movement ranges, falling back to the defaults.
func (d *FixtureDefinition) PanTiltRange() (pan, tilt float64) {
	pan, tilt = d.PanRange, d.TiltRange
	if pan <= 0 {
		pan = DefaultPanRange
	}
	if tilt <= 0 {
		tilt = DefaultTiltRange
	}
	return pan, tilt
}

// Mode returns the mode with the given name.
func (d *FixtureDefinition) Mode(name string) (Mode, bool) {
	for _, m := range d.Modes {
		if m.Name == name {
			return m, true
		}
	}
	return Mode{}, false
}

// Validate checks the definition for structural errors.
func (d *FixtureDefinition) Validate() error {
	if d.Name == "" {
		return errors.New("fixture definition without name")
	}
	if len(d.Modes) == 0 {
		return fmt.Errorf("fixture %q has no modes", d.Name)
	}
	for _, m := range d.Modes {
		if err := m.Validate(); err != nil {
			return fmt.Errorf("fixture %q: %w", d.Name, err)
		}
	}
	return nil
}

// EnsureID assigns a stable ID derived from manufacturer and name if missing.
func (d *FixtureDefinition) EnsureID() {
	if d.ID == "" {
		d.ID = MakeID(d.Manufacturer, d.Name)
	}
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// MakeID builds a slug like "generic/rgbw-4ch".
func MakeID(manufacturer, name string) string {
	slug := func(s string) string {
		s = nonSlug.ReplaceAllString(strings.ToLower(s), "-")
		s = strings.Trim(s, "-")
		if s == "" {
			return "unknown"
		}
		return s
	}
	return slug(manufacturer) + "/" + slug(name)
}

// Summary is a lightweight description for listings.
type Summary struct {
	ID           string        `json:"id"`
	Manufacturer string        `json:"manufacturer"`
	Name         string        `json:"name"`
	Category     string        `json:"category"`
	Source       Source        `json:"source"`
	Modes        []ModeSummary `json:"modes"`
}

// ModeSummary is a lightweight description of a mode.
type ModeSummary struct {
	Name      string `json:"name"`
	Footprint int    `json:"footprint"`
}

// Summary returns a lightweight description of the definition.
func (d *FixtureDefinition) Summary() Summary {
	s := Summary{ID: d.ID, Manufacturer: d.Manufacturer, Name: d.Name, Category: d.Category, Source: d.Source}
	for _, m := range d.Modes {
		s.Modes = append(s.Modes, ModeSummary{Name: m.Name, Footprint: m.Footprint})
	}
	return s
}
