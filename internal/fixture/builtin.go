package fixture

// Builtin returns the fixture definitions that ship with LumenOS.
func Builtin() []FixtureDefinition {
	return []FixtureDefinition{
		{
			ID:           "generic/dimmer",
			Manufacturer: "Generic",
			Name:         "Dimmer",
			Category:     "Dimmer",
			Source:       SourceBuiltin,
			Modes: []Mode{{
				Name:      "1ch",
				Footprint: 1,
				Channels: []Channel{
					{Name: "Dimmer", Type: TypeDimmer, Resolution: Bit8, Offset: 0, Highlight: 1},
				},
			}},
		},
		{
			ID:           "generic/rgbw",
			Manufacturer: "Generic",
			Name:         "RGBW",
			Category:     "Color Changer",
			Source:       SourceBuiltin,
			Modes: []Mode{{
				Name:      "4ch",
				Footprint: 4,
				Channels: []Channel{
					{Name: "Red", Type: TypeRed, Resolution: Bit8, Offset: 0, Highlight: 1},
					{Name: "Green", Type: TypeGreen, Resolution: Bit8, Offset: 1, Highlight: 1},
					{Name: "Blue", Type: TypeBlue, Resolution: Bit8, Offset: 2, Highlight: 1},
					{Name: "White", Type: TypeWhite, Resolution: Bit8, Offset: 3, Highlight: 1},
				},
			}},
		},
		{
			ID:           "generic/moving-head",
			Manufacturer: "Generic",
			Name:         "Moving Head",
			Category:     "Moving Head",
			Source:       SourceBuiltin,
			PanRange:     540,
			TiltRange:    270,
			Modes: []Mode{{
				Name:      "11ch",
				Footprint: 11,
				Channels: []Channel{
					{Name: "Pan", Type: TypePan, Resolution: Bit16, Offset: 0, FineOffset: 1, Default: 0.5, Highlight: 0.5},
					{Name: "Tilt", Type: TypeTilt, Resolution: Bit16, Offset: 2, FineOffset: 3, Default: 0.5, Highlight: 0.5},
					{Name: "Pan/Tilt Speed", Type: TypeSpeed, Resolution: Bit8, Offset: 4},
					{Name: "Dimmer", Type: TypeDimmer, Resolution: Bit8, Offset: 5, Highlight: 1},
					{Name: "Shutter / Strobe", Type: TypeStrobe, Resolution: Bit8, Offset: 6, Default: 1, Highlight: 1,
						Capabilities: []Capability{
							{From: 0, To: 7, Description: "Closed"},
							{From: 8, To: 247, Description: "Strobe slow → fast"},
							{From: 248, To: 255, Description: "Open"},
						}},
					{Name: "Color Wheel", Type: TypeColorWheel, Resolution: Bit8, Offset: 7,
						Capabilities: []Capability{
							{From: 0, To: 15, Description: "Open / White"},
							{From: 16, To: 31, Description: "Red"},
							{From: 32, To: 47, Description: "Orange"},
							{From: 48, To: 63, Description: "Yellow"},
							{From: 64, To: 79, Description: "Green"},
							{From: 80, To: 95, Description: "Blue"},
							{From: 96, To: 111, Description: "Magenta"},
							{From: 112, To: 255, Description: "Rainbow"},
						}},
					{Name: "Gobo", Type: TypeGobo, Resolution: Bit8, Offset: 8,
						Capabilities: []Capability{
							{From: 0, To: 15, Description: "Open"},
							{From: 16, To: 127, Description: "Gobo 1–7"},
							{From: 128, To: 255, Description: "Gobo shake"},
						}},
					{Name: "Gobo Rotation", Type: TypeGoboRotation, Resolution: Bit8, Offset: 9},
					{Name: "Focus", Type: TypeFocus, Resolution: Bit8, Offset: 10, Default: 0.5},
				},
			}},
		},
	}
}
