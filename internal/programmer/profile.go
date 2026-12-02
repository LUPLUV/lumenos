package programmer

import (
	"math"
	"regexp"
	"strings"

	"lumenos/internal/engine"
	"lumenos/internal/fixture"
	"lumenos/internal/kinematics"
	"lumenos/internal/showfile"
)

// Kind is the visual / functional class of a fixture.
type Kind string

const (
	KindMovingHead Kind = "moving-head"
	KindWash       Kind = "wash"
	KindPar        Kind = "par"
	KindDimmer     Kind = "dimmer"
	KindOther      Kind = "other"
)

type slot struct {
	ch   fixture.Channel
	addr engine.Address
}

type shutterAction struct {
	from, to int
	kind     string // open, closed, strobe
}

type wheelColor struct {
	r, g, b float64
	value   float64 // normalised channel value
}

type cellSlots struct {
	dimmer, red, green, blue, white, amber, uv *slot
	cyan, magenta, yellow                      *slot
}

func (c *cellSlots) hasRGB() bool { return c.red != nil || c.green != nil || c.blue != nil }
func (c *cellSlots) hasCMY() bool { return c.cyan != nil || c.magenta != nil || c.yellow != nil }
func (c *cellSlots) hasMix() bool { return c.hasRGB() || c.hasCMY() || c.white != nil || c.amber != nil }

// Profile knows how to express semantic attributes on one patched fixture.
type Profile struct {
	ID       int
	Name     string
	Kind     Kind
	Position [3]float64
	Mount    kinematics.Mount

	dimmer, red, green, blue, white, amber, uv *slot
	cyan, magenta, yellow                      *slot
	pan, tilt, zoom, focus, iris, frost, gobo  *slot
	wheel                                      *slot
	wheelColors                                []wheelColor
	shutters                                   []*slot
	shutterActs                                [][]shutterAction
	cells                                      []cellSlots
	matrix                                     fixture.MatrixLayout
	byName                                     map[string]*slot
	byAddr                                     map[engine.Address]string
	channels                                   []fixture.Channel
}

// NewProfile resolves the channels of a patched fixture.
func NewProfile(p showfile.PatchedFixture, def *fixture.FixtureDefinition, mode fixture.Mode) *Profile {
	panR, tiltR := def.PanTiltRange()
	cellCount := mode.CellCount()
	pr := &Profile{
		ID:       p.ID,
		Name:     p.Name,
		Position: [3]float64{p.Position.X, p.Position.Y, p.Position.Z},
		Mount:    kinematics.MountOf(p, panR, tiltR),
		cells:    make([]cellSlots, cellCount),
		byName:   map[string]*slot{},
		byAddr:   map[engine.Address]string{},
		channels: mode.Channels,
	}
	if mode.Matrix != nil && mode.Matrix.Cols > 0 && mode.Matrix.Rows > 0 {
		pr.matrix = *mode.Matrix
	} else if cellCount > 0 {
		pr.matrix = fixture.MatrixLayout{Cols: cellCount, Rows: 1}
	}
	first := map[fixture.ChannelType]*slot{}
	for _, ch := range mode.Channels {
		s := &slot{ch: ch, addr: engine.Address{Universe: p.Universe, Channel: p.Address + ch.Offset}}
		if s.addr.Channel > engine.ChannelsPerUniverse {
			continue
		}
		pr.byName[strings.ToLower(ch.Name)] = s
		pr.byAddr[s.addr] = ch.Name
		if ch.Cell >= 1 && ch.Cell <= cellCount {
			cs := &pr.cells[ch.Cell-1]
			switch ch.Type {
			case fixture.TypeDimmer:
				cs.dimmer = s
			case fixture.TypeRed:
				cs.red = s
			case fixture.TypeGreen:
				cs.green = s
			case fixture.TypeBlue:
				cs.blue = s
			case fixture.TypeWhite:
				cs.white = s
			case fixture.TypeAmber:
				cs.amber = s
			case fixture.TypeUV:
				cs.uv = s
			case fixture.TypeCyan:
				cs.cyan = s
			case fixture.TypeMagenta:
				cs.magenta = s
			case fixture.TypeYellow:
				cs.yellow = s
			}
			continue
		}
		if _, dup := first[ch.Type]; !dup {
			first[ch.Type] = s
		}
		if ch.Type == fixture.TypeStrobe || ch.Type == fixture.TypeShutter {
			pr.shutters = append(pr.shutters, s)
			pr.shutterActs = append(pr.shutterActs, shutterActions(ch))
		}
	}
	pr.dimmer = first[fixture.TypeDimmer]
	pr.red, pr.green, pr.blue = first[fixture.TypeRed], first[fixture.TypeGreen], first[fixture.TypeBlue]
	pr.white, pr.amber, pr.uv = first[fixture.TypeWhite], first[fixture.TypeAmber], first[fixture.TypeUV]
	pr.cyan, pr.magenta, pr.yellow = first[fixture.TypeCyan], first[fixture.TypeMagenta], first[fixture.TypeYellow]
	pr.pan, pr.tilt = first[fixture.TypePan], first[fixture.TypeTilt]
	pr.zoom, pr.focus, pr.iris, pr.frost = first[fixture.TypeZoom], first[fixture.TypeFocus], first[fixture.TypeIris], first[fixture.TypeFrost]
	pr.gobo = first[fixture.TypeGobo]
	if w := first[fixture.TypeColorWheel]; w != nil {
		pr.wheel = w
		pr.wheelColors = wheelColors(w.ch)
	}
	pr.Kind = classify(pr, def.Category)
	return pr
}

