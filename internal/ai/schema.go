package ai

import "google.golang.org/genai"

// ActionPlanJSONSchema returns a standard JSON Schema describing AIActionPlan.
// Used by OpenAI Structured Outputs and Anthropic tool calling.
func ActionPlanJSONSchema() map[string]any {
	vec3 := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"x": map[string]any{"type": "number"},
			"y": map[string]any{"type": "number"},
			"z": map[string]any{"type": "number"},
		},
		"required": []string{"x", "y", "z"},
	}

	target := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"description":          "Either poi (Point of Interest ID) OR point ({x,y,z} in metres), never both.",
		"properties": map[string]any{
			"poi":   map[string]any{"type": "integer"},
			"point": vec3,
		},
	}

	targets := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"description":          "Select fixtures by group name, groupId, tag, or fixtureIds. Empty selects all fixtures.",
		"properties": map[string]any{
			"group":      map[string]any{"type": "string"},
			"groupId":    map[string]any{"type": "integer"},
			"tag":        map[string]any{"type": "string"},
			"fixtureIds": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
		},
	}

	look := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"dimmer": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"color":  map[string]any{"type": "string", "description": "Hex colour #rrggbb"},
			"cct":    map[string]any{"type": "number", "minimum": 1000, "maximum": 20000},
			"pan":    map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"tilt":   map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"target": target,
			"zoom":   map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"focus":  map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"iris":   map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"frost":  map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"strobe": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"gobo":   map[string]any{"type": "number", "minimum": 0, "maximum": 1},
		},
	}

	effectSpec := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"type":        map[string]any{"type": "string", "enum": []string{"dimmerWave", "colorChase", "panTiltCircle", "panTiltSweep", "strobePulse"}},
			"speedBeats":  map[string]any{"type": "number", "minimum": 0.0625, "maximum": 64},
			"waveform":    map[string]any{"type": "string", "enum": []string{"sine", "saw", "square", "pulse", "triangle"}},
			"colors":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "2 to 4 #rrggbb colours for colorChase"},
			"phaseSpread": map[string]any{"type": "number", "minimum": 0, "maximum": 4},
			"phaseMode":   map[string]any{"type": "string", "enum": []string{"index", "x", "y", "z", "radial"}},
			"size":        map[string]any{"type": "number", "minimum": 0, "maximum": 1},
			"center":      target,
		},
		"required": []string{"type", "speedBeats", "phaseSpread", "size"},
	}

	groupAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"name":     map[string]any{"type": "string"},
			"tags":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"color":    map[string]any{"type": "string"},
			"fixtures": targets,
			"sort":     map[string]any{"type": "string", "enum": []string{"index", "x", "y", "z", "radial"}},
		},
		"required": []string{"name", "fixtures"},
	}

	presetAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
			"type": map[string]any{"type": "string", "enum": []string{"intensity", "color", "position", "beam", "all"}},
			"look": look,
		},
		"required": []string{"name", "type", "look"},
	}

	lookAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"fixtures": targets,
			"preset":   map[string]any{"type": "string"},
			"look":     look,
		},
	}

	effectAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"fixtures": targets,
			"effect":   effectSpec,
		},
		"required": []string{"effect"},
	}

	programmerAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"clear":   map[string]any{"type": "boolean"},
			"looks":   map[string]any{"type": "array", "items": lookAction},
			"effects": map[string]any{"type": "array", "items": effectAction},
		},
	}

	sectionAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"name":      map[string]any{"type": "string"},
			"startBeat": map[string]any{"type": "number", "minimum": 0},
			"beats":     map[string]any{"type": "number", "exclusiveMinimum": 0},
		},
		"required": []string{"name", "startBeat", "beats"},
	}

	eventAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"track":        map[string]any{"type": "string", "enum": []string{"cues", "fx", "master"}},
			"name":         map[string]any{"type": "string"},
			"startBeat":    map[string]any{"type": "number", "minimum": 0},
			"beats":        map[string]any{"type": "number", "exclusiveMinimum": 0},
			"fadeInBeats":  map[string]any{"type": "number", "minimum": 0},
			"fadeOutBeats": map[string]any{"type": "number", "minimum": 0},
			"fixtures":     targets,
			"preset":       map[string]any{"type": "string"},
			"look":         look,
			"effect":       effectSpec,
			"level":        map[string]any{"type": "number", "minimum": 0, "maximum": 1},
		},
		"required": []string{"track", "startBeat", "beats"},
	}

	timelineAction := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"name":        map[string]any{"type": "string"},
			"bpm":         map[string]any{"type": "number", "minimum": 20, "maximum": 300},
			"lengthBeats": map[string]any{"type": "number"},
			"loop":        map[string]any{"type": "boolean"},
			"replace":     map[string]any{"type": "boolean"},
			"sections":    map[string]any{"type": "array", "items": sectionAction},
			"events":      map[string]any{"type": "array", "items": eventAction},
		},
		"required": []string{"name"},
	}

	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"summary":    map[string]any{"type": "string"},
			"groups":     map[string]any{"type": "array", "items": groupAction},
			"presets":    map[string]any{"type": "array", "items": presetAction},
			"programmer": programmerAction,
			"timeline":   timelineAction,
		},
		"required": []string{"summary"},
	}
}

