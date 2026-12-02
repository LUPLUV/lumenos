package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Open Fixture Library (https://open-fixture-library.org) JSON importer.
//
// Supported: availableChannels with fine channel aliases (16-bit; 24-bit fine^2
// bytes are left unassigned), capability/capabilities, wheels, null slots,
// templateChannels and matrixChannels inserts with explicit repeatFor lists or
// eachPixelABC / eachPixelXYZ when matrix.pixelKeys is given.

type oflFixture struct {
	Name              string                `json:"name"`
	ShortName         string                `json:"shortName"`
	Categories        []string              `json:"categories"`
	Manufacturer      string                `json:"manufacturer"`    // not part of the OFL schema, but some exports add it
	ManufacturerKey   string                `json:"manufacturerKey"` // ditto
	AvailableChannels map[string]oflChannel `json:"availableChannels"`
	TemplateChannels  map[string]oflChannel `json:"templateChannels"`
	Wheels            map[string]oflWheel   `json:"wheels"`
	Matrix            *oflMatrix            `json:"matrix"`
	Modes             []oflMode             `json:"modes"`
	Physical          *oflPhysical          `json:"physical"`
}

type oflPhysical struct {
	Focus *struct {
		// Degrees, or the string "infinite" for continuous rotation.
		PanMax  json.RawMessage `json:"panMax"`
		TiltMax json.RawMessage `json:"tiltMax"`
	} `json:"focus"`
}

// oflDegrees reads an OFL angle that may be a number or "infinite".
func oflDegrees(raw json.RawMessage) float64 {
	var v float64
	if json.Unmarshal(raw, &v) == nil && v > 0 {
		return v
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && strings.EqualFold(s, "infinite") {
		return 360 // continuous: one turn over the DMX range is the best guess
	}
	return 0
}

type oflChannel struct {
	FineChannelAliases []string          `json:"fineChannelAliases"`
	DmxValueResolution string            `json:"dmxValueResolution"`
	DefaultValue       json.RawMessage   `json:"defaultValue"`
	HighlightValue     json.RawMessage   `json:"highlightValue"`
	Capability         *oflCapability    `json:"capability"`
	Capabilities       []oflCapability   `json:"capabilities"`
	SwitchChannels     map[string]string `json:"switchChannels"`
}

type oflCapability struct {
	DmxRange       []int              `json:"dmxRange"`
	Type           string             `json:"type"`
	Color          string             `json:"color"`
	Colors         []string           `json:"colors"`
	ColorsStart    []string           `json:"colorsStart"`
	ColorsEnd      []string           `json:"colorsEnd"`
	ShutterEffect  string             `json:"shutterEffect"`
	Wheel          string             `json:"wheel"`
	SlotNumber     json.RawMessage    `json:"slotNumber"`
	Speed          json.RawMessage    `json:"speed"`
	SpeedStart     json.RawMessage    `json:"speedStart"`
	SpeedEnd       json.RawMessage    `json:"speedEnd"`
	Angle          json.RawMessage    `json:"angle"`
	AngleStart     json.RawMessage    `json:"angleStart"`
	AngleEnd       json.RawMessage    `json:"angleEnd"`
	Facets         json.RawMessage    `json:"facets"`
	SwitchChannels map[string]*string `json:"switchChannels"`
	Comment        string             `json:"comment"`
}

type oflWheelSlot struct {
	Type   string   `json:"type"`
	Name   string   `json:"name"`
	Colors []string `json:"colors"`
	Facets int      `json:"facets"`
}

type oflWheel struct {
	Slots []oflWheelSlot `json:"slots"`
}

type oflMatrix struct {
	PixelKeys   [][][]*string              `json:"pixelKeys"`
	PixelGroups map[string]json.RawMessage `json:"pixelGroups"`
}

type oflMode struct {
	Name      string            `json:"name"`
	ShortName string            `json:"shortName"`
	Channels  []json.RawMessage `json:"channels"`
}

type oflMatrixInsert struct {
	Insert           string          `json:"insert"`
	RepeatFor        json.RawMessage `json:"repeatFor"`
	ChannelOrder     string          `json:"channelOrder"`
	TemplateChannels []*string       `json:"templateChannels"`
}

// channelRef resolves a mode channel name to its definition.
type channelRef struct {
	def    oflChannel
	coarse string // name of the coarse channel
	level  int    // 0 = coarse, 1 = fine, 2 = fine^2, ...
}

// ParseOFL converts an OFL fixture JSON document into the canonical model.
// manufacturerHint is used when the document does not name its manufacturer
// (standard OFL fixture files don't; the manufacturer is their directory).
func ParseOFL(data []byte, manufacturerHint string) (*FixtureDefinition, error) {
	var f oflFixture
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("ofl: invalid JSON: %w", err)
	}
	if f.Name == "" {
		return nil, errors.New("ofl: fixture has no name")
	}
	if len(f.Modes) == 0 {
		return nil, errors.New("ofl: fixture has no modes")
	}

	manufacturer := firstNonEmpty(f.Manufacturer, prettifyKey(f.ManufacturerKey), manufacturerHint, "Unknown")
	def := &FixtureDefinition{
		Manufacturer: manufacturer,
		Name:         f.Name,
		ShortName:    f.ShortName,
		Source:       SourceOFL,
	}
	if len(f.Categories) > 0 {
		def.Category = f.Categories[0]
	}
	if f.Physical != nil && f.Physical.Focus != nil {
		def.PanRange = oflDegrees(f.Physical.Focus.PanMax)
		def.TiltRange = oflDegrees(f.Physical.Focus.TiltMax)
	}

	pixelKeys := f.Matrix.orderedKeys()
	allTemplateKeys := append([]string(nil), pixelKeys...)
	if f.Matrix != nil {
		for gk := range f.Matrix.PixelGroups {
			allTemplateKeys = append(allTemplateKeys, gk)
		}
	}
	refs := map[string]channelRef{}
	addRefs := func(name string, ch oflChannel) {
		refs[name] = channelRef{def: ch, coarse: name}
		for i, alias := range ch.FineChannelAliases {
			refs[alias] = channelRef{def: ch, coarse: name, level: i + 1}
		}
	}
	for name, ch := range f.AvailableChannels {
		addRefs(name, ch)
	}
	// Resolve default switchChannel aliases (e.g. xBrick 8ch mode, Robe Viva CMY)
	// so their primary channel types and fine-channel links are mapped instead of
	// falling back to Generic.
	for _, ch := range f.AvailableChannels {
		for _, cap := range ch.Capabilities {
			if len(cap.SwitchChannels) == 0 {
				continue
			}
			// First map coarse aliases, remembering target coarse -> alias coarse.
			targetToAlias := map[string]string{}
			for alias, target := range cap.SwitchChannels {
				if target == nil || *target == "" {
					continue
				}
				tRef, ok := refs[*target]
				if !ok || tRef.level != 0 {
					continue
				}
				targetToAlias[*target] = alias
				if _, exists := refs[alias]; !exists {
					refs[alias] = channelRef{def: tRef.def, coarse: alias}
				}
			}
			// Then map fine aliases so they link to their coarse alias.
			for alias, target := range cap.SwitchChannels {
				if _, exists := refs[alias]; exists {
					continue
				}
				if target == nil || *target == "" {
					continue
				}
				tRef, ok := refs[*target]
				if !ok || tRef.level == 0 {
					continue
				}
				coarseAlias := targetToAlias[tRef.coarse]
				if coarseAlias == "" {
					coarseAlias = alias
				}
				refs[alias] = channelRef{def: tRef.def, coarse: coarseAlias, level: tRef.level}
			}
		}
	}
	for name, ch := range f.TemplateChannels {
		for _, key := range allTemplateKeys {
			expanded := ch
			expanded.FineChannelAliases = make([]string, len(ch.FineChannelAliases))
			for i, a := range ch.FineChannelAliases {
				expanded.FineChannelAliases[i] = strings.ReplaceAll(a, "$pixelKey", key)
			}
			addRefs(strings.ReplaceAll(name, "$pixelKey", key), expanded)
		}
	}

	for _, m := range f.Modes {
		slots, mat, err := f.expandModeChannels(m)
		if err != nil {
			return nil, fmt.Errorf("ofl: mode %q: %w", m.Name, err)
		}
		mode, err := buildOFLMode(m, slots, mat, refs, f.Wheels)
		if err != nil {
			return nil, fmt.Errorf("ofl: mode %q: %w", m.Name, err)
		}
		def.Modes = append(def.Modes, mode)
	}
	def.EnsureID()
	if err := def.Validate(); err != nil {
		return nil, fmt.Errorf("ofl: %w", err)
	}
	return def, nil
}

// ImportOFLFile reads an OFL fixture file. If the file lives in a directory
// named after its manufacturer (as in the OFL repository), that name is used.
func ImportOFLFile(path string) (*FixtureDefinition, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	hint := ""
	if dir := filepath.Base(filepath.Dir(path)); dir != "." && dir != string(filepath.Separator) {
		hint = prettifyKey(dir)
	}
	return ParseOFL(data, hint)
}

// orderedKeys returns the matrix pixel keys in XYZ order (x fastest).
func (m *oflMatrix) orderedKeys() []string {
	if m == nil {
		return nil
	}
	var keys []string
	seen := map[string]bool{}
	for _, plane := range m.PixelKeys {
		for _, row := range plane {
			for _, k := range row {
				if k != nil && !seen[*k] {
					seen[*k] = true
					keys = append(keys, *k)
				}
			}
		}
	}
	return keys
}

type expandedSlot struct {
	name string
	cell int // 0 = master, 1..N = pixel cell
}

func (m *oflMatrix) dims() (cols, rows int) {
	if m == nil || len(m.PixelKeys) == 0 {
		return 0, 0
	}
	for _, plane := range m.PixelKeys {
		if len(plane) > rows {
			rows = len(plane)
		}
		for _, row := range plane {
			c := 0
			for _, k := range row {
				if k != nil {
					c++
				}
			}
			if c > cols {
				cols = c
			}
		}
	}
	return cols, rows
}

func inferMatrixLayout(n int) *MatrixLayout {
	if n <= 1 {
		return nil
	}
	sq := int(math.Round(math.Sqrt(float64(n))))
	if sq >= 3 && sq*sq == n {
		return &MatrixLayout{Cols: sq, Rows: sq}
	}
	return &MatrixLayout{Cols: n, Rows: 1}
}

// expandModeChannels flattens a mode's channel list into one entry per DMX
// slot. Empty strings denote unused (null) slots.
func (f *oflFixture) expandModeChannels(m oflMode) ([]expandedSlot, *MatrixLayout, error) {
	var out []expandedSlot
	var mat *MatrixLayout
	for _, raw := range m.Channels {
		trimmed := strings.TrimSpace(string(raw))
		switch {
		case trimmed == "null":
			out = append(out, expandedSlot{})
		case strings.HasPrefix(trimmed, `"`):
			var name string
			if err := json.Unmarshal(raw, &name); err != nil {
				return nil, nil, err
			}
			out = append(out, expandedSlot{name: name})
		case strings.HasPrefix(trimmed, "{"):
			var ins oflMatrixInsert
			if err := json.Unmarshal(raw, &ins); err != nil {
				return nil, nil, err
			}
			expanded, insMat, err := f.expandMatrixInsert(ins)
			if err != nil {
				return nil, nil, err
			}
			if insMat != nil && mat == nil {
				mat = insMat
			}
			out = append(out, expanded...)
		default:
			return nil, nil, fmt.Errorf("unsupported channel entry %s", trimmed)
		}
	}
	return out, mat, nil
}

func (f *oflFixture) expandMatrixInsert(ins oflMatrixInsert) ([]expandedSlot, *MatrixLayout, error) {
	if ins.Insert != "matrixChannels" {
		return nil, nil, fmt.Errorf("unsupported insert %q", ins.Insert)
	}
	var pixels []string
	var keyword string
	fromEachPixel := false
	if err := json.Unmarshal(ins.RepeatFor, &pixels); err != nil {
		if err := json.Unmarshal(ins.RepeatFor, &keyword); err != nil {
			return nil, nil, fmt.Errorf("invalid repeatFor: %w", err)
		}
		keys := f.Matrix.orderedKeys()
		if len(keys) == 0 {
			return nil, nil, fmt.Errorf("repeatFor %q requires matrix.pixelKeys", keyword)
		}
		fromEachPixel = true
		switch keyword {
		case "eachPixelXYZ":
			pixels = keys
		case "eachPixelABC":
			pixels = append([]string(nil), keys...)
			sort.Strings(pixels)
		default:
			return nil, nil, fmt.Errorf("unsupported repeatFor %q", keyword)
		}
	}
	tmpl := func(t *string, pixel string) string {
		if t == nil {
			return ""
		}
		return strings.ReplaceAll(*t, "$pixelKey", pixel)
	}
	multiCell := len(pixels) > 1
	var out []expandedSlot
	if ins.ChannelOrder == "perChannel" {
		for _, t := range ins.TemplateChannels {
			for pi, p := range pixels {
				cell := 0
				if multiCell {
					cell = pi + 1
				}
				out = append(out, expandedSlot{name: tmpl(t, p), cell: cell})
			}
		}
	} else {
		for pi, p := range pixels {
			cell := 0
			if multiCell {
				cell = pi + 1
			}
			for _, t := range ins.TemplateChannels {
				out = append(out, expandedSlot{name: tmpl(t, p), cell: cell})
			}
		}
	}
	var mat *MatrixLayout
	if multiCell {
		if fromEachPixel {
			cols, rows := f.Matrix.dims()
			if cols > 0 && rows > 0 && cols*rows >= len(pixels) {
				mat = &MatrixLayout{Cols: cols, Rows: rows}
			}
		}
		if mat == nil {
			mat = inferMatrixLayout(len(pixels))
		}
	}
	return out, mat, nil
}

func buildOFLMode(m oflMode, slots []expandedSlot, mat *MatrixLayout, refs map[string]channelRef, wheels map[string]oflWheel) (Mode, error) {
	mode := Mode{Name: m.Name, ShortName: m.ShortName, Footprint: len(slots), Matrix: mat}
	if mode.Name == "" {
		mode.Name = fmt.Sprintf("%dch", len(slots))
	}
	byCoarse := map[string]int{}

	// Pass 1: coarse channels (and unknown names as generic channels).
	for off, sl := range slots {
		name := sl.name
		if name == "" {
			continue
		}
		ref, ok := refs[name]
		if !ok {
			// e.g. switching channel aliases: keep the slot addressable.
			mode.Channels = append(mode.Channels, Channel{Name: name, Type: TypeGeneric, Resolution: Bit8, Offset: off, Cell: sl.cell})
			continue
		}
		if ref.level != 0 {
			continue
		}
		chType := oflChannelType(name, ref.def, wheels)
		ch := Channel{
			Name:         name,
			Type:         chType,
			Resolution:   Bit8,
			Offset:       off,
			Cell:         sl.cell,
			Capabilities: oflCapabilities(name, chType, ref.def, wheels),
		}
		byCoarse[name] = len(mode.Channels)
		mode.Channels = append(mode.Channels, ch)
	}

	// Pass 2: fine bytes.
	for off, sl := range slots {
		name := sl.name
		ref, ok := refs[name]
		if name == "" || !ok || ref.level == 0 {
			continue
		}
		idx, hasCoarse := byCoarse[ref.coarse]
		if ref.level == 1 && hasCoarse {
			mode.Channels[idx].Resolution = Bit16
			mode.Channels[idx].FineOffset = off
			continue
		}
		if !hasCoarse {
			mode.Channels = append(mode.Channels, Channel{Name: name, Type: TypeGeneric, Resolution: Bit8, Offset: off, Cell: sl.cell})
		}
		// fine^2 (24-bit) bytes stay unassigned: they output their default (0).
	}

	// Defaults and capability ranges depend on the final resolution in this mode.
	for i := range mode.Channels {
		ch := &mode.Channels[i]
		ref, ok := refs[ch.Name]
		if !ok {
			continue
		}
		ch.Default = oflValue(ref.def.DefaultValue, ref.def, 0)
		ch.Highlight = oflValue(ref.def.HighlightValue, ref.def, defaultHighlight(ch.Type))

		// Normalise capability DMX ranges when the OFL channel's authored
		// dmxValueResolution is higher than the channel's resolution in this mode
		// (e.g. a 16-bit channel used in an 8-bit mode, or 24-bit in 16-bit).
		srcBytes := oflDMXBytes(ref.def)
		dstBytes := 1
		maxDMX := 255
		if ch.Is16Bit() {
			dstBytes = 2
			maxDMX = 65535
		}
		if srcBytes > dstBytes && len(ch.Capabilities) > 0 {
			shift := uint((srcBytes - dstBytes) * 8)
			for ci := range ch.Capabilities {
				ch.Capabilities[ci].From >>= shift
				ch.Capabilities[ci].To >>= shift
			}
		}
		for ci := range ch.Capabilities {
			if ch.Capabilities[ci].From < 0 {
				ch.Capabilities[ci].From = 0
			}
			if ch.Capabilities[ci].To > maxDMX {
				ch.Capabilities[ci].To = maxDMX
			}
			if ch.Capabilities[ci].From > ch.Capabilities[ci].To {
				ch.Capabilities[ci].From = ch.Capabilities[ci].To
			}
		}
	}
	sort.SliceStable(mode.Channels, func(a, b int) bool { return mode.Channels[a].Offset < mode.Channels[b].Offset })
	return mode, mode.Validate()
}

func oflDMXBytes(ch oflChannel) int {
	bytes := 1 + len(ch.FineChannelAliases)
	switch ch.DmxValueResolution {
	case "8bit":
		return 1
	case "16bit":
		return 2
	case "24bit":
		return 3
	}
	return bytes
}

func defaultHighlight(t ChannelType) float64 {
	switch t {
	case TypeDimmer, TypeRed, TypeGreen, TypeBlue, TypeWhite, TypeAmber, TypeUV:
		return 1
	case TypePan, TypeTilt:
		return 0.5
	}
	return 0
}

// oflValue normalises an OFL default/highlight value (number in the channel's
// dmxValueResolution, or a percentage string) to 0..1.
func oflValue(raw json.RawMessage, ch oflChannel, fallback float64) float64 {
	if len(raw) == 0 || string(raw) == "null" {
		return fallback
	}
	var num float64
	if err := json.Unmarshal(raw, &num); err == nil {
		bytes := 1 + len(ch.FineChannelAliases)
		switch ch.DmxValueResolution {
		case "8bit":
			bytes = 1
		case "16bit":
			bytes = 2
		case "24bit":
			bytes = 3
		}
		maxVal := math.Pow(256, float64(bytes)) - 1
		return clamp01(num / maxVal)
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil && strings.HasSuffix(str, "%") {
		if p, err := strconv.ParseFloat(strings.TrimSuffix(str, "%"), 64); err == nil {
			return clamp01(p / 100)
		}
	}
	return fallback
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

func (ch oflChannel) allCapabilities() []oflCapability {
	if ch.Capability != nil {
		return []oflCapability{*ch.Capability}
	}
	return ch.Capabilities
}

var rePrismFacets = regexp.MustCompile(`(?i)\b(\d+)\s*[- ]?(facet|fach|spot|beam|side)`)

func normaliseOFLHex(s string) string {
	s = strings.TrimSpace(s)
	if hexColorRe.MatchString(s) {
		return strings.ToLower(s)
	}
	return ""
}

func oflSlotFloat(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err == nil && v >= 1 {
		return v, true
	}
	return 0, false
}

func oflWheelSlotColor(s oflWheelSlot) (c1, c2 string) {
	if len(s.Colors) >= 2 {
		return normaliseOFLHex(s.Colors[0]), normaliseOFLHex(s.Colors[1])
	}
	if len(s.Colors) == 1 {
		return normaliseOFLHex(s.Colors[0]), ""
	}
	if strings.EqualFold(s.Type, "Open") {
		return "#ffffff", ""
	}
	return "", ""
}

func oflRotationDir(c oflCapability) string {
	// If angle/angleStart/angleEnd are set without speed, it's an index range.
	hasAngle := len(c.Angle) > 0 || len(c.AngleStart) > 0 || len(c.AngleEnd) > 0
	hasSpeed := len(c.Speed) > 0 || len(c.SpeedStart) > 0 || len(c.SpeedEnd) > 0
	if hasAngle && !hasSpeed {
		return "index"
	}
	combined := strings.ToLower(strings.Join([]string{
		string(c.Speed), string(c.SpeedStart), string(c.SpeedEnd), c.Comment,
	}, " "))
	switch {
	case strings.Contains(combined, "stop") || (string(c.Speed) == `"0%"` || string(c.Speed) == `"0rpm"`):
		return "stop"
	case strings.Contains(combined, "ccw") || strings.Contains(combined, "counter"):
		return "ccw"
	case strings.Contains(combined, "cw") || strings.Contains(combined, "clockwise"):
		return "cw"
	case strings.Contains(combined, "-"):
		return "ccw"
	case hasSpeed:
		return "cw"
	}
	return ""
}

func oflPrismFacets(c oflCapability) int {
	if len(c.Facets) > 0 {
		var n int
		if err := json.Unmarshal(c.Facets, &n); err == nil && n > 0 && n <= 64 {
			return n
		}
		var s string
		if err := json.Unmarshal(c.Facets, &s); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 && n <= 64 {
				return n
			}
		}
	}
	if m := rePrismFacets.FindStringSubmatch(c.Comment); len(m) >= 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 64 {
			return n
		}
	}
	return 0
}

func oflCapabilities(chName string, chType ChannelType, ch oflChannel, wheels map[string]oflWheel) []Capability {
	var out []Capability
	for _, c := range ch.Capabilities {
		if len(c.DmxRange) != 2 {
			continue
		}
		capOut := Capability{From: c.DmxRange[0], To: c.DmxRange[1], Description: strings.TrimSpace(c.Comment)}

		wheelName := c.Wheel
		if wheelName == "" {
			wheelName = chName
		}
		wheel, hasWheel := wheels[wheelName]

		switch c.Type {
		case "ShutterStrobe":
			switch strings.ToLower(c.ShutterEffect) {
			case "open":
				capOut.ShutterKind = "open"
			case "closed":
				capOut.ShutterKind = "closed"
			case "strobe", "pulse", "rampup", "rampdown", "rampupdown", "lightning", "spikes":
				capOut.ShutterKind = "strobe"
			}
			if capOut.Description == "" && c.ShutterEffect != "" {
				capOut.Description = c.ShutterEffect
			}
		case "StrobeSpeed", "StrobeDuration":
			capOut.ShutterKind = "strobe"

		case "ColorPreset":
			cols := c.Colors
			if len(cols) == 0 {
				cols = c.ColorsEnd
			}
			if len(cols) == 0 {
				cols = c.ColorsStart
			}
			if len(cols) >= 2 {
				capOut.WheelMode = "split"
				capOut.Color = normaliseOFLHex(cols[0])
				capOut.Color2 = normaliseOFLHex(cols[1])
			} else if len(cols) == 1 {
				capOut.WheelMode = "solid"
				capOut.Color = normaliseOFLHex(cols[0])
			}

		case "WheelSlot":
			if slotF, ok := oflSlotFloat(c.SlotNumber); ok && hasWheel && len(wheel.Slots) > 0 {
				floorIdx := int(math.Floor(slotF)) - 1
				ceilIdx := int(math.Ceil(slotF)) - 1
				isSplit := math.Abs(slotF-math.Round(slotF)) > 0.01
				if floorIdx >= 0 && floorIdx < len(wheel.Slots) {
					s1 := wheel.Slots[floorIdx]
					if isSplit {
						if ceilIdx >= len(wheel.Slots) {
							ceilIdx = 0
						}
						s2 := wheel.Slots[ceilIdx]
						if chType == TypeColorWheel {
							c1, _ := oflWheelSlotColor(s1)
							c2, _ := oflWheelSlotColor(s2)
							capOut.WheelMode = "split"
							capOut.Color, capOut.Color2 = c1, c2
						}
						if capOut.Description == "" {
							n1 := firstNonEmpty(s1.Name, s1.Type)
							n2 := firstNonEmpty(s2.Name, s2.Type)
							capOut.Description = n1 + " / " + n2
						}
					} else {
						if chType == TypeColorWheel {
							c1, c2 := oflWheelSlotColor(s1)
							if c2 != "" || strings.EqualFold(s1.Type, "Split") {
								capOut.WheelMode = "split"
								capOut.Color, capOut.Color2 = c1, c2
							} else if c1 != "" {
								capOut.WheelMode = "solid"
								capOut.Color = c1
							}
						}
						if capOut.Description == "" {
							capOut.Description = firstNonEmpty(s1.Name, s1.Type)
						}
					}
				}
			}

		case "WheelShake":
			capOut.RotationMode = "shake"
			if capOut.Description == "" {
				if slotF, ok := oflSlotFloat(c.SlotNumber); ok && hasWheel {
					idx := int(math.Floor(slotF)) - 1
					if idx >= 0 && idx < len(wheel.Slots) {
						capOut.Description = firstNonEmpty(wheel.Slots[idx].Name, wheel.Slots[idx].Type) + " Shake"
					}
				}
			}

		case "WheelRotation", "WheelSlotRotation", "PrismRotation":
			dir := oflRotationDir(c)
			if chType == TypeColorWheel {
				switch dir {
				case "ccw":
					capOut.WheelMode = "scroll_ccw"
				case "cw":
					capOut.WheelMode = "scroll_cw"
				}
			} else if dir != "" {
				capOut.RotationMode = dir
			}

		case "Prism":
			low := strings.ToLower(c.Comment)
			switch {
			case strings.Contains(low, "linear") || strings.Contains(low, "line"):
				capOut.PrismKind = "linear"
			case strings.Contains(low, "random") || strings.Contains(low, "scatter") || strings.Contains(low, "multi"):
				capOut.PrismKind = "random"
			default:
				capOut.PrismKind = "circular"
			}
			if n := oflPrismFacets(c); n > 0 {
				capOut.PrismFacets = n
			} else {
				capOut.PrismFacets = 3
			}
			if dir := oflRotationDir(c); dir == "cw" || dir == "ccw" || dir == "index" {
				capOut.RotationMode = dir
			}

		case "NoFunction":
			if chType == TypePrism {
				capOut.PrismKind = "none"
			}
			if chType == TypeGoboRotation || chType == TypePrismRotation {
				capOut.RotationMode = "stop"
			}
		}

		if capOut.Description == "" {
			desc := c.Type
			if c.Color != "" {
				desc += " " + c.Color
			}
			if len(c.SlotNumber) > 0 {
				desc += " " + string(c.SlotNumber)
			}
			capOut.Description = desc
		}
		out = append(out, capOut)
	}
	return out
}

var oflColorTypes = map[string]ChannelType{
	"Red": TypeRed, "Green": TypeGreen, "Blue": TypeBlue,
	"White": TypeWhite, "Warm White": TypeWhite, "Cold White": TypeWhite,
	"Amber": TypeAmber, "UV": TypeUV,
	"Cyan": TypeCyan, "Magenta": TypeMagenta, "Yellow": TypeYellow,
}

// oflChannelType maps an OFL channel to a canonical type using its
// capabilities first and its name as a fallback.
func oflChannelType(name string, ch oflChannel, wheels map[string]oflWheel) ChannelType {
	for _, c := range ch.allCapabilities() {
		switch c.Type {
		case "NoFunction", "":
			continue
		case "Intensity":
			return TypeDimmer
		case "ColorIntensity":
			if t, ok := oflColorTypes[c.Color]; ok {
				return t
			}
			return TypeGeneric
		case "ColorPreset":
			return TypeColorWheel
		case "ColorTemperature":
			return TypeCTO
		case "Pan", "PanContinuous":
			return TypePan
		case "Tilt", "TiltContinuous":
			return TypeTilt
		case "PanTiltSpeed", "Speed":
			return TypeSpeed
		case "ShutterStrobe", "StrobeSpeed", "StrobeDuration":
			return TypeStrobe
		case "WheelSlot", "WheelShake", "WheelSlotRotation", "WheelRotation":
			wheel := c.Wheel
			if wheel == "" {
				wheel = name
			}
			kind := wheelKind(wheel, wheels)
			rotation := c.Type == "WheelSlotRotation" || c.Type == "WheelRotation"
			switch {
			case kind == "gobo" && rotation:
				return TypeGoboRotation
			case kind == "gobo":
				return TypeGobo
			case kind == "color":
				return TypeColorWheel
			}
			return TypeEffect
		case "PrismRotation":
			return TypePrismRotation
		case "Prism":
			return TypePrism
		case "Focus":
			return TypeFocus
		case "Zoom", "BeamAngle":
			return TypeZoom
		case "Iris", "IrisEffect":
			return TypeIris
		case "Frost", "FrostEffect":
			return TypeFrost
		case "Effect", "EffectSpeed", "EffectDuration", "EffectParameter", "SoundSensitivity":
			return TypeEffect
		case "Maintenance":
			return TypeControl
		}
		break
	}
	return channelTypeFromName(name)
}

func wheelKind(wheel string, wheels map[string]oflWheel) string {
	if w, ok := wheels[wheel]; ok {
		for _, s := range w.Slots {
			switch s.Type {
			case "Gobo", "AnimationGoboStart":
				return "gobo"
			case "Color":
				return "color"
			}
		}
	}
	l := strings.ToLower(wheel)
	switch {
	case strings.Contains(l, "gobo"):
		return "gobo"
	case strings.Contains(l, "color"), strings.Contains(l, "colour"):
		return "color"
	}
	return ""
}

// channelTypeFromName guesses a type from a channel name.
func channelTypeFromName(name string) ChannelType {
	l := strings.ToLower(name)
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(l, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("dimmer", "intensity", "master"):
		return TypeDimmer
	case has("red"):
		return TypeRed
	case has("green"):
		return TypeGreen
	case has("blue"):
		return TypeBlue
	case has("white"):
		return TypeWhite
	case has("amber"):
		return TypeAmber
	case has("uv", "ultraviolet"):
		return TypeUV
	case has("cyan"):
		return TypeCyan
	case has("magenta"):
		return TypeMagenta
	case has("yellow"):
		return TypeYellow
	case has("cto", "color temp", "colour temp"):
		return TypeCTO
	case has("pan") && has("tilt"):
		return TypeSpeed
	case has("pan"):
		return TypePan
	case has("tilt"):
		return TypeTilt
	case has("strobe"):
		return TypeStrobe
	case has("shutter"):
		return TypeShutter
	case has("gobo") && has("rot"):
		return TypeGoboRotation
	case has("gobo"):
		return TypeGobo
	case has("color wheel", "colour wheel", "color"):
		return TypeColorWheel
	case has("prism") && has("rot"):
		return TypePrismRotation
	case has("prism"):
		return TypePrism
	case has("focus"):
		return TypeFocus
	case has("zoom"):
		return TypeZoom
	case has("iris"):
		return TypeIris
	case has("frost"):
		return TypeFrost
	case has("speed"):
		return TypeSpeed
	case has("effect", "macro", "program"):
		return TypeEffect
	case has("control", "reset", "function"):
		return TypeControl
	}
	return TypeGeneric
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// prettifyKey turns an OFL key like "chauvet-dj" into "Chauvet Dj".
func prettifyKey(key string) string {
	if key == "" {
		return ""
	}
	parts := strings.FieldsFunc(key, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
