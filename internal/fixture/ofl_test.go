package fixture

import (
	"os"
	"path/filepath"
	"testing"
)

const oflMovingHead = `{
  "$schema": "https://raw.githubusercontent.com/OpenLightingProject/open-fixture-library/master/schemas/fixture.json",
  "name": "Spot 300",
  "categories": ["Moving Head", "Color Changer"],
  "physical": {"focus": {"panMax": 630, "tiltMax": "infinite"}},
  "meta": {"authors": ["Test"], "createDate": "2024-01-01", "lastModifyDate": "2024-01-01"},
  "wheels": {
    "Gobo Wheel": {"slots": [{"type": "Open"}, {"type": "Gobo", "name": "Dots"}]},
    "Color Wheel": {"slots": [{"type": "Open"}, {"type": "Color", "name": "Red"}]}
  },
  "availableChannels": {
    "Pan": {
      "fineChannelAliases": ["Pan fine"],
      "defaultValue": "50%",
      "capability": {"type": "Pan", "angleStart": "0deg", "angleEnd": "540deg"}
    },
    "Tilt": {
      "fineChannelAliases": ["Tilt fine"],
      "defaultValue": 32768,
      "capability": {"type": "Tilt", "angleStart": "0deg", "angleEnd": "270deg"}
    },
    "Dimmer": {
      "highlightValue": 255,
      "capability": {"type": "Intensity"}
    },
    "Shutter": {
      "capabilities": [
        {"dmxRange": [0, 9], "type": "ShutterStrobe", "shutterEffect": "Closed"},
        {"dmxRange": [10, 255], "type": "ShutterStrobe", "shutterEffect": "Open", "comment": "Open"}
      ]
    },
    "Gobo Wheel": {
      "capabilities": [
        {"dmxRange": [0, 127], "type": "WheelSlot", "slotNumber": 1},
        {"dmxRange": [128, 255], "type": "WheelSlot", "slotNumber": 2}
      ]
    },
    "Color": {
      "capabilities": [
        {"dmxRange": [0, 127], "type": "WheelSlot", "wheel": "Color Wheel", "slotNumber": 1},
        {"dmxRange": [128, 255], "type": "WheelSlot", "wheel": "Color Wheel", "slotNumber": 2}
      ]
    },
    "Red": {"capability": {"type": "ColorIntensity", "color": "Red"}},
    "Mystery": {"capability": {"type": "NoFunction"}}
  },
  "modes": [
    {
      "name": "Standard",
      "shortName": "std",
      "channels": ["Pan", "Tilt", "Pan fine", "Tilt fine", "Dimmer", "Shutter", null, "Gobo Wheel", "Color", "Mystery"]
    },
    {
      "name": "Basic",
      "channels": ["Pan", "Tilt", "Dimmer"]
    }
  ]
}`