// ActionPlanGenAISchema returns a google.golang.org/genai Schema for Gemini
// structured JSON responses.
func ActionPlanGenAISchema() *genai.Schema {
	f0 := 0.0
	f1 := 1.0
	f1000 := 1000.0
	f20000 := 20000.0
	f00625 := 0.0625
	f64 := 64.0
	f4 := 4.0
	f20 := 20.0
	f300 := 300.0

	vec3 := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"x": {Type: genai.TypeNumber},
			"y": {Type: genai.TypeNumber},
			"z": {Type: genai.TypeNumber},
		},
		Required: []string{"x", "y", "z"},
	}

	target := &genai.Schema{
		Type:        genai.TypeObject,
		Description: "Either poi (Point of Interest ID) OR point ({x,y,z} in metres), never both.",
		Properties: map[string]*genai.Schema{
			"poi":   {Type: genai.TypeInteger},
			"point": vec3,
		},
	}

	targets := &genai.Schema{
		Type:        genai.TypeObject,
		Description: "Address fixtures by group name, groupId, tag, or fixtureIds. Empty addresses all fixtures.",
		Properties: map[string]*genai.Schema{
			"group":      {Type: genai.TypeString},
			"groupId":    {Type: genai.TypeInteger},
			"tag":        {Type: genai.TypeString},
			"fixtureIds": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeInteger}},
		},
	}

	look := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"dimmer": {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"color":  {Type: genai.TypeString, Description: "Hex colour #rrggbb"},
			"cct":    {Type: genai.TypeNumber, Minimum: &f1000, Maximum: &f20000},
			"pan":    {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"tilt":   {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"target": target,
			"zoom":   {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"focus":  {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"iris":   {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"frost":  {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"strobe": {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"gobo":   {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
		},
	}

	effectSpec := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"type":        {Type: genai.TypeString, Enum: []string{"dimmerWave", "colorChase", "panTiltCircle", "panTiltSweep", "strobePulse"}},
			"speedBeats":  {Type: genai.TypeNumber, Minimum: &f00625, Maximum: &f64},
			"waveform":    {Type: genai.TypeString, Enum: []string{"sine", "saw", "square", "pulse", "triangle"}},
			"colors":      {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}, Description: "2 to 4 #rrggbb colours for colorChase"},
			"phaseSpread": {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f4},
			"phaseMode":   {Type: genai.TypeString, Enum: []string{"index", "x", "y", "z", "radial"}},
			"size":        {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
			"center":      target,
		},
		Required: []string{"type", "speedBeats", "phaseSpread", "size"},
	}

	groupAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"name":     {Type: genai.TypeString},
			"tags":     {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
			"color":    {Type: genai.TypeString},
			"fixtures": targets,
			"sort":     {Type: genai.TypeString, Enum: []string{"index", "x", "y", "z", "radial"}},
		},
		Required: []string{"name", "fixtures"},
	}

	presetAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"name": {Type: genai.TypeString},
			"type": {Type: genai.TypeString, Enum: []string{"intensity", "color", "position", "beam", "all"}},
			"look": look,
		},
		Required: []string{"name", "type", "look"},
	}

	lookAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"fixtures": targets,
			"preset":   {Type: genai.TypeString},
			"look":     look,
		},
	}

	effectAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"fixtures": targets,
			"effect":   effectSpec,
		},
		Required: []string{"effect"},
	}

	programmerAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"clear":   {Type: genai.TypeBoolean},
			"looks":   {Type: genai.TypeArray, Items: lookAction},
			"effects": {Type: genai.TypeArray, Items: effectAction},
		},
	}

	sectionAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"name":      {Type: genai.TypeString},
			"startBeat": {Type: genai.TypeNumber, Minimum: &f0},
			"beats":     {Type: genai.TypeNumber},
		},
		Required: []string{"name", "startBeat", "beats"},
	}

	eventAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"track":        {Type: genai.TypeString, Enum: []string{"cues", "fx", "master"}},
			"name":         {Type: genai.TypeString},
			"startBeat":    {Type: genai.TypeNumber, Minimum: &f0},
			"beats":        {Type: genai.TypeNumber},
			"fadeInBeats":  {Type: genai.TypeNumber, Minimum: &f0},
			"fadeOutBeats": {Type: genai.TypeNumber, Minimum: &f0},
			"fixtures":     targets,
			"preset":       {Type: genai.TypeString},
			"look":         look,
			"effect":       effectSpec,
			"level":        {Type: genai.TypeNumber, Minimum: &f0, Maximum: &f1},
		},
		Required: []string{"track", "startBeat", "beats"},
	}

	timelineAction := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"name":        {Type: genai.TypeString},
			"bpm":         {Type: genai.TypeNumber, Minimum: &f20, Maximum: &f300},
			"lengthBeats": {Type: genai.TypeNumber},
			"loop":        {Type: genai.TypeBoolean},
			"replace":     {Type: genai.TypeBoolean},
			"sections":    {Type: genai.TypeArray, Items: sectionAction},
			"events":      {Type: genai.TypeArray, Items: eventAction},
		},
		Required: []string{"name"},
	}

	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"summary":    {Type: genai.TypeString},
			"groups":     {Type: genai.TypeArray, Items: groupAction},
			"presets":    {Type: genai.TypeArray, Items: presetAction},
			"programmer": programmerAction,
			"timeline":   timelineAction,
		},
		Required: []string{"summary"},
	}
}
