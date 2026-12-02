package showfile

import (
	"errors"
	"fmt"
	"math"
)

/* --------------------------------------------------------------- effects */

// EffectType selects a parametric effect.
type EffectType string

const (
	EffectDimmerWave    EffectType = "dimmerWave"
	EffectColorChase    EffectType = "colorChase"
	EffectPanTiltCircle EffectType = "panTiltCircle"
	EffectPanTiltSweep  EffectType = "panTiltSweep"
	EffectStrobePulse   EffectType = "strobePulse"
)

// EffectTypes lists all effect types.
var EffectTypes = []EffectType{EffectDimmerWave, EffectColorChase, EffectPanTiltCircle, EffectPanTiltSweep, EffectStrobePulse}

// Waveform shapes a dimmer wave.
type Waveform string

const (
	WaveSine     Waveform = "sine"
	WaveSaw      Waveform = "saw"
	WaveSquare   Waveform = "square"
	WavePulse    Waveform = "pulse"
	WaveTriangle Waveform = "triangle"
)

// PhaseMode decides how an effect's phase is spread over its fixtures.
type PhaseMode string

const (
	PhaseIndex  PhaseMode = "index"  // order within the group / fixture set
	PhaseX      PhaseMode = "x"      // left → right in 3D
	PhaseY      PhaseMode = "y"      // bottom → top
	PhaseZ      PhaseMode = "z"      // upstage → downstage
	PhaseRadial PhaseMode = "radial" // from the stage centre outwards
)

// EffectSpec is a parametric, BPM-synchronised effect. It is used live (from
// the programmer) and inside timeline clips.
type EffectSpec struct {
	Type     EffectType `json:"type"`
	Fixtures FixtureSet `json:"fixtures"`
	// SpeedBeats is the length of one cycle in beats (0.25 … 16).
	SpeedBeats float64 `json:"speedBeats"`
	// Waveform of dimmer waves (default sine).
	Waveform Waveform `json:"waveform,omitempty"`
	// Colors of a colour chase: 2–4 "#rrggbb" values.
	Colors []string `json:"colors,omitempty"`
	// PhaseSpread is the share of one cycle spread over the fixtures
	// (0 = all in sync, 1 = evenly distributed over a full cycle).
	PhaseSpread float64   `json:"phaseSpread"`
	PhaseMode   PhaseMode `json:"phaseMode,omitempty"`
	// Size is the amplitude 0..1: wave depth, circle/sweep radius (1 = 60°)
	// or strobe flash intensity.
	Size float64 `json:"size"`
	// Center aims pan/tilt effects around a point; nil = the fixtures'
	// current position (live) or pan/tilt centre (timeline).
	Center *Target `json:"center,omitempty"`
	// PerCell runs the effect individually per pixel cell on multi-cell fixtures.
	PerCell bool `json:"perCell,omitempty"`
}

// Validate checks the parameters.
func (e *EffectSpec) Validate() error {
	known := false
	for _, t := range EffectTypes {
		known = known || t == e.Type
	}
	if !known {
		return fmt.Errorf("unknown effect type %q", e.Type)
	}
	if math.IsNaN(e.SpeedBeats) || e.SpeedBeats < 0.0625 || e.SpeedBeats > 64 {
		return errors.New("speedBeats must be 0.0625–64")
	}
	switch e.Waveform {
	case "", WaveSine, WaveSaw, WaveSquare, WavePulse, WaveTriangle:
	default:
		return fmt.Errorf("unknown waveform %q", e.Waveform)
	}
	switch e.PhaseMode {
	case "", PhaseIndex, PhaseX, PhaseY, PhaseZ, PhaseRadial:
	default:
		return fmt.Errorf("unknown phase mode %q", e.PhaseMode)
	}
	if math.IsNaN(e.PhaseSpread) || e.PhaseSpread < 0 || e.PhaseSpread > 4 {
		return errors.New("phaseSpread must be 0–4")
	}
	if math.IsNaN(e.Size) || e.Size < 0 || e.Size > 1 {
		return errors.New("size must be 0–1")
	}
	if e.Type == EffectColorChase && (len(e.Colors) < 2 || len(e.Colors) > 4) {
		return errors.New("colour chase needs 2–4 colours")
	}
	for _, c := range e.Colors {
		if _, _, _, err := ParseHex(c); err != nil {
			return err
		}
	}
	if e.Center != nil {
		return e.Center.Validate()
	}
	return nil
}

/* -------------------------------------------------------------- timeline */

// TrackKind is the content type of a timeline track.
type TrackKind string

const (
	TrackCues   TrackKind = "cues"   // scenes / presets / looks
	TrackFX     TrackKind = "fx"     // parametric effects
	TrackMaster TrackKind = "master" // intensity master (fades, blackouts)
	TrackAudio  TrackKind = "audio"  // audio / sound clips
)

// Timeline is a song / show sequence of clips on several tracks.
type Timeline struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	BPM        float64 `json:"bpm"`
	DurationMs int     `json:"durationMs"`
	// AudioPath optionally links a music file (playback is up to the UI).
	AudioPath string    `json:"audioPath,omitempty"`
	Loop      bool      `json:"loop"`
	Sections  []Section `json:"sections"`
	Tracks    []Track   `json:"tracks"`
}

// Section is a named region of a timeline (intro, verse, drop, …).
type Section struct {
	Name       string `json:"name"`
	StartMs    int    `json:"startMs"`
	DurationMs int    `json:"durationMs"`
}

// Track holds clips of one kind. Later tracks are layered over earlier ones.
type Track struct {
	ID    int       `json:"id"`
	Name  string    `json:"name"`
	Kind  TrackKind `json:"kind"`
	Muted bool      `json:"muted"`
	Clips []Clip    `json:"clips"`
}