func TestParseOFL(t *testing.T) {
	def, err := ParseOFL([]byte(oflMovingHead), "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if def.Manufacturer != "Acme" || def.Name != "Spot 300" || def.Category != "Moving Head" || def.Source != SourceOFL {
		t.Errorf("identity = %+v", def)
	}
	if def.ID != "acme/spot-300" {
		t.Errorf("ID = %q", def.ID)
	}
	if len(def.Modes) != 2 {
		t.Fatalf("modes = %d", len(def.Modes))
	}

	std := def.Modes[0]
	if std.Footprint != 10 || std.ShortName != "std" {
		t.Errorf("standard footprint = %d", std.Footprint)
	}
	pan, ok := std.Channel("Pan")
	if !ok || pan.Type != TypePan || !pan.Is16Bit() || pan.Offset != 0 || pan.FineOffset != 2 {
		t.Errorf("Pan = %+v", pan)
	}
	if pan.Default != 0.5 {
		t.Errorf("Pan default = %v, want 0.5 (from \"50%%\")", pan.Default)
	}
	tilt, _ := std.Channel("Tilt")
	if !tilt.Is16Bit() || tilt.Offset != 1 || tilt.FineOffset != 3 {
		t.Errorf("Tilt = %+v", tilt)
	}
	if d := tilt.Default; d < 0.49999 || d > 0.50001 {
		t.Errorf("Tilt default = %v, want ≈0.5 (32768 of 16-bit)", d)
	}

	wantTypes := map[string]ChannelType{
		"Dimmer": TypeDimmer, "Shutter": TypeStrobe, "Gobo Wheel": TypeGobo,
		"Color": TypeColorWheel, "Mystery": TypeGeneric,
	}
	for name, want := range wantTypes {
		ch, ok := std.Channel(name)
		if !ok {
			t.Errorf("channel %q missing", name)
			continue
		}
		if ch.Type != want {
			t.Errorf("%s type = %s, want %s", name, ch.Type, want)
		}
	}
	dim, _ := std.Channel("Dimmer")
	if dim.Offset != 4 || dim.Highlight != 1 {
		t.Errorf("Dimmer = %+v", dim)
	}
	gobo, _ := std.Channel("Gobo Wheel")
	if gobo.Offset != 7 {
		t.Errorf("Gobo offset = %d, want 7 (null slot at 6)", gobo.Offset)
	}
	shutter, _ := std.Channel("Shutter")
	if len(shutter.Capabilities) != 2 || shutter.Capabilities[1].Description != "Open" || shutter.Capabilities[1].From != 10 {
		t.Errorf("Shutter capabilities = %+v", shutter.Capabilities)
	}

	basic := def.Modes[1]
	bp, _ := basic.Channel("Pan")
	if basic.Footprint != 3 || bp.Is16Bit() {
		t.Errorf("basic mode: footprint %d, pan 16bit=%v", basic.Footprint, bp.Is16Bit())
	}
	if !basic.IsIntensity(Channel{Type: TypeDimmer}) {
		t.Error("dimmer must be intensity")
	}
}

func TestParseOFLMatrix(t *testing.T) {
	doc := `{
	  "name": "Bar 3",
	  "categories": ["Pixel Bar"],
	  "matrix": {"pixelKeys": [[["A", "B", "C"]]]},
	  "availableChannels": {"Master": {"capability": {"type": "Intensity"}}},
	  "templateChannels": {
	    "Red $pixelKey": {"capability": {"type": "ColorIntensity", "color": "Red"}},
	    "Green $pixelKey": {"capability": {"type": "ColorIntensity", "color": "Green"}}
	  },
	  "modes": [{
	    "name": "7ch",
	    "channels": ["Master", {"insert": "matrixChannels", "repeatFor": "eachPixelABC", "channelOrder": "perPixel", "templateChannels": ["Red $pixelKey", "Green $pixelKey"]}]
	  }, {
	    "name": "perChannel",
	    "channels": [{"insert": "matrixChannels", "repeatFor": ["C", "A"], "channelOrder": "perChannel", "templateChannels": ["Red $pixelKey", "Green $pixelKey"]}]
	  }]
	}`
	def, err := ParseOFL([]byte(doc), "")
	if err != nil {
		t.Fatal(err)
	}
	if def.Manufacturer != "Unknown" {
		t.Errorf("manufacturer = %q", def.Manufacturer)
	}
	m := def.Modes[0]
	if m.Footprint != 7 {
		t.Fatalf("footprint = %d", m.Footprint)
	}
	want := []string{"Master", "Red A", "Green A", "Red B", "Green B", "Red C", "Green C"}
	for i, ch := range m.Channels {
		if ch.Name != want[i] || ch.Offset != i {
			t.Errorf("channel %d = %s@%d, want %s@%d", i, ch.Name, ch.Offset, want[i], i)
		}
	}
	if ch, _ := m.Channel("Green B"); ch.Type != TypeGreen {
		t.Errorf("Green B type = %s", ch.Type)
	}
	// Mode has a dimmer, so colours are not intensity.
	if m.IsIntensity(m.Channels[1]) {
		t.Error("colour channel treated as intensity although a dimmer exists")
	}
	pc := def.Modes[1]
	wantPC := []string{"Red C", "Red A", "Green C", "Green A"}
	for i, ch := range pc.Channels {
		if ch.Name != wantPC[i] {
			t.Errorf("perChannel %d = %s, want %s", i, ch.Name, wantPC[i])
		}
	}
	if !pc.IsIntensity(pc.Channels[0]) {
		t.Error("colour channel without dimmer must act as intensity")
	}
}

