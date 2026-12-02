package fixture

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// GDTF (General Device Type Format, DIN SPEC 15800) importer.
//
// A .gdtf file is a ZIP archive containing description.xml plus resources
// (wheel images, 3D models). This importer currently extracts the fixture
// identity and the DMX modes/channels of the first DMX break; geometry,
// wheels, physical descriptions and multi-break modes are not yet supported.

const gdtfDescriptionFile = "description.xml"

type gdtfRoot struct {
	XMLName     xml.Name        `xml:"GDTF"`
	DataVersion string          `xml:"DataVersion,attr"`
	FixtureType gdtfFixtureType `xml:"FixtureType"`
}

type gdtfFixtureType struct {
	Name         string     `xml:"Name,attr"`
	ShortName    string     `xml:"ShortName,attr"`
	LongName     string     `xml:"LongName,attr"`
	Manufacturer string     `xml:"Manufacturer,attr"`
	FixtureID    string     `xml:"FixtureTypeID,attr"`
	DMXModes     []gdtfMode `xml:"DMXModes>DMXMode"`
}

type gdtfMode struct {
	Name     string        `xml:"Name,attr"`
	Channels []gdtfChannel `xml:"DMXChannels>DMXChannel"`
}

type gdtfChannel struct {
	DMXBreak  string             `xml:"DMXBreak,attr"`
	Offset    string             `xml:"Offset,attr"`
	Default   string             `xml:"Default,attr"` // GDTF 1.0
	Highlight string             `xml:"Highlight,attr"`
	Geometry  string             `xml:"Geometry,attr"`
	Logical   []gdtfLogicalChann `xml:"LogicalChannel"`
}

type gdtfLogicalChann struct {
	Attribute string         `xml:"Attribute,attr"`
	Functions []gdtfFunction `xml:"ChannelFunction"`
}

type gdtfFunction struct {
	Name      string        `xml:"Name,attr"`
	Attribute string        `xml:"Attribute,attr"`
	DMXFrom   string        `xml:"DMXFrom,attr"`
	Default   string        `xml:"Default,attr"` // GDTF 1.1+
	Sets      []gdtfChanSet `xml:"ChannelSet"`
}

type gdtfChanSet struct {
	Name    string `xml:"Name,attr"`
	DMXFrom string `xml:"DMXFrom,attr"`
}

// ImportGDTFFile opens a .gdtf archive and converts it.
func ImportGDTFFile(path string) (*FixtureDefinition, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return ParseGDTF(f, st.Size())
}

// ParseGDTFBytes converts an in-memory .gdtf archive.
func ParseGDTFBytes(data []byte) (*FixtureDefinition, error) {
	return ParseGDTF(bytes.NewReader(data), int64(len(data)))
}

// ParseGDTF reads description.xml from a GDTF ZIP archive and converts it.
func ParseGDTF(r io.ReaderAt, size int64) (*FixtureDefinition, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("gdtf: not a ZIP archive: %w", err)
	}
	for _, zf := range zr.File {
		if !strings.EqualFold(zf.Name, gdtfDescriptionFile) {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, fmt.Errorf("gdtf: %w", err)
		}
		defer rc.Close()
		// description.xml files are small; cap the read to guard against zip bombs.
		data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
		if err != nil {
			return nil, fmt.Errorf("gdtf: %w", err)
		}
		return ParseGDTFDescription(data)
	}
	return nil, errors.New("gdtf: archive contains no description.xml")
}

// ParseGDTFDescription converts the contents of a GDTF description.xml.
func ParseGDTFDescription(data []byte) (*FixtureDefinition, error) {
	var root gdtfRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("gdtf: invalid description.xml: %w", err)
	}
	ft := root.FixtureType
	name := firstNonEmpty(ft.LongName, ft.Name, ft.ShortName)
	if name == "" {
		return nil, errors.New("gdtf: fixture type has no name")
	}
	def := &FixtureDefinition{
		Manufacturer: firstNonEmpty(ft.Manufacturer, "Unknown"),
		Name:         name,
		ShortName:    ft.ShortName,
		Source:       SourceGDTF,
	}
	for _, m := range ft.DMXModes {
		mode, err := convertGDTFMode(m)
		if err != nil {
			return nil, fmt.Errorf("gdtf: mode %q: %w", m.Name, err)
		}
		if mode.Footprint > 0 {
			def.Modes = append(def.Modes, mode)
		}
	}
	def.EnsureID()
	if err := def.Validate(); err != nil {
		return nil, fmt.Errorf("gdtf: %w", err)
	}
	return def, nil
}

func convertGDTFMode(m gdtfMode) (Mode, error) {
	mode := Mode{Name: m.Name}
	names := map[string]int{}

	for _, c := range m.Channels {
		if c.DMXBreak != "" && c.DMXBreak != "1" && c.DMXBreak != "Overwrite" {
			continue // additional DMX breaks are not supported yet
		}
		offsets, err := parseGDTFOffsets(c.Offset)
		if err != nil {
			return mode, err
		}
		if len(offsets) == 0 {
			continue // virtual channel without DMX footprint
		}
		attr := ""
		var fn *gdtfFunction
		if len(c.Logical) > 0 {
			attr = c.Logical[0].Attribute
			if len(c.Logical[0].Functions) > 0 {
				fn = &c.Logical[0].Functions[0]
				if attr == "" {
					attr = fn.Attribute
				}
			}
		}
		if attr == "" {
			attr = "Channel"
		}

		chName := attr
		names[attr]++
		if names[attr] > 1 {
			chName = fmt.Sprintf("%s (%s)", attr, firstNonEmpty(c.Geometry, strconv.Itoa(names[attr])))
		}

		ch := Channel{
			Name:       chName,
			Type:       gdtfChannelType(attr),
			Resolution: Bit8,
			Offset:     offsets[0] - 1,
		}
		if len(offsets) >= 2 {
			ch.Resolution = Bit16
			ch.FineOffset = offsets[1] - 1
		}
		def := c.Default
		if fn != nil && fn.Default != "" {
			def = fn.Default
		}
		ch.Default = parseGDTFValue(def, 0)
		ch.Highlight = parseGDTFValue(c.Highlight, defaultHighlight(ch.Type))
		if len(c.Logical) > 0 {
			for _, f := range c.Logical[0].Functions {
				from, _ := parseGDTFRaw(f.DMXFrom)
				ch.Capabilities = append(ch.Capabilities, Capability{From: from, Description: firstNonEmpty(f.Name, f.Attribute)})
			}
			fixCapabilityRanges(ch.Capabilities, ch.Resolution)
		}

		for _, o := range offsets {
			mode.Footprint = max(mode.Footprint, o)
		}
		mode.Channels = append(mode.Channels, ch)
	}
	if mode.Footprint == 0 {
		return mode, nil
	}
	return mode, mode.Validate()
}