// CellCount returns the number of individual pixel cells on this fixture (0 if single-cell).
func (p *Profile) CellCount() int { return len(p.cells) }

// Matrix returns the 2D layout of pixel cells.
func (p *Profile) Matrix() fixture.MatrixLayout { return p.matrix }

// HasMasterDimmer reports whether the fixture has a master dimmer channel.
func (p *Profile) HasMasterDimmer() bool { return p.dimmer != nil }

// CellPosition returns the approximate 3D position of cellIdx (0-based) for
// spatial per-pixel effect phase calculations.
func (p *Profile) CellPosition(cellIdx int) [3]float64 {
	if len(p.cells) <= 1 || cellIdx < 0 || cellIdx >= len(p.cells) {
		return p.Position
	}
	cols := max(1, p.matrix.Cols)
	rows := max(1, p.matrix.Rows)
	col := cellIdx % cols
	row := cellIdx / cols
	dx := 0.0
	if cols > 1 {
		dx = (float64(col)/float64(cols-1) - 0.5) * 1.0
	}
	dy := 0.0
	if rows > 1 {
		dy = (0.5 - float64(row)/float64(rows-1)) * 1.0
	}
	return [3]float64{p.Position[0] + dx, p.Position[1] + dy, p.Position[2]}
}

// CellChannelNames returns the names of all channels belonging to pixel cells (Cell >= 1).
func (p *Profile) CellChannelNames() []string {
	var out []string
	for _, ch := range p.channels {
		if ch.Cell >= 1 {
			out = append(out, ch.Name)
		}
	}
	return out
}

// ChannelNameByAddr resolves a coarse DMX address back to its channel name.
func (p *Profile) ChannelNameByAddr(addr engine.Address) (string, bool) {
	n, ok := p.byAddr[addr]
	return n, ok
}

func classify(p *Profile, category string) Kind {
	cat := strings.ToLower(category)
	switch {
	case p.pan != nil || p.tilt != nil || strings.Contains(cat, "moving"):
		return KindMovingHead
	case strings.Contains(cat, "wash") || strings.Contains(cat, "matrix") || strings.Contains(cat, "pixel"):
		return KindWash
	case p.hasMix() || p.wheel != nil || strings.Contains(cat, "color") || strings.Contains(cat, "colour"):
		return KindPar
	case p.dimmer != nil:
		return KindDimmer
	}
	return KindOther
}

func (p *Profile) hasRGB() bool {
	if p.red != nil || p.green != nil || p.blue != nil {
		return true
	}
	for i := range p.cells {
		if p.cells[i].hasRGB() {
			return true
		}
	}
	return false
}

func (p *Profile) hasCMY() bool {
	if p.cyan != nil || p.magenta != nil || p.yellow != nil {
		return true
	}
	for i := range p.cells {
		if p.cells[i].hasCMY() {
			return true
		}
	}
	return false
}

func (p *Profile) hasMix() bool {
	if p.hasRGB() || p.hasCMY() || p.white != nil || p.amber != nil {
		return true
	}
	for i := range p.cells {
		if p.cells[i].hasMix() {
			return true
		}
	}
	return false
}

// VirtualDimmer reports whether intensity is carried by the colour channels.
func (p *Profile) VirtualDimmer() bool {
	if p.dimmer != nil {
		return false
	}
	for i := range p.cells {
		if p.cells[i].dimmer != nil {
			return false
		}
	}
	return p.hasRGB() || p.white != nil
}

