package showfile

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

// Look is a set of semantic fixture attributes, independent of any fixture's
// DMX layout. Every field is optional: nil means "not part of this look".
// Values are normalised 0..1 unless noted otherwise. The programmer, presets,
// timeline cues and AI action plans all speak this vocabulary; it is turned
// into DMX per fixture by the programmer package.
type Look struct {
	Dimmer *float64 `json:"dimmer,omitempty"`
	// Color is "#rrggbb". Fixtures mix it with whatever they have (RGB, RGBW,
	// CMY, colour wheel).
	Color *string `json:"color,omitempty"`
	// CCT is a white colour temperature in Kelvin (1000–20000), used when
	// Color is not set.
	CCT *float64 `json:"cct,omitempty"`
	// Pan and Tilt are raw normalised positions (0.5 = centre).
	Pan  *float64 `json:"pan,omitempty"`
	Tilt *float64 `json:"tilt,omitempty"`
	// Target aims moving heads at a point in 3D space; overrides Pan/Tilt.
	Target *Target  `json:"target,omitempty"`
	Zoom   *float64 `json:"zoom,omitempty"`
	Focus  *float64 `json:"focus,omitempty"`
	Iris   *float64 `json:"iris,omitempty"`
	Frost  *float64 `json:"frost,omitempty"`
	// Strobe: 0 = shutter open, >0 = strobe rate (slow → fast).
	Strobe *float64 `json:"strobe,omitempty"`
	// Gobo selects a gobo wheel position (raw normalised channel value).
	Gobo *float64 `json:"gobo,omitempty"`
}

// IsEmpty reports whether no attribute is set.
func (l *Look) IsEmpty() bool {
	return l == nil || (l.Dimmer == nil && l.Color == nil && l.CCT == nil && l.Pan == nil && l.Tilt == nil &&
		l.Target == nil && l.Zoom == nil && l.Focus == nil && l.Iris == nil && l.Frost == nil &&
		l.Strobe == nil && l.Gobo == nil)
}

// Merge overlays the attributes set in o onto l (o wins).
func (l Look) Merge(o Look) Look {
	pick := func(a, b *float64) *float64 {
		if b != nil {
			return b
		}
		return a
	}
	l.Dimmer = pick(l.Dimmer, o.Dimmer)
	if o.Color != nil {
		l.Color, l.CCT = o.Color, nil
	} else if o.CCT != nil {
		l.CCT, l.Color = o.CCT, nil
	}
	if o.Target != nil {
		l.Target, l.Pan, l.Tilt = o.Target, nil, nil
	} else if o.Pan != nil || o.Tilt != nil {
		l.Target = nil
		l.Pan, l.Tilt = pick(l.Pan, o.Pan), pick(l.Tilt, o.Tilt)
	}
	l.Zoom = pick(l.Zoom, o.Zoom)
	l.Focus = pick(l.Focus, o.Focus)
	l.Iris = pick(l.Iris, o.Iris)
	l.Frost = pick(l.Frost, o.Frost)
	l.Strobe = pick(l.Strobe, o.Strobe)
	l.Gobo = pick(l.Gobo, o.Gobo)
	return l
}

// Filter keeps only the attributes that belong to a preset type.
func (l Look) Filter(t PresetType) Look {
	switch t {
	case PresetIntensity:
		return Look{Dimmer: l.Dimmer}
	case PresetColor:
		return Look{Color: l.Color, CCT: l.CCT}
	case PresetPosition:
		return Look{Pan: l.Pan, Tilt: l.Tilt, Target: l.Target}
	case PresetBeam:
		return Look{Zoom: l.Zoom, Focus: l.Focus, Iris: l.Iris, Frost: l.Frost, Strobe: l.Strobe, Gobo: l.Gobo}
	}
	return l
}

// Validate checks ranges and formats.
func (l *Look) Validate() error {
	if l == nil {
		return nil
	}
	for name, v := range map[string]*float64{
		"dimmer": l.Dimmer, "pan": l.Pan, "tilt": l.Tilt, "zoom": l.Zoom, "focus": l.Focus,
		"iris": l.Iris, "frost": l.Frost, "strobe": l.Strobe, "gobo": l.Gobo,
	} {
		if v != nil && (math.IsNaN(*v) || *v < 0 || *v > 1) {
			return fmt.Errorf("%s must be 0–1", name)
		}
	}
	if l.Color != nil {
		if _, _, _, err := ParseHex(*l.Color); err != nil {
			return err
		}
	}
	if l.CCT != nil && (math.IsNaN(*l.CCT) || *l.CCT < 1000 || *l.CCT > 20000) {
		return errors.New("cct must be 1000–20000 K")
	}
	if l.Target != nil {
		if err := l.Target.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Target is a point in 3D space: a stage point of interest or coordinates
// (metres, see Vec3).
type Target struct {
	POI   int   `json:"poi,omitempty"`
	Point *Vec3 `json:"point,omitempty"`
}

// Validate checks that exactly one of POI and Point is set.
func (t *Target) Validate() error {
	switch {
	case t.POI != 0 && t.Point != nil:
		return errors.New("target: set either poi or point, not both")
	case t.POI < 0:
		return errors.New("target: invalid poi")
	case t.POI == 0 && t.Point == nil:
		return errors.New("target: poi or point required")
	case t.Point != nil && !t.Point.Finite():
		return errors.New("target: invalid point")
	}
	return nil
}

// FixtureSet addresses fixtures by group, tag or explicit IDs. Fields are
// combined (union); an empty set means "all patched fixtures".
type FixtureSet struct {
	GroupID    int    `json:"groupId,omitempty"`
	Tag        string `json:"tag,omitempty"`
	FixtureIDs []int  `json:"fixtureIds,omitempty"`
}

// IsAll reports whether the set addresses every fixture.
func (f FixtureSet) IsAll() bool { return f.GroupID == 0 && f.Tag == "" && len(f.FixtureIDs) == 0 }

var hexColor = regexp.MustCompile(`^#?([0-9a-fA-F]{6})$`)

// ParseHex parses "#rrggbb" into 0..1 components.
func ParseHex(s string) (r, g, b float64, err error) {
	m := hexColor.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, 0, fmt.Errorf("invalid colour %q (want #rrggbb)", s)
	}
	var v [3]int
	for i := range v {
		_, _ = fmt.Sscanf(m[1][i*2:i*2+2], "%02x", &v[i])
	}
	return float64(v[0]) / 255, float64(v[1]) / 255, float64(v[2]) / 255, nil
}

// Hex formats 0..1 components as "#rrggbb".
func Hex(r, g, b float64) string {
	c := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", c(r), c(g), c(b))
}

// F returns a pointer to v (for building looks in code).
func F(v float64) *float64 { return &v }

// S returns a pointer to v.
func S(v string) *string { return &v }

// normaliseTag lower-cases and trims a tag.
func normaliseTag(t string) string { return strings.ToLower(strings.TrimSpace(t)) }

// NormaliseTags is the exported form used by services.
func NormaliseTags(tags []string) []string { return normaliseTags(tags) }
