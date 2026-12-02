package app

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"lumenos/internal/audio"
	"lumenos/internal/showfile"
	"lumenos/internal/timeline"
)

// TimelineService edits timelines and controls playback.
type TimelineService struct {
	c *Console
}

// NewTimelineService creates the service.
func NewTimelineService(c *Console) *TimelineService { return &TimelineService{c: c} }

// TimelineInfo is a timeline with the problems found when compiling it.
type TimelineInfo struct {
	showfile.Timeline
	Problems []string `json:"problems"`
}

// ListTimelines returns all timelines.
func (s *TimelineService) ListTimelines() []TimelineInfo {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	out := make([]TimelineInfo, 0, len(s.c.show.Timelines))
	for _, t := range s.c.show.Timelines {
		p := s.c.timelineProblems[t.ID]
		if p == nil {
			p = []string{}
		}
		out = append(out, TimelineInfo{Timeline: t, Problems: p})
	}
	return out
}

// CreateTimeline adds an empty timeline with the standard tracks and makes
// it current.
func (s *TimelineService) CreateTimeline(name string) (showfile.Timeline, error) {
	var t showfile.Timeline
	err := s.c.mutate(func(show *showfile.Show) error {
		id := nextID(show.Timelines, func(x showfile.Timeline) int { return x.ID })
		if strings.TrimSpace(name) == "" {
			name = fmt.Sprintf("Timeline %d", id)
		}
		t = showfile.NewTimeline(id, strings.TrimSpace(name))
		t.BPM = show.BPM
		show.Timelines = append(show.Timelines, t)
		return nil
	})
	if err == nil {
		_, _ = s.c.Player.Select(t.ID)
	}
	return t, err
}

// SaveTimeline replaces a timeline (the editor sends the whole timeline
// after each edit). Clip and track IDs of 0 are assigned.
func (s *TimelineService) SaveTimeline(t showfile.Timeline) (showfile.Timeline, error) {
	if t.Sections == nil {
		t.Sections = []showfile.Section{}
	}
	nextTrack := nextID(t.Tracks, func(x showfile.Track) int { return x.ID })
	nextClip := 1
	for _, tr := range t.Tracks {
		nextClip = max(nextClip, nextID(tr.Clips, func(x showfile.Clip) int { return x.ID }))
	}
	for i := range t.Tracks {
		tr := &t.Tracks[i]
		if tr.ID == 0 {
			tr.ID = nextTrack
			nextTrack++
		}
		if tr.Clips == nil {
			tr.Clips = []showfile.Clip{}
		}
		for j := range tr.Clips {
			if tr.Clips[j].ID == 0 {
				tr.Clips[j].ID = nextClip
				nextClip++
			}
		}
	}
	if err := t.Validate(); err != nil {
		return t, err
	}
	err := s.c.mutate(func(show *showfile.Show) error {
		for _, tr := range t.Tracks {
			for _, c := range tr.Clips {
				if c.PresetID != 0 && !slices.ContainsFunc(show.Presets, func(p showfile.Preset) bool { return p.ID == c.PresetID }) {
					return fmt.Errorf("clip %d: unknown preset %d", c.ID, c.PresetID)
				}
			}
		}
		for i := range show.Timelines {
			if show.Timelines[i].ID == t.ID {
				show.Timelines[i] = t
				return nil
			}
		}
		return fmt.Errorf("timeline %d not found", t.ID)
	})
	return t, err
}

// DeleteTimeline removes a timeline.
func (s *TimelineService) DeleteTimeline(id int) error {
	return s.c.mutate(func(show *showfile.Show) error {
		n := len(show.Timelines)
		show.Timelines = slices.DeleteFunc(show.Timelines, func(t showfile.Timeline) bool { return t.ID == id })
		if len(show.Timelines) == n {
			return fmt.Errorf("timeline %d not found", id)
		}
		return nil
	})
}