// Supports reports whether the fixture can express attribute a.
func (p *Profile) Supports(a Attr) bool {
	switch a {
	case AttrDimmer:
		return p.dimmer != nil || p.VirtualDimmer()
	case AttrColor:
		return p.hasMix() || len(p.wheelColors) > 0
	case AttrPanTilt:
		return p.pan != nil || p.tilt != nil
	case AttrZoom:
		return p.zoom != nil
	case AttrFocus:
		return p.focus != nil
	case AttrIris:
		return p.iris != nil
	case AttrFrost:
		return p.frost != nil
	case AttrStrobe:
		return len(p.shutters) > 0
	case AttrGobo:
		return p.gobo != nil
	}
	return false
}

// Restrict drops the attributes of l the fixture can't express, so the
// programmer only holds meaningful values.
func (p *Profile) Restrict(l showfile.Look) showfile.Look {
	if !p.Supports(AttrDimmer) {
		l.Dimmer = nil
	}
	if !p.Supports(AttrColor) {
		l.Color, l.CCT = nil, nil
	}
	if !p.Supports(AttrPanTilt) {
		l.Pan, l.Tilt, l.Target = nil, nil, nil
	}
	if !p.Supports(AttrZoom) {
		l.Zoom = nil
	}
	if !p.Supports(AttrFocus) {
		l.Focus = nil
	}
	if !p.Supports(AttrIris) {
		l.Iris = nil
	}
	if !p.Supports(AttrFrost) {
		l.Frost = nil
	}
	if !p.Supports(AttrStrobe) {
		l.Strobe = nil
	}
	if !p.Supports(AttrGobo) {
		l.Gobo = nil
	}
	return l
}

// ColorSystem names how the fixture makes colour ("rgbw", "cmy", "wheel", …).
func (p *Profile) ColorSystem() string {
	switch {
	case p.hasRGB():
		s := "rgb"
		if p.white != nil {
			s += "w"
		}
		if p.amber != nil {
			s += "a"
		}
		if p.uv != nil {
			s += "+uv"
		}
		return s
	case p.hasCMY():
		return "cmy"
	case len(p.wheelColors) > 0:
		return "wheel"
	case p.white != nil:
		return "white"
	}
	return ""
}

// Caps lists the semantic capabilities, e.g. ["dimmer", "color:rgbw",
// "pantilt", "zoom", "strobe"]. Used by the UI and the AI context.
func (p *Profile) Caps() []string {
	caps := []string{}
	if p.Supports(AttrDimmer) {
		if p.dimmer != nil {
			caps = append(caps, "dimmer")
		} else {
			caps = append(caps, "dimmer:virtual")
		}
	}
	if cs := p.ColorSystem(); cs != "" && p.Supports(AttrColor) {
		caps = append(caps, "color:"+cs)
	}
	for _, c := range []struct {
		a    Attr
		name string
	}{{AttrPanTilt, "pantilt"}, {AttrZoom, "zoom"}, {AttrFocus, "focus"}, {AttrIris, "iris"}, {AttrFrost, "frost"}, {AttrStrobe, "strobe"}, {AttrGobo, "gobo"}} {
		if p.Supports(c.a) {
			caps = append(caps, c.name)
		}
	}
	return caps
}

// Channel returns the address of a channel by name (case-insensitive).
func (p *Profile) Channel(name string) (engine.Address, fixture.Channel, bool) {
	s, ok := p.byName[strings.ToLower(name)]
	if !ok {
		return engine.Address{}, fixture.Channel{}, false
	}
	return s.addr, s.ch, true
}

// Slots returns the addresses of all channels (coarse slots).
func (p *Profile) Slots() []engine.Address {
	out := make([]engine.Address, 0, len(p.byName))
	for _, s := range p.byName {
		out = append(out, s.addr)
	}
	return out
}

// Lift stores a raw channel value as a semantic attribute in l when the
// channel has a semantic meaning (dimmer, pan, tilt, zoom, …). Colour
// channels are not lifted: a single raw colour channel does not define a
// colour.
func (p *Profile) Lift(channel string, value float64, l *showfile.Look) bool {
	s, ok := p.byName[strings.ToLower(channel)]
	if !ok {
		return false
	}
	v := showfile.F(value)
	switch s {
	case p.dimmer:
		l.Dimmer = v
	case p.pan:
		l.Pan = v
	case p.tilt:
		l.Tilt = v
	case p.zoom:
		l.Zoom = v
	case p.focus:
		l.Focus = v
	case p.iris:
		l.Iris = v
	case p.frost:
		l.Frost = v
	case p.gobo:
		l.Gobo = v
	default:
		return false
	}
	return true
}

// Emit receives one channel value of an encoded fixture.
type Emit func(addr engine.Address, value float64)