func TestParseOFLErrors(t *testing.T) {
	for name, doc := range map[string]string{
		"invalid json": `{`,
		"no name":      `{"modes":[{"name":"a","channels":["X"]}]}`,
		"no modes":     `{"name":"x","availableChannels":{}}`,
		"bad insert":   `{"name":"x","modes":[{"name":"a","channels":[{"insert":"other"}]}]}`,
	} {
		if _, err := ParseOFL([]byte(doc), ""); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestImportOFLFileUsesDirectoryAsManufacturer(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "chauvet-dj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "spot-300.json")
	if err := os.WriteFile(path, []byte(oflMovingHead), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := NewLibrary()
	def, err := lib.ImportFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if def.Manufacturer != "Chauvet Dj" {
		t.Errorf("manufacturer = %q", def.Manufacturer)
	}
	if _, ok := lib.Get(def.ID); !ok {
		t.Error("imported definition not in library")
	}
}

func TestBuiltinsAreValid(t *testing.T) {
	defs := Builtin()
	if len(defs) != 3 {
		t.Fatalf("builtins = %d, want 3", len(defs))
	}
	footprints := map[string]int{"generic/dimmer": 1, "generic/rgbw": 4, "generic/moving-head": 11}
	for _, d := range defs {
		if err := d.Validate(); err != nil {
			t.Errorf("%s: %v", d.ID, err)
		}
		if d.Modes[0].Footprint != footprints[d.ID] {
			t.Errorf("%s footprint = %d", d.ID, d.Modes[0].Footprint)
		}
	}
}

func TestModeValidateDetectsOverlap(t *testing.T) {
	m := Mode{Name: "bad", Footprint: 2, Channels: []Channel{
		{Name: "Pan", Resolution: Bit16, Offset: 0, FineOffset: 1},
		{Name: "Dimmer", Resolution: Bit8, Offset: 1},
	}}
	if err := m.Validate(); err == nil {
		t.Error("expected overlap error")
	}
}

func TestParseOFLPhysicalRanges(t *testing.T) {
	def, err := ParseOFL([]byte(oflMovingHead), "")
	if err != nil {
		t.Fatal(err)
	}
	if def.PanRange != 630 || def.TiltRange != 360 {
		t.Errorf("ranges = %g/%g, want 630/360", def.PanRange, def.TiltRange)
	}
	var none FixtureDefinition
	if p, tl := none.PanTiltRange(); p != DefaultPanRange || tl != DefaultTiltRange {
		t.Errorf("defaults = %g/%g", p, tl)
	}
}

func TestParseOFLRichCapabilitiesAndRawCache(t *testing.T) {
	richOFL := `{
	  "name": "Pro Spot 400",
	  "categories": ["Moving Head"],
	  "wheels": {
	    "Color Wheel": {
	      "slots": [
	        {"type": "Open"},
	        {"type": "Color", "name": "Red", "colors": ["#ff0000"]},
	        {"type": "Color", "name": "Blue", "colors": ["#0022ff"]}
	      ]
	    },
	    "Gobo Wheel": {
	      "slots": [
	        {"type": "Open"},
	        {"type": "Gobo", "name": "Star"}
	      ]
	    }
	  },
	  "availableChannels": {
	    "Color": {
	      "capabilities": [
	        {"dmxRange": [0, 31], "type": "WheelSlot", "wheel": "Color Wheel", "slotNumber": 1},
	        {"dmxRange": [32, 63], "type": "WheelSlot", "wheel": "Color Wheel", "slotNumber": 2},
	        {"dmxRange": [64, 95], "type": "WheelSlot", "wheel": "Color Wheel", "slotNumber": 2.5},
	        {"dmxRange": [96, 175], "type": "WheelRotation", "wheel": "Color Wheel", "speedStart": "slow CW", "speedEnd": "fast CW"},
	        {"dmxRange": [176, 255], "type": "WheelRotation", "wheel": "Color Wheel", "speedStart": "slow CCW", "speedEnd": "fast CCW"}
	      ]
	    },
	    "Shutter": {
	      "capabilities": [
	        {"dmxRange": [0, 9], "type": "ShutterStrobe", "shutterEffect": "Closed"},
	        {"dmxRange": [10, 19], "type": "ShutterStrobe", "shutterEffect": "Open"},
	        {"dmxRange": [20, 255], "type": "ShutterStrobe", "shutterEffect": "Strobe"}
	      ]
	    },
	    "Gobo": {
	      "capabilities": [
	        {"dmxRange": [0, 63], "type": "WheelSlot", "wheel": "Gobo Wheel", "slotNumber": 1},
	        {"dmxRange": [64, 127], "type": "WheelSlot", "wheel": "Gobo Wheel", "slotNumber": 2},
	        {"dmxRange": [128, 255], "type": "WheelShake", "wheel": "Gobo Wheel", "slotNumber": 2}
	      ]
	    },
	    "Gobo Rotation": {
	      "capabilities": [
	        {"dmxRange": [0, 127], "type": "WheelSlotRotation", "wheel": "Gobo Wheel", "angleStart": "0deg", "angleEnd": "360deg"},
	        {"dmxRange": [128, 190], "type": "WheelSlotRotation", "wheel": "Gobo Wheel", "speedStart": "slow CW", "speedEnd": "fast CW"},
	        {"dmxRange": [191, 192], "type": "WheelSlotRotation", "wheel": "Gobo Wheel", "speed": "stop"},
	        {"dmxRange": [193, 255], "type": "WheelSlotRotation", "wheel": "Gobo Wheel", "speedStart": "slow CCW", "speedEnd": "fast CCW"}
	      ]
	    },
	    "Prism": {
	      "capabilities": [
	        {"dmxRange": [0, 15], "type": "NoFunction", "comment": "Open"},
	        {"dmxRange": [16, 127], "type": "Prism", "comment": "3-facet circular prism"},
	        {"dmxRange": [128, 255], "type": "Prism", "comment": "5-facet linear prism"}
	      ]
	    },
	    "Prism Rotation": {
	      "capabilities": [
	        {"dmxRange": [0, 127], "type": "PrismRotation", "angleStart": "0deg", "angleEnd": "360deg"},
	        {"dmxRange": [128, 255], "type": "PrismRotation", "speedStart": "slow CCW", "speedEnd": "fast CCW"}
	      ]
	    }
	  },
	  "modes": [{
	    "name": "6ch",
	    "channels": ["Color", "Shutter", "Gobo", "Gobo Rotation", "Prism", "Prism Rotation"]
	  }]
	}`

	dir := filepath.Join(t.TempDir(), "acme")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	oflPath := filepath.Join(dir, "pro-spot-400.json")
	if err := os.WriteFile(oflPath, []byte(richOFL), 0o644); err != nil {
		t.Fatal(err)
	}

	store := t.TempDir()
	lib := NewLibrary()
	if err := lib.UseStore(store); err != nil {
		t.Fatal(err)
	}
	def, err := lib.ImportFile(oflPath)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}

	m := def.Modes[0]
	cw, _ := m.Channel("Color")
	if cw.Capabilities[0].WheelMode != "solid" || cw.Capabilities[0].Color != "#ffffff" {
		t.Errorf("open color = %+v", cw.Capabilities[0])
	}
	if cw.Capabilities[1].WheelMode != "solid" || cw.Capabilities[1].Color != "#ff0000" {
		t.Errorf("red color = %+v", cw.Capabilities[1])
	}
	if cw.Capabilities[2].WheelMode != "split" || cw.Capabilities[2].Color != "#ff0000" || cw.Capabilities[2].Color2 != "#0022ff" {
		t.Errorf("split color = %+v", cw.Capabilities[2])
	}
	if cw.Capabilities[3].WheelMode != "scroll_cw" || cw.Capabilities[4].WheelMode != "scroll_ccw" {
		t.Errorf("scroll modes = %+v / %+v", cw.Capabilities[3], cw.Capabilities[4])
	}

	sh, _ := m.Channel("Shutter")
	if sh.Capabilities[0].ShutterKind != "closed" || sh.Capabilities[1].ShutterKind != "open" || sh.Capabilities[2].ShutterKind != "strobe" {
		t.Errorf("shutter kinds = %+v", sh.Capabilities)
	}

	gb, _ := m.Channel("Gobo")
	if gb.Capabilities[1].Description != "Star" || gb.Capabilities[2].RotationMode != "shake" {
		t.Errorf("gobo caps = %+v", gb.Capabilities)
	}

	gr, _ := m.Channel("Gobo Rotation")
	if gr.Capabilities[0].RotationMode != "index" || gr.Capabilities[1].RotationMode != "cw" || gr.Capabilities[2].RotationMode != "stop" || gr.Capabilities[3].RotationMode != "ccw" {
		t.Errorf("gobo rot caps = %+v", gr.Capabilities)
	}

	pr, _ := m.Channel("Prism")
	if pr.Capabilities[0].PrismKind != "none" ||
		pr.Capabilities[1].PrismKind != "circular" || pr.Capabilities[1].PrismFacets != 3 ||
		pr.Capabilities[2].PrismKind != "linear" || pr.Capabilities[2].PrismFacets != 5 {
		t.Errorf("prism caps = %+v", pr.Capabilities)
	}

	prot, _ := m.Channel("Prism Rotation")
	if prot.Type != TypePrismRotation || prot.Capabilities[0].RotationMode != "index" || prot.Capabilities[1].RotationMode != "ccw" {
		t.Errorf("prism rot = %+v", prot)
	}

	// Raw OFL JSON is cached and survives reloading into a fresh Library.
	lib2 := NewLibrary()
	if err := lib2.UseStore(store); err != nil {
		t.Fatal(err)
	}
	if !lib2.HasRawOFL(def.ID) {
		t.Fatal("expected raw OFL to be cached on disk")
	}
}

func TestParseOFLPixelGroupsMultiCell(t *testing.T) {
	xbrick := `{
	  "name": "xBrick Quad 16x8W RGBW",
	  "categories": ["Color Changer", "Strobe"],
	  "matrix": {
	    "pixelKeys": [[["1A","1B",null,"2A","2B"],["1C","1D",null,"2C","2D"]]],
	    "pixelGroups": {
	      "1": {"name": ["^1[A-D]$"]},
	      "2": {"name": ["^2[A-D]$"]},
	      "3": {"name": ["^3[A-D]$"]},
	      "4": {"name": ["^4[A-D]$"]},
	      "All": "all"
	    }
	  },
	  "templateChannels": {
	    "Red $pixelKey": {"capability": {"type": "ColorIntensity", "color": "Red"}},
	    "Green $pixelKey": {"capability": {"type": "ColorIntensity", "color": "Green"}},
	    "Blue $pixelKey": {"capability": {"type": "ColorIntensity", "color": "Blue"}},
	    "White $pixelKey": {"capability": {"type": "ColorIntensity", "color": "White"}}
	  },
	  "availableChannels": {
	    "Dimmer": {"capability": {"type": "Intensity"}},
	    "Strobe": {"capability": {"type": "ShutterStrobe", "shutterEffect": "Strobe"}}
	  },
	  "modes": [
	    {
	      "name": "4-channel",
	      "channels": [{"insert": "matrixChannels", "repeatFor": ["All"], "channelOrder": "perPixel", "templateChannels": ["Red $pixelKey","Green $pixelKey","Blue $pixelKey","White $pixelKey"]}]
	    },
	    {
	      "name": "18-channel",
	      "channels": [
	        {"insert": "matrixChannels", "repeatFor": ["1","2","3","4"], "channelOrder": "perPixel", "templateChannels": ["Red $pixelKey","Green $pixelKey","Blue $pixelKey","White $pixelKey"]},
	        "Dimmer",
	        "Strobe"
	      ]
	    }
	  ]
	}`

	def, err := ParseOFL([]byte(xbrick), "Stairville")
	if err != nil {
		t.Fatalf("ParseOFL xBrick: %v", err)
	}
	m4 := def.Modes[0]
	if m4.Footprint != 4 || m4.CellCount() != 0 {
		t.Fatalf("4ch mode: footprint=%d cells=%d", m4.Footprint, m4.CellCount())
	}
	if ch, ok := m4.Channel("Red All"); !ok || ch.Type != TypeRed {
		t.Errorf("Red All = %+v", ch)
	}

	m18 := def.Modes[1]
	if m18.Footprint != 18 || m18.CellCount() != 4 || m18.Matrix == nil || m18.Matrix.Cols != 4 || m18.Matrix.Rows != 1 {
		t.Fatalf("18ch mode: footprint=%d cells=%d matrix=%+v", m18.Footprint, m18.CellCount(), m18.Matrix)
	}
	if r3, ok := m18.Channel("Red 3"); !ok || r3.Type != TypeRed || r3.Cell != 3 || r3.Offset != 8 {
		t.Errorf("Red 3 = %+v", r3)
	}
	if dim, ok := m18.Channel("Dimmer"); !ok || dim.Type != TypeDimmer || dim.Cell != 0 || dim.Offset != 16 {
		t.Errorf("Dimmer = %+v", dim)
	}
}

func TestParseOFLSwitchedFineChannelsAnd8BitScaling(t *testing.T) {
	// Mirrors Robe ROBIN Viva CMY: a switching channel with a 16-bit target
	// ("Gobo Stencil Rotation Speed" + fine) used in both 16-bit and 8-bit modes.
	viva := `{
	  "name": "ROBIN Viva CMY",
	  "manufacturerKey": "robe",
	  "categories": ["Moving Head"],
	  "wheels": {
	    "Rotating Gobo Wheel": {
	      "slots": [{"type": "Open"}, {"type": "Gobo", "name": "Ornament"}]
	    }
	  },
	  "availableChannels": {
	    "Rotating Gobo Wheel": {
	      "defaultValue": 0,
	      "capabilities": [
	        {
	          "dmxRange": [0, 3],
	          "type": "WheelSlot",
	          "slotNumber": 1,
	          "switchChannels": {
	            "Gobo Stencil Rotation": "Gobo Stencil Rotation Speed",
	            "Gobo Stencil Rotation fine": "Gobo Stencil Rotation Speed fine"
	          }
	        }
	      ]
	    },
	    "Gobo Stencil Rotation Speed": {
	      "fineChannelAliases": ["Gobo Stencil Rotation Speed fine"],
	      "defaultValue": 32896,
	      "capabilities": [
	        {"dmxRange": [0, 32767], "type": "WheelSlotRotation", "wheel": "Rotating Gobo Wheel", "speedStart": "fast CW", "speedEnd": "slow CW"},
	        {"dmxRange": [32768, 32768], "type": "WheelSlotRotation", "wheel": "Rotating Gobo Wheel", "speed": "stop"},
	        {"dmxRange": [32769, 65535], "type": "WheelSlotRotation", "wheel": "Rotating Gobo Wheel", "speedStart": "slow CCW", "speedEnd": "fast CCW"}
	      ]
	    }
	  },
	  "modes": [
	    {"name": "Standard 16 bit", "channels": ["Rotating Gobo Wheel", "Gobo Stencil Rotation", "Gobo Stencil Rotation fine"]},
	    {"name": "Reduced 8 bit", "channels": ["Rotating Gobo Wheel", "Gobo Stencil Rotation"]}
	  ]
	}`

	def, err := ParseOFL([]byte(viva), "")
	if err != nil {
		t.Fatalf("ParseOFL Viva CMY: %v", err)
	}

	// 16-bit mode: coarse + fine linked, 16-bit capability ranges preserved.
	m16 := def.Modes[0]
	if m16.Footprint != 3 {
		t.Fatalf("16-bit footprint = %d, want 3", m16.Footprint)
	}
	rot16, ok := m16.Channel("Gobo Stencil Rotation")
	if !ok || !rot16.Is16Bit() || rot16.Offset != 1 || rot16.FineOffset != 2 {
		t.Fatalf("16-bit Gobo Stencil Rotation = %+v", rot16)
	}
	if len(rot16.Capabilities) != 3 || rot16.Capabilities[0].To != 32767 || rot16.Capabilities[2].To != 65535 {
		t.Fatalf("16-bit capabilities = %+v", rot16.Capabilities)
	}

	// 8-bit mode: coarse only, 16-bit capabilities scaled down to 0..255.
	m8 := def.Modes[1]
	if m8.Footprint != 2 {
		t.Fatalf("8-bit footprint = %d, want 2", m8.Footprint)
	}
	rot8, ok := m8.Channel("Gobo Stencil Rotation")
	if !ok || rot8.Is16Bit() {
		t.Fatalf("8-bit Gobo Stencil Rotation = %+v", rot8)
	}
	if len(rot8.Capabilities) != 3 || rot8.Capabilities[0].To != 127 || rot8.Capabilities[2].To != 255 {
		t.Fatalf("8-bit capabilities = %+v", rot8.Capabilities)
	}
}