// SetBPM changes a timeline's tempo. Beat-aligned clips and sections keep
// their position in beats; playback continues at the same beat.
func (s *TimelineService) SetBPM(id int, bpm float64) (showfile.Timeline, error) {
	if math.IsNaN(bpm) || bpm < showfile.MinBPM || bpm > showfile.MaxBPM {
		return showfile.Timeline{}, fmt.Errorf("bpm must be %d–%d", showfile.MinBPM, showfile.MaxBPM)
	}
	var out showfile.Timeline
	var factor float64
	err := s.c.mutate(func(show *showfile.Show) error {
		i := slices.IndexFunc(show.Timelines, func(t showfile.Timeline) bool { return t.ID == id })
		if i < 0 {
			return fmt.Errorf("timeline %d not found", id)
		}
		t := &show.Timelines[i]
		factor = t.BPM / bpm
		scale := func(ms int) int { return int(math.Round(float64(ms) * factor)) }
		for ti := range t.Tracks {
			for ci := range t.Tracks[ti].Clips {
				c := &t.Tracks[ti].Clips[ci]
				if c.BeatAligned {
					c.StartMs, c.DurationMs = scale(c.StartMs), max(1, scale(c.DurationMs))
					c.FadeInMs, c.FadeOutMs = scale(c.FadeInMs), scale(c.FadeOutMs)
					if c.FadeInMs+c.FadeOutMs > c.DurationMs {
						c.FadeOutMs = c.DurationMs - c.FadeInMs
					}
				}
			}
		}
		for si := range t.Sections {
			t.Sections[si].StartMs = scale(t.Sections[si].StartMs)
			t.Sections[si].DurationMs = max(1, scale(t.Sections[si].DurationMs))
		}
		t.DurationMs = max(1000, scale(t.DurationMs))
		t.BPM = bpm
		out = *t
		if st := s.c.Player.Status(); st.TimelineID == id {
			s.c.Player.ScaleTime(factor)
		}
		return nil
	})
	return out, err
}

// GetTransport returns the playback state.
func (s *TimelineService) GetTransport() timeline.Transport { return s.c.Player.Status() }

// Select makes a timeline current.
func (s *TimelineService) Select(id int) (timeline.Transport, error) { return s.c.Player.Select(id) }

// Play starts or resumes the current timeline.
func (s *TimelineService) Play() (timeline.Transport, error) { return s.c.Player.Play() }

// Pause holds the current position.
func (s *TimelineService) Pause() (timeline.Transport, error) { return s.c.Player.Pause() }

// Stop ends playback and releases the timeline output.
func (s *TimelineService) Stop() (timeline.Transport, error) { return s.c.Player.Stop() }

// Seek jumps to a position in ms (scrubbing previews the look on stage).
func (s *TimelineService) Seek(ms float64) (timeline.Transport, error) {
	if math.IsNaN(ms) {
		return s.c.Player.Status(), errors.New("invalid position")
	}
	return s.c.Player.Seek(ms)
}

// maxTimelineAudioBytes caps a single audio file read into memory over IPC (150 MiB).
const maxTimelineAudioBytes = 150 << 20

// AudioFileData is an audio file payload transferred over Wails IPC so playback
// works identically in dev mode and production builds without custom-scheme
// streaming issues.
type AudioFileData struct {
	Data string `json:"data"` // base64-encoded file bytes
	MIME string `json:"mime"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// PickAudioFile opens a native file picker for timeline audio clips. Returns ""
// when cancelled.
func (s *TimelineService) PickAudioFile() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("application not running")
	}
	dlg := app.Dialog.OpenFile().
		SetTitle("Select Audio File").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Audio Files (*.mp3, *.wav, *.ogg, *.flac, *.m4a, *.aac, *.webm)", "*.mp3;*.wav;*.ogg;*.flac;*.m4a;*.aac;*.webm")
	if w := app.Window.Current(); w != nil {
		dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// ReadAudioData reads a local supported audio file and returns its base64 bytes
// and MIME type for Web Audio decoding in the frontend.
func (s *TimelineService) ReadAudioData(path string) (AudioFileData, error) {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "" || cleanPath == "." {
		return AudioFileData{}, errors.New("missing audio path")
	}
	if !audio.IsSupportedAudioExt(cleanPath) {
		return AudioFileData{}, fmt.Errorf("unsupported audio format %q", filepath.Ext(cleanPath))
	}
	info, err := os.Stat(cleanPath)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		return AudioFileData{}, fmt.Errorf("audio file not found: %s", cleanPath)
	}
	if info.Size() > maxTimelineAudioBytes {
		return AudioFileData{}, fmt.Errorf("audio file too large (%d MB, max %d MB)", info.Size()>>20, maxTimelineAudioBytes>>20)
	}
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		return AudioFileData{}, fmt.Errorf("read audio file: %w", err)
	}
	return AudioFileData{
		Data: base64.StdEncoding.EncodeToString(raw),
		MIME: audio.DetectMIME(cleanPath),
		Name: filepath.Base(cleanPath),
		Size: info.Size(),
	}, nil
}