func encodeColorSlots(cs *cellSlots, hasColor bool, r, g, b, level float64, set func(*slot, float64)) {
	if !hasColor {
		return
	}
	switch {
	case cs.hasRGB():
		w := 0.0
		if cs.white != nil {
			w = math.Min(r, math.Min(g, b))
			r, g, b = r-w, g-w, b-w
		}
		set(cs.red, r*level)
		set(cs.green, g*level)
		set(cs.blue, b*level)
		set(cs.white, w*level)
		set(cs.amber, 0)
		set(cs.uv, 0)
	case cs.hasCMY():
		set(cs.cyan, 1-r)
		set(cs.magenta, 1-g)
		set(cs.yellow, 1-b)
	case cs.white != nil:
		set(cs.white, level*math.Max(r, math.Max(g, b)))
	}
}

// EncodeCell writes the DMX values for one pixel cell (0-based) on a multi-cell fixture.
func (p *Profile) EncodeCell(cellIdx int, v *Values, emit Emit) {
	if cellIdx < 0 || cellIdx >= len(p.cells) {
		p.Encode(v, emit)
		return
	}
	set := func(s *slot, x float64) {
		if s != nil {
			emit(s.addr, math.Max(0, math.Min(1, x)))
		}
	}
	cs := &p.cells[cellIdx]
	hasColor, r, g, b := v.Is(AttrColor), v.R, v.G, v.B
	level := 1.0
	if v.Is(AttrDimmer) {
		if cs.dimmer != nil {
			set(cs.dimmer, v.Dimmer)
		} else {
			level = v.Dimmer
			if !hasColor {
				hasColor, r, g, b = true, 1, 1, 1
			}
		}
	}
	encodeColorSlots(cs, hasColor, r, g, b, level, set)
}

// EncodeMasterDimmer writes only the master dimmer channel (used by per-cell FX).
func (p *Profile) EncodeMasterDimmer(dimmer float64, emit Emit) {
	if p.dimmer != nil {
		emit(p.dimmer.addr, math.Max(0, math.Min(1, dimmer)))
	}
}

// Encode writes the DMX values that express v on this fixture. Attributes
// the fixture can't express are ignored; channels v doesn't touch are left
// alone (the engine then uses their defaults or other sources).
func (p *Profile) Encode(v *Values, emit Emit) {
	set := func(s *slot, x float64) {
		if s != nil {
			emit(s.addr, math.Max(0, math.Min(1, x)))
		}
	}
	if v.Is(AttrDimmer) && p.dimmer != nil {
		set(p.dimmer, v.Dimmer)
	}

	// Colour. Fixtures without a dimmer channel carry intensity in the
	// colour channels, so a dimmer-only look lights them white.
	hasColor, r, g, b := v.Is(AttrColor), v.R, v.G, v.B
	level := 1.0
	if p.VirtualDimmer() {
		if v.Is(AttrDimmer) {
			level = v.Dimmer
			if !hasColor {
				hasColor, r, g, b = true, 1, 1, 1
			}
		}
	}
	if len(p.cells) > 0 {
		for i := range p.cells {
			cs := &p.cells[i]
			if v.Is(AttrDimmer) && cs.dimmer != nil {
				set(cs.dimmer, v.Dimmer)
			}
			encodeColorSlots(cs, hasColor, r, g, b, level, set)
		}
	}
	if hasColor {
		master := cellSlots{
			red: p.red, green: p.green, blue: p.blue,
			white: p.white, amber: p.amber, uv: p.uv,
			cyan: p.cyan, magenta: p.magenta, yellow: p.yellow,
		}
		switch {
		case master.hasMix():
			encodeColorSlots(&master, true, r, g, b, level, set)
		case len(p.wheelColors) > 0 && v.Is(AttrColor):
			set(p.wheel, p.nearestWheel(r, g, b))
		}
	}

	if v.Is(AttrPanTilt) {
		set(p.pan, v.Pan)
		set(p.tilt, v.Tilt)
	}
	if v.Is(AttrZoom) {
		set(p.zoom, v.Zoom)
	}
	if v.Is(AttrFocus) {
		set(p.focus, v.Focus)
	}
	if v.Is(AttrIris) {
		set(p.iris, v.Iris)
	}
	if v.Is(AttrFrost) {
		set(p.frost, v.Frost)
	}
	if v.Is(AttrGobo) {
		set(p.gobo, v.Gobo)
	}
	if v.Is(AttrStrobe) {
		for i, s := range p.shutters {
			set(s, shutterValue(s.ch, p.shutterActs[i], v.Strobe))
		}
	}
}

