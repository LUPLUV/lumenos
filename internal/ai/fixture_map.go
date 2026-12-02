package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lumenos/internal/fixture"
)

// FixtureMapRequest holds the input for AI-assisted fixture refinement/mapping.
type FixtureMapRequest struct {
	Fixture fixture.FixtureDefinition
	RawOFL  string
	Notes   string
}

// FixtureMapSystemPrompt instructs the model on LumenOS's exact FixtureDefinition
// JSON format, channel types, and typed capability fields.
func FixtureMapSystemPrompt() string {
	types := make([]string, len(fixture.AllChannelTypes))
	for i, t := range fixture.AllChannelTypes {
		types[i] = string(t)
	}
	return fmt.Sprintf(`You are LumenOS Fixture Mapper, an expert DMX/OFL lighting fixture engineer.
Your job is to refine and accurately map a lighting fixture definition (optionally given its raw Open Fixture Library JSON and/or manual notes) into LumenOS's canonical FixtureDefinition JSON format.

Respond ONLY with a valid JSON object matching FixtureDefinition (no markdown fences, no commentary).

CANONICAL FORMAT:
{
  "id": "string",
  "manufacturer": "string",
  "name": "string",
  "shortName": "string (optional)",
  "category": "Moving Head | Wash | Par | Dimmer | Strobe | Beam | Other",
  "source": "ofl | gdtf | user",
  "panRange": 540,
  "tiltRange": 270,
  "modes": [
    {
      "name": "string",
      "shortName": "string (optional)",
      "footprint": 11,
      "channels": [
        {
          "name": "string",
          "type": "<one of allowed ChannelTypes>",
          "resolution": 1,
          "offset": 0,
          "fineOffset": 0,
          "default": 0,
          "highlight": 0,
          "capabilities": [
            {
              "from": 0,
              "to": 255,
              "description": "string",
              "wheelMode": "solid | split | scroll_cw | scroll_ccw (ColorWheel only)",
              "color": "#rrggbb (ColorWheel solid/split)",
              "color2": "#rrggbb (ColorWheel split second colour)",
              "shutterKind": "open | closed | strobe (Shutter/Strobe only)",
              "rotationMode": "stop | index | cw | ccw | shake (Gobo / GoboRotation / PrismRotation)",
              "prismKind": "none | circular | linear | random (Prism only)",
              "prismFacets": 3
            }
          ]
        }
      ]
    }
  ]
}

ALLOWED ChannelTypes:
%s

STRICT RULES:
1. Preserve DMX channel offsets, fineOffset, resolution (1 = 8-bit, 2 = 16-bit), and mode footprints from the input fixture unless the user notes explicitly ask to fix them. Never overlap offsets or exceed footprint.
2. "default" and "highlight" are normalised floats in [0, 1] (e.g. 0.5 for DMX 128, 1.0 for DMX 255).
3. Every capability MUST have 0 <= from <= to <= 255 (or 65535 for 16-bit channels).
4. ColorWheel capabilities:
   - Single colour / Open / White: wheelMode="solid", color="#rrggbb" (use "#ffffff" for Open/White).
   - Half-half / Split colour: wheelMode="split", color="#rrggbb", color2="#rrggbb".
   - Continuous rotation / Rainbow scroll: wheelMode="scroll_cw" or "scroll_ccw" (omit color/color2).
5. Shutter / Strobe capabilities: set shutterKind to "open", "closed", or "strobe".
6. Gobo capabilities: set rotationMode="shake" for gobo shake, "cw"/"ccw" for gobo wheel scroll, omit for static gobos.
7. GoboRotation and PrismRotation capabilities: set rotationMode to "stop", "index", "cw", or "ccw".
8. Prism capabilities: set prismKind to "none", "circular", "linear", or "random", and prismFacets (2..64) when prismKind != "none".
9. Do NOT include any "image" field (existing uploaded images are preserved automatically).`, strings.Join(types, ", "))
}