// Clip is one event on a track.
type Clip struct {
	ID         int    `json:"id"`
	Name       string `json:"name,omitempty"`
	StartMs    int    `json:"startMs"`
	DurationMs int    `json:"durationMs"`
	FadeInMs   int    `json:"fadeInMs"`
	FadeOutMs  int    `json:"fadeOutMs"`
	// BeatAligned clips keep their position in beats when the BPM changes.
	BeatAligned bool `json:"beatAligned"`

	// Cue content (cues tracks): a preset and/or an inline look, applied to
	// Fixtures (generic attributes) — recorded fixture values of a preset
	// always go to their own fixtures.
	PresetID int        `json:"presetId,omitempty"`
	Look     *Look      `json:"look,omitempty"`
	Fixtures FixtureSet `json:"fixtures"`
	// Effect content (fx tracks).
	Effect *EffectSpec `json:"effect,omitempty"`
	// Level of a master clip (0..1): scales all timeline intensity.
	Level *float64 `json:"level,omitempty"`
	// Audio content (audio tracks).
	AudioPath     string   `json:"audioPath,omitempty"`
	AudioOffsetMs int      `json:"audioOffsetMs,omitempty"`
	Volume        *float64 `json:"volume,omitempty"`
}

// EndMs is the clip's end time.
func (c Clip) EndMs() int { return c.StartMs + c.DurationMs }

// Limits for timelines.
const (
	MinBPM          = 20
	MaxBPM          = 300
	MaxTimelineMs   = 6 * 60 * 60 * 1000
	DefaultBPM      = 120
	DefaultDuration = 60_000
)

// Validate checks structure and ranges; preset references are checked by
// Show.Validate.
func (t *Timeline) Validate() error {
	if math.IsNaN(t.BPM) || t.BPM < MinBPM || t.BPM > MaxBPM {
		return fmt.Errorf("timeline %q: bpm must be %d–%d", t.Name, MinBPM, MaxBPM)
	}
	if t.DurationMs < 1000 || t.DurationMs > MaxTimelineMs {
		return fmt.Errorf("timeline %q: duration must be 1 s – 6 h", t.Name)
	}
	for _, s := range t.Sections {
		if s.StartMs < 0 || s.DurationMs <= 0 {
			return fmt.Errorf("timeline %q: section %q has an invalid range", t.Name, s.Name)
		}
	}
	trackIDs, clipIDs := map[int]bool{}, map[int]bool{}
	for _, tr := range t.Tracks {
		if tr.ID <= 0 || trackIDs[tr.ID] {
			return fmt.Errorf("timeline %q: track %q has an invalid or duplicate id", t.Name, tr.Name)
		}
		trackIDs[tr.ID] = true
		switch tr.Kind {
		case TrackCues, TrackFX, TrackMaster, TrackAudio:
		default:
			return fmt.Errorf("timeline %q: track %q has unknown kind %q", t.Name, tr.Name, tr.Kind)
		}
		for _, c := range tr.Clips {
			where := fmt.Sprintf("timeline %q, track %q, clip %d", t.Name, tr.Name, c.ID)
			if c.ID <= 0 || clipIDs[c.ID] {
				return fmt.Errorf("%s: invalid or duplicate id", where)
			}
			clipIDs[c.ID] = true
			if c.StartMs < 0 || c.DurationMs <= 0 || c.FadeInMs < 0 || c.FadeOutMs < 0 || c.FadeInMs+c.FadeOutMs > c.DurationMs {
				return fmt.Errorf("%s: invalid timing", where)
			}
			if err := c.Look.Validate(); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			switch tr.Kind {
			case TrackCues:
				if c.PresetID == 0 && c.Look.IsEmpty() {
					return fmt.Errorf("%s: a cue needs a preset or a look", where)
				}
			case TrackFX:
				if c.Effect == nil {
					return fmt.Errorf("%s: an fx clip needs an effect", where)
				}
				if err := c.Effect.Validate(); err != nil {
					return fmt.Errorf("%s: %w", where, err)
				}
			case TrackMaster:
				if c.Level == nil || math.IsNaN(*c.Level) || *c.Level < 0 || *c.Level > 1 {
					return fmt.Errorf("%s: a master clip needs a level 0–1", where)
				}
			case TrackAudio:
				if c.AudioPath == "" {
					return fmt.Errorf("%s: an audio clip needs an audioPath", where)
				}
				if c.AudioOffsetMs < 0 {
					return fmt.Errorf("%s: audioOffsetMs must be >= 0", where)
				}
				if c.Volume != nil && (math.IsNaN(*c.Volume) || *c.Volume < 0 || *c.Volume > 1) {
					return fmt.Errorf("%s: audio volume must be 0–1", where)
				}
			}
		}
	}
	return nil
}

// NewTimeline returns an empty timeline with the standard tracks.
func NewTimeline(id int, name string) Timeline {
	return Timeline{
		ID: id, Name: name, BPM: DefaultBPM, DurationMs: DefaultDuration,
		Sections: []Section{},
		Tracks: []Track{
			{ID: 1, Name: "Scenes / Cues", Kind: TrackCues, Clips: []Clip{}},
			{ID: 2, Name: "FX / Chases", Kind: TrackFX, Clips: []Clip{}},
			{ID: 3, Name: "Master / Strobe", Kind: TrackMaster, Clips: []Clip{}},
			{ID: 4, Name: "Audio", Kind: TrackAudio, Clips: []Clip{}},
		},
	}
}

// BeatMs is the length of one beat in milliseconds.
func BeatMs(bpm float64) float64 { return 60000 / bpm }