// shutterValue maps strobe (0 = open, >0 = rate) to a shutter channel value.
func shutterValue(ch fixture.Channel, acts []shutterAction, strobe float64) float64 {
	want := "open"
	if strobe > 0 {
		want = "strobe"
	}
	for _, a := range acts {
		if a.kind != want {
			continue
		}
		if want == "open" {
			return float64(a.from+a.to) / 2 / 255
		}
		return (float64(a.from) + strobe*float64(a.to-a.from)) / 255
	}
	// No capability information.
	if ch.Type == fixture.TypeStrobe {
		if strobe <= 0 {
			return 0
		}
		return (10 + strobe*245) / 255
	}
	return 1 // a shutter without capabilities: open
}

func shutterActions(ch fixture.Channel) []shutterAction {
	var out []shutterAction
	for _, c := range ch.Capabilities {
		kind := c.ShutterKind
		if kind == "" {
			d := strings.ToLower(c.Description)
			kind = "open"
			switch {
			case strings.Contains(d, "strob") || strings.Contains(d, "puls") || strings.Contains(d, "flash") || strings.Contains(d, "random"):
				kind = "strobe"
			case strings.Contains(d, "clos") || strings.Contains(d, "blackout") || strings.Contains(d, "off"):
				kind = "closed"
			}
		}
		out = append(out, shutterAction{from: c.From, to: c.To, kind: kind})
	}
	return out
}

var namedColors = []struct {
	re      *regexp.Regexp
	r, g, b float64
}{
	{regexp.MustCompile(`\b(uv|ultra ?violet|black ?light)\b`), 0.45, 0.1, 1},
	{regexp.MustCompile(`\b(dark |deep |congo )blue\b`), 0.1, 0.2, 1},
	{regexp.MustCompile(`\b(light |pale )blue\b|\bcyan\b|\bturquoise\b`), 0.2, 0.85, 1},
	{regexp.MustCompile(`\bblue\b`), 0.1, 0.25, 1},
	{regexp.MustCompile(`\b(magenta|pink|rose)\b`), 1, 0.2, 0.75},
	{regexp.MustCompile(`\b(purple|violet|lavender)\b`), 0.6, 0.2, 1},
	{regexp.MustCompile(`\bred\b`), 1, 0.08, 0.05},
	{regexp.MustCompile(`\borange\b|\bamber\b`), 1, 0.5, 0.05},
	{regexp.MustCompile(`\byellow\b`), 1, 0.9, 0.1},
	{regexp.MustCompile(`\b(lime|light green)\b`), 0.6, 1, 0.15},
	{regexp.MustCompile(`\bgreen\b`), 0.1, 1, 0.2},
	{regexp.MustCompile(`\b(cto|warm|3200|2700)\b`), 1, 0.75, 0.45},
	{regexp.MustCompile(`\b(ctb|cool|5600|6500)\b`), 0.8, 0.9, 1},
	{regexp.MustCompile(`\b(white|open|no colou?r)\b`), 1, 1, 1},
}

func wheelColors(ch fixture.Channel) []wheelColor {
	var out []wheelColor
	for _, c := range ch.Capabilities {
		// Never pick spinning/rainbow scroll slots for static RGB colour matching.
		if c.WheelMode == "scroll_cw" || c.WheelMode == "scroll_ccw" {
			continue
		}
		val := float64(c.From+c.To) / 2 / 255
		if c.Color != "" {
			if r, g, b, err := showfile.ParseHex(c.Color); err == nil {
				if c.WheelMode == "split" && c.Color2 != "" {
					if r2, g2, b2, err2 := showfile.ParseHex(c.Color2); err2 == nil {
						r, g, b = (r+r2)/2, (g+g2)/2, (b+b2)/2
					}
				}
				out = append(out, wheelColor{r: r, g: g, b: b, value: val})
				continue
			}
		}
		d := strings.ToLower(c.Description)
		for _, n := range namedColors {
			if n.re.MatchString(d) {
				out = append(out, wheelColor{r: n.r, g: n.g, b: n.b, value: val})
				break
			}
		}
	}
	return out
}

// nearestWheel picks the wheel slot closest in hue/brightness to r, g, b.
func (p *Profile) nearestWheel(r, g, b float64) float64 {
	best, bestD := 0.0, math.Inf(1)
	for _, w := range p.wheelColors {
		d := (w.r-r)*(w.r-r) + (w.g-g)*(w.g-g) + (w.b-b)*(w.b-b)
		if d < bestD {
			best, bestD = w.value, d
		}
	}
	return best
}