// BuildFixtureMapUserPrompt formats the current fixture, optional raw OFL JSON,
// and user notes for the LLM.
func BuildFixtureMapUserPrompt(promptFixture fixture.FixtureDefinition, rawOFL, notes string) string {
	curJSON, _ := json.Marshal(promptFixture)
	var b strings.Builder
	b.WriteString("CURRENT PARSED FIXTURE DEFINITION (JSON):\n")
	b.Write(curJSON)
	b.WriteString("\n\n")

	if strings.TrimSpace(rawOFL) != "" {
		trimmed := strings.TrimSpace(rawOFL)
		// Guard against massive pixel-matrix OFL files overflowing context.
		if len(trimmed) > 60000 {
			trimmed = trimmed[:60000] + "\n... (truncated)"
		}
		b.WriteString("RAW OFL SOURCE JSON:\n")
		b.WriteString(trimmed)
		b.WriteString("\n\n")
	}

	if strings.TrimSpace(notes) != "" {
		b.WriteString("USER NOTES / MANUAL EXCERPT:\n")
		b.WriteString(strings.TrimSpace(notes))
		b.WriteString("\n\n")
	}

	b.WriteString("Return the refined, complete FixtureDefinition JSON.")
	return b.String()
}

type capImageKey struct {
	mode   string
	offset int
	from   int
	to     int
}

// MapFixtureWithProvider sends a fixture (and optional raw OFL JSON / notes) to
// provider, validates the returned FixtureDefinition, and preserves ID, Source,
// and any existing uploaded capability images.
func MapFixtureWithProvider(ctx context.Context, provider AIProvider, req FixtureMapRequest) (*fixture.FixtureDefinition, error) {
	// Strip uploaded base64 images before sending to the LLM and save them to re-attach after.
	savedImages := map[capImageKey]string{}
	stripped := req.Fixture
	stripped.Modes = make([]fixture.Mode, len(req.Fixture.Modes))
	for mi, m := range req.Fixture.Modes {
		mc := m
		mc.Channels = make([]fixture.Channel, len(m.Channels))
		for ci, ch := range m.Channels {
			cc := ch
			if len(ch.Capabilities) > 0 {
				cc.Capabilities = make([]fixture.Capability, len(ch.Capabilities))
				for ki, cap := range ch.Capabilities {
					kc := cap
					if kc.Image != "" {
						savedImages[capImageKey{mode: m.Name, offset: ch.Offset, from: cap.From, to: cap.To}] = kc.Image
						kc.Image = ""
					}
					cc.Capabilities[ki] = kc
				}
			}
			mc.Channels[ci] = cc
		}
		stripped.Modes[mi] = mc
	}

	raw, err := provider.GenerateJSON(ctx, FixtureMapSystemPrompt(), BuildFixtureMapUserPrompt(stripped, req.RawOFL, req.Notes))
	if err != nil {
		return nil, err
	}

	var out fixture.FixtureDefinition
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("AI returned invalid fixture JSON: %w", err)
	}

	// Preserve identity & source.
	if req.Fixture.ID != "" {
		out.ID = req.Fixture.ID
	}
	if req.Fixture.Source != "" && req.Fixture.Source != fixture.SourceBuiltin {
		out.Source = req.Fixture.Source
	} else if out.Source == "" || out.Source == fixture.SourceBuiltin {
		out.Source = fixture.SourceUser
	}
	if strings.TrimSpace(out.Manufacturer) == "" {
		out.Manufacturer = req.Fixture.Manufacturer
	}
	if strings.TrimSpace(out.Name) == "" {
		out.Name = req.Fixture.Name
	}

	// Re-attach preserved capability images.
	if len(savedImages) > 0 {
		for mi := range out.Modes {
			m := &out.Modes[mi]
			for ci := range m.Channels {
				ch := &m.Channels[ci]
				for ki := range ch.Capabilities {
					cap := &ch.Capabilities[ki]
					if img, ok := savedImages[capImageKey{mode: m.Name, offset: ch.Offset, from: cap.From, to: cap.To}]; ok {
						cap.Image = img
					}
				}
			}
		}
	}

	if err := out.Validate(); err != nil {
		return nil, fmt.Errorf("AI fixture mapping failed validation: %w", err)
	}
	return &out, nil
}
