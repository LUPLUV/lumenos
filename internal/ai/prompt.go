package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"lumenos/internal/audio"
)

// SystemPrompt returns instructions tailored to live programmer control or
// song-to-timeline choreography.
func SystemPrompt(mode string) string {
	base := `You are LumenOS Co-Pilot, an expert lighting designer controlling a stage lighting console.
Respond ONLY with a valid JSON object matching the AIActionPlan schema (no markdown fences, no extra keys).

RULES & CONSTRAINTS:
1. Only reference fixture IDs, group names/IDs, tags, and Point of Interest (POI) IDs that exist in the provided Stage Context (or groups/presets you create earlier in the same plan).
2. Normalised look parameters (dimmer, pan, tilt, zoom, focus, iris, frost, strobe, gobo) must be in [0, 1].
3. Colors must be 6-digit hex strings "#rrggbb" (e.g. "#ff2200"). CCT must be 1000..20000 Kelvin.
4. Target must specify EITHER "poi" (existing POI id) OR "point" ({x,y,z} in metres), never both.
5. Valid effect types: "dimmerWave", "colorChase", "panTiltCircle", "panTiltSweep", "strobePulse".
   - speedBeats: 0.0625..64, phaseSpread: 0..4, size: 0..1.
   - colorChase MUST provide 2 to 4 hex colors in "colors".
   - waveforms: "sine", "saw", "square", "pulse", "triangle".
   - phaseModes: "index", "x", "y", "z", "radial".
6. Timeline events use track "cues", "fx", or "master":
   - Every event requires startBeat >= 0, beats > 0, and fadeInBeats + fadeOutBeats <= beats.
   - "cues" events require "preset" (preset name) and/or "look".
   - "fx" events require "effect".
   - "master" events require "level" in [0, 1].
7. Always include a concise human-readable "summary" explaining what you programmed.`

	if mode == "timeline" {
		return base + `

SONG-TO-TIMELINE MODE:
- Generate a complete "timeline" (and optional "presets"/"groups" referenced by it) aligned to the detected BPM, beat grid, energy curve, breakdowns, and drops.
- Use "replace": true on the timeline if creating or rewriting a song timeline.
- Create meaningful musical "sections" (e.g. Intro, Verse, Breakdown, Build-up, Drop, Outro) aligned to beat boundaries (multiples of 4 or 8 beats).
- Place high-impact cues, colorChase / strobePulse / panTiltCircle FX on drops/choruses; calmer dimmerWave / warm washes / lower master levels on breakdowns/intros; and fades into builds.`
	}

	return base + `

LIVE CONSOLE MODE:
- Use "programmer" (usually with "clear": true when establishing a new look, or false when layering) to immediately set the live stage look and effects.
- Create reusable "presets" or spatially sorted "groups" when helpful, and aim moving heads using POIs or 3D stage points.`
}

// BuildUserPrompt assembles the stage context, optional audio analysis, and
// user instruction into a single prompt string.
func BuildUserPrompt(req ActionPlanRequest) string {
	ctxBytes, _ := json.Marshal(req.StageContext)
	var b strings.Builder
	b.WriteString("STAGE CONTEXT (JSON):\n")
	b.Write(ctxBytes)
	b.WriteString("\n\n")

	if req.AudioAnalysis != nil {
		if req.AudioName != "" {
			fmt.Fprintf(&b, "AUDIO TRACK: %s\n", req.AudioName)
		}
		b.WriteString(audio.FormatForPrompt(*req.AudioAnalysis))
		b.WriteString("\n")
	}

	if req.Mode == "timeline" {
		if strings.TrimSpace(req.Prompt) != "" {
			fmt.Fprintf(&b, "STYLE / VIBE DIRECTION:\n%s\n", strings.TrimSpace(req.Prompt))
		} else {
			b.WriteString("STYLE / VIBE DIRECTION:\nChoreograph a dynamic, beat-synchronised 3D lighting timeline matching the song's drops, breakdowns, and energy.\n")
		}
	} else {
		fmt.Fprintf(&b, "USER REQUEST:\n%s\n", strings.TrimSpace(req.Prompt))
	}

	return b.String()
}

// ExtractJSON cleans markdown code fences or surrounding text from a model
// response so it can be decoded strictly by ParsePlan.
func ExtractJSON(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```") {
		if nl := strings.IndexByte(trimmed, '\n'); nl >= 0 {
			trimmed = trimmed[nl+1:]
		}
		if end := strings.LastIndex(trimmed, "```"); end >= 0 {
			trimmed = trimmed[:end]
		}
		trimmed = strings.TrimSpace(trimmed)
	}

	start := strings.IndexByte(trimmed, '{')
	end := strings.LastIndexByte(trimmed, '}')
	if start >= 0 && end > start {
		return bytes.TrimSpace([]byte(trimmed[start : end+1]))
	}
	return []byte(trimmed)
}