// fixCapabilityRanges derives each capability's upper bound from the next one.
func fixCapabilityRanges(caps []Capability, res Resolution) {
	top := 255
	if res == Bit16 {
		top = 65535
	}
	for i := range caps {
		if i+1 < len(caps) && caps[i+1].From > caps[i].From {
			caps[i].To = caps[i+1].From - 1
		} else {
			caps[i].To = top
		}
	}
}

// parseGDTFOffsets parses "1,2" → [1 2]. "None" / "" mean no DMX footprint.
func parseGDTFOffsets(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "None") {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 || n > 512 {
			return nil, fmt.Errorf("invalid DMX offset %q", s)
		}
		out = append(out, n)
	}
	return out, nil
}

// parseGDTFRaw parses a DMXValue "value/bytes" into its raw integer and byte count.
func parseGDTFRaw(s string) (int, int) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "None") {
		return 0, 1
	}
	val, bytesStr, found := strings.Cut(s, "/")
	n, err := strconv.Atoi(val)
	if err != nil {
		return 0, 1
	}
	b := 1
	if found {
		if bb, err := strconv.Atoi(bytesStr); err == nil && bb >= 1 && bb <= 4 {
			b = bb
		}
	}
	return n, b
}

// parseGDTFValue converts a DMXValue to 0..1.
func parseGDTFValue(s string, fallback float64) float64 {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "None") {
		return fallback
	}
	n, b := parseGDTFRaw(s)
	return clamp01(float64(n) / (math.Pow(256, float64(b)) - 1))
}

var (
	reColorWheel = regexp.MustCompile(`^Color\d+(WheelIndex|WheelSpin|WheelAudio|Mode)?$`)
	reGobo       = regexp.MustCompile(`^Gobo\d+$`)
	reGoboRot    = regexp.MustCompile(`^Gobo\d+(Pos|PosRotate|PosShake|WheelSpin|WheelIndex)`)
	reShutter    = regexp.MustCompile(`^Shutter\d+$`)
)

// gdtfChannelType maps a GDTF attribute name to a canonical type.
func gdtfChannelType(attr string) ChannelType {
	switch attr {
	case "Dimmer":
		return TypeDimmer
	case "Pan", "PanRotate":
		return TypePan
	case "Tilt", "TiltRotate":
		return TypeTilt
	case "ColorAdd_R", "ColorRGB_Red":
		return TypeRed
	case "ColorAdd_G", "ColorRGB_Green":
		return TypeGreen
	case "ColorAdd_B", "ColorRGB_Blue":
		return TypeBlue
	case "ColorAdd_W", "ColorAdd_WW", "ColorAdd_CW":
		return TypeWhite
	case "ColorAdd_A", "ColorAdd_RY":
		return TypeAmber
	case "ColorAdd_UV":
		return TypeUV
	case "ColorSub_C", "ColorAdd_C", "ColorRGB_Cyan":
		return TypeCyan
	case "ColorSub_M", "ColorAdd_M", "ColorRGB_Magenta":
		return TypeMagenta
	case "ColorSub_Y", "ColorAdd_Y", "ColorRGB_Yellow":
		return TypeYellow
	case "CTO", "CTC", "CTB":
		return TypeCTO
	case "PanTiltSpeed", "PositionMSpeed", "MSpeed", "PositionEffectRate":
		return TypeSpeed
	}
	switch {
	case reColorWheel.MatchString(attr):
		return TypeColorWheel
	case reGobo.MatchString(attr):
		return TypeGobo
	case reGoboRot.MatchString(attr):
		return TypeGoboRotation
	case strings.HasPrefix(attr, "Shutter") && strings.Contains(attr, "Strobe"),
		reShutter.MatchString(attr):
		return TypeStrobe
	case strings.HasPrefix(attr, "Prism") && (strings.Contains(attr, "Pos") || strings.Contains(attr, "Rot")):
		return TypePrismRotation
	case strings.HasPrefix(attr, "Prism"):
		return TypePrism
	case strings.HasPrefix(attr, "Focus"):
		return TypeFocus
	case strings.HasPrefix(attr, "Zoom"):
		return TypeZoom
	case strings.HasPrefix(attr, "Iris"):
		return TypeIris
	case strings.HasPrefix(attr, "Frost"):
		return TypeFrost
	case strings.HasPrefix(attr, "Effects"), strings.HasPrefix(attr, "Animation"):
		return TypeEffect
	case strings.Contains(attr, "Control"), strings.Contains(attr, "Reset"), strings.HasPrefix(attr, "Lamp"):
		return TypeControl
	}
	return channelTypeFromName(attr)
}
