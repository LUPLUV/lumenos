// Package programmer is the semantic attribute layer: it turns looks
// (dimmer, colour, position, beam) into DMX for each fixture, and holds the
// live programmer state (values the operator is editing, live effects,
// selection) separately from timeline playback.
package programmer

import "math"

// Attr is a bit set of semantic attributes.
type Attr uint16

const (
	AttrDimmer Attr = 1 << iota
	AttrColor
	AttrPanTilt
	AttrZoom
	AttrFocus
	AttrIris
	AttrFrost
	AttrStrobe
	AttrGobo
)

// Values is the resolved, numeric form of a look for one fixture, used on
// the real-time path (no strings, no pointers). Colour is RGB 0..1, pan/tilt
// are normalised DMX positions (targets already aimed).
type Values struct {
	Has                      Attr
	Dimmer                   float64
	R, G, B                  float64
	Pan, Tilt                float64
	Zoom, Focus, Iris, Frost float64
	Strobe, Gobo             float64
}

// Set marks attributes as present.
func (v *Values) Set(a Attr) { v.Has |= a }

// Is reports whether all attributes in a are present.
func (v *Values) Is(a Attr) bool { return v.Has&a == a }

// Mix blends o into v with weight w (0..1), as a later cue fading over an
// earlier one. Intensity fades from black when v has none; other attributes
// snap to o when v has no value of their own (nothing to fade from).
func (v *Values) Mix(o *Values, w float64) {
	if w <= 0 {
		return
	}
	lerp := func(a, b float64) float64 { return a + (b-a)*w }
	if o.Is(AttrDimmer) {
		if v.Is(AttrDimmer) {
			v.Dimmer = lerp(v.Dimmer, o.Dimmer)
		} else {
			v.Dimmer = o.Dimmer * w
		}
	}
	mixAttr := func(a Attr, dst *float64, src float64) {
		if !o.Is(a) {
			return
		}
		if v.Is(a) {
			*dst = lerp(*dst, src)
		} else {
			*dst = src
		}
	}
	if o.Is(AttrColor) {
		if v.Is(AttrColor) {
			v.R, v.G, v.B = lerp(v.R, o.R), lerp(v.G, o.G), lerp(v.B, o.B)
		} else {
			v.R, v.G, v.B = o.R, o.G, o.B
		}
	}
	if o.Is(AttrPanTilt) {
		if v.Is(AttrPanTilt) {
			v.Pan, v.Tilt = lerp(v.Pan, o.Pan), lerp(v.Tilt, o.Tilt)
		} else {
			v.Pan, v.Tilt = o.Pan, o.Tilt
		}
	}
	mixAttr(AttrZoom, &v.Zoom, o.Zoom)
	mixAttr(AttrFocus, &v.Focus, o.Focus)
	mixAttr(AttrIris, &v.Iris, o.Iris)
	mixAttr(AttrFrost, &v.Frost, o.Frost)
	// Strobe and gobo are stepped: switch at the midpoint of a fade.
	if o.Is(AttrStrobe) && (w >= 0.5 || !v.Is(AttrStrobe)) {
		v.Strobe = o.Strobe
	}
	if o.Is(AttrGobo) && (w >= 0.5 || !v.Is(AttrGobo)) {
		v.Gobo = o.Gobo
	}
	v.Has |= o.Has
}

/* ---------------------------------------------------------------- colour */

// CCTToRGB approximates the colour of a black body at kelvin, normalised so
// the brightest component is 1 (Tanner Helland's fit).
func CCTToRGB(kelvin float64) (r, g, b float64) {
	t := math.Max(1000, math.Min(40000, kelvin)) / 100
	if t <= 66 {
		r = 255
		g = 99.4708025861*math.Log(t) - 161.1195681661
	} else {
		r = 329.698727446 * math.Pow(t-60, -0.1332047592)
		g = 288.1221695283 * math.Pow(t-60, -0.0755148492)
	}
	switch {
	case t >= 66:
		b = 255
	case t <= 19:
		b = 0
	default:
		b = 138.5177312231*math.Log(t-10) - 305.0447927307
	}
	c := func(v float64) float64 { return math.Max(0, math.Min(255, v)) / 255 }
	r, g, b = c(r), c(g), c(b)
	if m := math.Max(r, math.Max(g, b)); m > 0 {
		r, g, b = r/m, g/m, b/m
	}
	return r, g, b
}
