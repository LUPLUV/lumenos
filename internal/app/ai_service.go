package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"lumenos/internal/ai"
	"lumenos/internal/audio"
	"lumenos/internal/fixture"
	"lumenos/internal/showfile"
)

const maxNativeAudioBytes = 40 * 1024 * 1024

// AIService exposes the multi-provider AI engine, settings persistence,
// live prompting, Song-to-Show audio analysis, and AI undo to the frontend.
type AIService struct {
	c        *Console
	registry *ai.Registry

	mu             sync.Mutex
	settings       ai.Settings
	loadedFromPath string
}

// NewAIService creates the service with the default provider registry.
func NewAIService(c *Console) *AIService {
	return &AIService{
		c:        c,
		registry: ai.NewDefaultRegistry(),
		settings: ai.DefaultSettings(),
	}
}

// PromptResponse is returned after executing a live AI prompt.
type PromptResponse struct {
	Result       ai.Result `json:"result"`
	ProviderName string    `json:"providerName"`
	PlanJSON     string    `json:"planJson"`
	CanUndo      bool      `json:"canUndo"`
}

// SongShowRequest describes the audio source and vibe prompt for Song-to-Show.
type SongShowRequest struct {
	FilePath    string `json:"filePath"`
	FileName    string `json:"fileName"`
	AudioBase64 string `json:"audioBase64"`
	VibePrompt  string `json:"vibePrompt"`
}

// SongShowResponse is returned after generating a timeline from an audio file.
type SongShowResponse struct {
	Result       ai.Result      `json:"result"`
	TimelineID   int            `json:"timelineId"`
	TimelineName string         `json:"timelineName"`
	AudioPath    string         `json:"audioPath"`
	Analysis     audio.Analysis `json:"analysis"`
	ProviderName string         `json:"providerName"`
	PlanJSON     string         `json:"planJson"`
	CanUndo      bool           `json:"canUndo"`
}

// MapFixtureRequest asks a chosen AI provider/model to refine a fixture definition.
type MapFixtureRequest struct {
	ProviderID string                    `json:"providerId"`
	Model      string                    `json:"model"`
	Fixture    fixture.FixtureDefinition `json:"fixture"`
	Notes      string                    `json:"notes"`
}

// MapFixtureResponse returns the validated AI-refined fixture as an unsaved draft.
type MapFixtureResponse struct {
	Fixture      fixture.FixtureDefinition `json:"fixture"`
	ProviderName string                    `json:"providerName"`
	Model        string                    `json:"model"`
	UsedRawOFL   bool                      `json:"usedRawOfl"`
}

func (s *AIService) settingsPath() string {
	s.c.mu.RLock()
	p := s.c.Dirs.AISettings
	s.c.mu.RUnlock()
	if p != "" {
		return p
	}
	return filepath.Join(os.TempDir(), "lumenos_ai_settings.json")
}

func (s *AIService) audioDir() string {
	s.c.mu.RLock()
	d := s.c.Dirs.Audio
	s.c.mu.RUnlock()
	if d != "" {
		return d
	}
	return os.TempDir()
}

func (s *AIService) ensureSettingsLoaded() ai.Settings {
	path := s.settingsPath()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadedFromPath != path {
		loaded, err := ai.LoadSettings(path)
		if err == nil {
			s.settings = loaded
		} else {
			s.settings = ai.DefaultSettings()
		}
		s.loadedFromPath = path
	}
	return s.settings.Normalise()
}

// GetSettings returns the current AI provider settings.
func (s *AIService) GetSettings() ai.Settings {
	return s.ensureSettingsLoaded()
}

// SaveSettings validates and persists AI provider settings to the local app
// config file (never inside .lshow showfiles).
func (s *AIService) SaveSettings(next ai.Settings) error {
	norm := next.Normalise()
	if _, ok := s.registry.Meta(norm.ActiveProvider); !ok {
		return fmt.Errorf("unknown provider %q", norm.ActiveProvider)
	}
	path := s.settingsPath()
	if err := ai.SaveSettings(path, norm); err != nil {
		return err
	}
	s.mu.Lock()
	s.settings = norm
	s.loadedFromPath = path
	s.mu.Unlock()
	return nil
}

// ListProviders returns metadata for all registered AI providers.
func (s *AIService) ListProviders() []ai.ProviderMeta {
	return s.registry.ListMeta()
}

// TestConnection tests connectivity with the specified provider configuration.
func (s *AIService) TestConnection(providerID string, cfg ai.ProviderConfig) error {
	p, err := s.registry.Build(providerID, cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return p.TestConnection(ctx)
}

func (s *AIService) buildActiveProvider() (ai.AIProvider, error) {
	settings := s.ensureSettingsLoaded()
	id, cfg := settings.ActiveConfig()
	return s.registry.Build(id, cfg)
}

// CanUndo reports whether an AI action snapshot is available to restore.
func (s *AIService) CanUndo() bool {
	return s.c.CanUndoAI()
}

// UndoLastAIAction restores the show and programmer state captured right
// before the last applied AI action plan.
func (s *AIService) UndoLastAIAction() error {
	return s.c.RestoreAIUndo()
}

// HasRawOFL reports whether original raw OFL JSON is cached for fixtureID.
func (s *AIService) HasRawOFL(fixtureID string) bool {
	if strings.TrimSpace(fixtureID) == "" {
		return false
	}
	return s.c.Library.HasRawOFL(fixtureID)
}

// MapFixtureWithAI refines a fixture definition using the chosen AI provider
// and model (using the saved API key/BaseURL without changing the global active
// provider) and returns the validated result as a reviewable draft.
func (s *AIService) MapFixtureWithAI(req MapFixtureRequest) (MapFixtureResponse, error) {
	settings := s.ensureSettingsLoaded()
	providerID := strings.TrimSpace(req.ProviderID)
	if providerID == "" {
		providerID = settings.ActiveProvider
	}
	cfg := settings.Providers[providerID]
	if strings.TrimSpace(req.Model) != "" {
		cfg.Model = strings.TrimSpace(req.Model)
	}
	provider, err := s.registry.Build(providerID, cfg)
	if err != nil {
		return MapFixtureResponse{}, err
	}

	var rawOFL string
	usedRawOFL := false
	if req.Fixture.ID != "" {
		if data, ok := s.c.Library.RawOFL(req.Fixture.ID); ok {
			rawOFL = string(data)
			usedRawOFL = true
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	mapped, err := ai.MapFixtureWithProvider(ctx, provider, ai.FixtureMapRequest{
		Fixture: req.Fixture,
		RawOFL:  rawOFL,
		Notes:   req.Notes,
	})
	if err != nil {
		return MapFixtureResponse{}, err
	}

	return MapFixtureResponse{
		Fixture:      *mapped,
		ProviderName: provider.Name(),
		Model:        cfg.Model,
		UsedRawOFL:   usedRawOFL,
	}, nil
}

// BuildStageContext exports the current show for an LLM prompt.
func (s *AIService) BuildStageContext() ai.StageContextJSON {
	s.c.mu.RLock()
	defer s.c.mu.RUnlock()
	return ai.BuildStageContext(s.c.show, s.c.Rig())
}

// StageContextText returns the context as compact JSON, ready to paste into
// a prompt, and its size in bytes (≈ 4 bytes per token).
func (s *AIService) StageContextText() (string, error) {
	data, err := json.Marshal(s.BuildStageContext())
	return string(data), err
}

// ApplyActionPlan validates a JSON action plan and applies it. Either the
// whole plan is applied or nothing.
func (s *AIService) ApplyActionPlan(planJSON string) (ai.Result, error) {
	plan, err := ai.ParsePlan([]byte(planJSON))
	if err != nil {
		return ai.Result{}, err
	}
	return s.c.ApplyAIActionPlan(plan)
}

// ExamplePlan returns a small valid plan for the current show (documentation
// for users and a template for prompts).
func (s *AIService) ExamplePlan() string {
	data, _ := json.MarshalIndent(ai.AIActionPlan{
		Summary: "Blue wash, spots on centre stage, slow wave",
		Presets: []ai.PresetAction{{Name: "Deep Blue", Type: showfile.PresetColor, Look: showfile.Look{Color: showfile.S("#0030ff")}}},
		Programmer: &ai.ProgrammerAction{
			Clear: true,
			Looks: []ai.LookAction{
				{Preset: "Deep Blue", Look: &showfile.Look{Dimmer: showfile.F(0.8)}},
				{Targets: ai.Targets{Tag: "spot"}, Look: &showfile.Look{Target: &showfile.Target{POI: 1}}},
			},
			Effects: []ai.EffectAction{{Effect: showfile.EffectSpec{
				Type: showfile.EffectDimmerWave, SpeedBeats: 4, Waveform: showfile.WaveSine,
				PhaseSpread: 1, PhaseMode: showfile.PhaseX, Size: 0.6,
			}}},
		},
	}, "", "  ")
	return string(data)
}

// RunPrompt sends a natural-language lighting instruction to the active AI
// provider, validates the returned AIActionPlan against patched fixtures and
// bounds, snapshots state for Undo, and applies it.
func (s *AIService) RunPrompt(prompt string) (PromptResponse, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return PromptResponse{}, errors.New("prompt cannot be empty")
	}
	provider, err := s.buildActiveProvider()
	if err != nil {
		return PromptResponse{}, err
	}

	stageCtx := s.BuildStageContext()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	plan, err := provider.GenerateActionPlan(ctx, ai.ActionPlanRequest{
		Prompt:       prompt,
		StageContext: stageCtx,
		Mode:         "live",
	})
	if err != nil {
		return PromptResponse{}, err
	}

	s.c.mu.RLock()
	err = ai.ValidateActionPlan(s.c.show, s.c.Rig(), *plan)
	s.c.mu.RUnlock()
	if err != nil {
		return PromptResponse{}, err
	}

	res, err := s.c.ApplyAIActionPlan(*plan)
	if err != nil {
		return PromptResponse{}, err
	}

	planBytes, _ := json.MarshalIndent(plan, "", "  ")
	return PromptResponse{
		Result:       res,
		ProviderName: provider.Name(),
		PlanJSON:     string(planBytes),
		CanUndo:      s.c.CanUndoAI(),
	}, nil
}

// PickAudioFile opens a native file picker for audio tracks. Returns "" if cancelled.
func (s *AIService) PickAudioFile() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("application not running")
	}
	dlg := app.Dialog.OpenFile().
		SetTitle("Select Audio Track").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Audio Files (*.mp3, *.wav, *.ogg, *.flac, *.m4a, *.aac)", "*.mp3;*.wav;*.ogg;*.flac;*.m4a;*.aac;*.webm")
	if w := app.Window.Current(); w != nil {
		dlg.AttachToWindow(w)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

func (s *AIService) resolveAudioFile(req SongShowRequest) (string, error) {
	if strings.TrimSpace(req.AudioBase64) != "" {
		rawB64 := strings.TrimSpace(req.AudioBase64)
		if idx := strings.Index(rawB64, ","); idx >= 0 && strings.Contains(rawB64[:idx], ";base64") {
			rawB64 = rawB64[idx+1:]
		}
		data, err := base64.StdEncoding.DecodeString(rawB64)
		if err != nil {
			return "", fmt.Errorf("decode uploaded audio: %w", err)
		}
		if len(data) == 0 {
			return "", errors.New("uploaded audio file is empty")
		}
		name := filepath.Base(strings.TrimSpace(req.FileName))
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = "track.wav"
		}
		if !audio.IsSupportedAudioExt(name) {
			return "", fmt.Errorf("unsupported audio file extension %q", filepath.Ext(name))
		}
		dir := s.audioDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("create audio folder: %w", err)
		}
		safeName := fmt.Sprintf("%s_%s", time.Now().Format("20060102-150405"), sanitizeFilename(name))
		dest := filepath.Join(dir, safeName)
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return "", fmt.Errorf("save uploaded audio: %w", err)
		}
		return dest, nil
	}

	path := strings.TrimSpace(req.FilePath)
	if path == "" {
		return "", errors.New("no audio file selected")
	}
	if !audio.IsSupportedAudioExt(path) {
		return "", fmt.Errorf("unsupported audio format %q", filepath.Ext(path))
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		return "", fmt.Errorf("audio file not found: %s", path)
	}
	return path, nil
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func (s *AIService) emitProgress(stage, message string, percent int) {
	s.c.emitEvent(EventAIProgress, AIProgress{
		Stage:   stage,
		Message: message,
		Percent: percent,
	})
}

// GenerateSongShow runs local beat/energy analysis on an audio file, routes
// either native audio + analysis (Gemini) or beat/energy analysis (Claude,
// OpenAI, Ollama) to the active provider, validates the returned timeline,
// attaches the audio file, and activates the timeline.
func (s *AIService) GenerateSongShow(req SongShowRequest) (SongShowResponse, error) {
	provider, err := s.buildActiveProvider()
	if err != nil {
		return SongShowResponse{}, err
	}

	audioPath, err := s.resolveAudioFile(req)
	if err != nil {
		return SongShowResponse{}, err
	}

	s.emitProgress("analyzing", "Analysiere Beats & Energie...", 20)
	analyzeCtx, cancelAnalyze := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancelAnalyze()
	analysis, err := audio.AnalyzeFile(analyzeCtx, audioPath)
	if err != nil {
		return SongShowResponse{}, err
	}

	s.emitProgress("generating", "KI choreografiert 3D-Show...", 55)
	stageCtx := s.BuildStageContext()
	planReq := ai.ActionPlanRequest{
		Prompt:        strings.TrimSpace(req.VibePrompt),
		StageContext:  stageCtx,
		AudioAnalysis: &analysis,
		AudioName:     filepath.Base(audioPath),
		Mode:          "timeline",
	}
	if provider.SupportsNativeAudio() {
		if info, statErr := os.Stat(audioPath); statErr == nil && info.Size() <= maxNativeAudioBytes {
			if raw, readErr := os.ReadFile(audioPath); readErr == nil {
				planReq.AudioData = raw
				planReq.AudioMIME = audio.DetectMIME(audioPath)
			}
		}
	}

	genCtx, cancelGen := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancelGen()
	plan, err := provider.GenerateActionPlan(genCtx, planReq)
	if err != nil {
		return SongShowResponse{}, err
	}
	if plan.Timeline == nil {
		return SongShowResponse{}, errors.New("AI response did not include a timeline")
	}

	if strings.TrimSpace(plan.Timeline.Name) == "" {
		base := strings.TrimSuffix(filepath.Base(audioPath), filepath.Ext(audioPath))
		plan.Timeline.Name = base
	}
	if plan.Timeline.BPM < showfile.MinBPM || plan.Timeline.BPM > showfile.MaxBPM {
		bpm := math.Round(analysis.BPM*10) / 10
		if bpm < showfile.MinBPM {
			bpm = showfile.DefaultBPM
		} else if bpm > showfile.MaxBPM {
			bpm = showfile.MaxBPM
		}
		plan.Timeline.BPM = bpm
	}

	s.emitProgress("applying", "Wende Show-Timeline an...", 85)
	s.c.mu.RLock()
	err = ai.ValidateActionPlan(s.c.show, s.c.Rig(), *plan)
	s.c.mu.RUnlock()
	if err != nil {
		return SongShowResponse{}, err
	}

	res, err := s.c.ApplyAIActionPlan(*plan)
	if err != nil {
		return SongShowResponse{}, err
	}

	var tlID int
	var tlName string
	s.c.mu.Lock()
	for i := range s.c.show.Timelines {
		tl := &s.c.show.Timelines[i]
		if strings.EqualFold(tl.Name, plan.Timeline.Name) {
			tl.AudioPath = audioPath
			durMs := tl.DurationMs
			if analysis.DurationMs > 0 {
				durMs = min(showfile.MaxTimelineMs, max(1000, analysis.DurationMs))
				if durMs > tl.DurationMs {
					tl.DurationMs = durMs
				}
			}
			// Place the song as an audio clip on an Audio track so it is visible
			// and editable on a sound line in the timeline.
			hasAudioClip := false
			for _, tr := range tl.Tracks {
				if tr.Kind == showfile.TrackAudio && len(tr.Clips) > 0 {
					hasAudioClip = true
					break
				}
			}
			if !hasAudioClip {
				nextClipID := 1
				for _, tr := range tl.Tracks {
					nextClipID = max(nextClipID, nextID(tr.Clips, func(c showfile.Clip) int { return c.ID }))
				}
				vol := 1.0
				audioClip := showfile.Clip{
					ID:          nextClipID,
					Name:        strings.TrimSuffix(filepath.Base(audioPath), filepath.Ext(audioPath)),
					StartMs:     0,
					DurationMs:  durMs,
					BeatAligned: false,
					AudioPath:   audioPath,
					Volume:      &vol,
				}
				audioTrackIdx := -1
				for ti := range tl.Tracks {
					if tl.Tracks[ti].Kind == showfile.TrackAudio {
						audioTrackIdx = ti
						break
					}
				}
				if audioTrackIdx >= 0 {
					tl.Tracks[audioTrackIdx].Clips = append(tl.Tracks[audioTrackIdx].Clips, audioClip)
				} else {
					nextTrackID := nextID(tl.Tracks, func(tr showfile.Track) int { return tr.ID })
					tl.Tracks = append([]showfile.Track{{
						ID:    nextTrackID,
						Name:  "Audio",
						Kind:  showfile.TrackAudio,
						Clips: []showfile.Clip{audioClip},
					}}, tl.Tracks...)
				}
			}
			tlID = tl.ID
			tlName = tl.Name
		}
	}
	if tlID != 0 {
		s.c.rebuildLocked()
	}
	s.c.mu.Unlock()

	if tlID != 0 {
		s.c.notifyShowChanged()
		_, _ = s.c.Player.Select(tlID)
	}

	s.emitProgress("done", "Show-Timeline erstellt!", 100)

	planBytes, _ := json.MarshalIndent(plan, "", "  ")
	return SongShowResponse{
		Result:       res,
		TimelineID:   tlID,
		TimelineName: tlName,
		AudioPath:    audioPath,
		Analysis:     analysis,
		ProviderName: provider.Name(),
		PlanJSON:     string(planBytes),
		CanUndo:      s.c.CanUndoAI(),
	}, nil
}

/* ----------------------------------------------------- Console AI helpers */

func cloneShowSnapshot(s *showfile.Show) (*showfile.Show, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	out := &showfile.Show{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	return out, nil
}

// CanUndoAI reports whether an AI undo snapshot exists.
func (c *Console) CanUndoAI() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.aiUndo != nil
}

// RestoreAIUndo restores the show and programmer state captured before the
// last ApplyAIActionPlan call.
func (c *Console) RestoreAIUndo() error {
	c.mu.Lock()
	snap := c.aiUndo
	if snap == nil {
		c.mu.Unlock()
		return errors.New("no AI action to undo")
	}
	c.aiUndo = nil
	snap.show.Outputs = c.Outputs.Configs()
	c.show = snap.show
	c.markDirtyLocked()
	c.mu.Unlock()

	c.Programmer.Restore(snap.prog)
	c.notifyShowChanged()
	return nil
}

// ApplyAIActionPlan applies a plan: snapshots the current state for undo,
// applies the show part atomically (validated on a copy first), then applies
// the live programmer part.
func (c *Console) ApplyAIActionPlan(plan ai.AIActionPlan) (ai.Result, error) {
	c.mu.Lock()
	prevShow, snapErr := cloneShowSnapshot(c.show)
	next, live, res, err := ai.ApplyAIActionPlan(c.show, c.Rig(), plan)
	if err != nil {
		c.mu.Unlock()
		return ai.Result{}, err
	}
	if snapErr == nil {
		c.aiUndo = &aiSnapshot{
			show: prevShow,
			prog: c.Programmer.Snapshot(),
		}
	}
	// Keep what the plan can't know about.
	next.Outputs = c.Outputs.Configs()
	c.show = next
	c.markDirtyLocked()
	c.mu.Unlock()
	c.notifyShowChanged()

	if live != nil {
		if err := c.applyLivePlan(live); err != nil {
			return res, errors.New("show updated, but the live part failed: " + err.Error())
		}
	}
	return res, nil
}

func (c *Console) applyLivePlan(live *ai.LivePlan) error {
	p := c.Programmer
	if live.Clear {
		p.Release(nil)
	}
	rig := c.Rig()
	for _, l := range live.Looks {
		ids := rig.Resolve(l.Fixtures)
		if l.Preset != nil {
			if err := p.ApplyPreset(l.Preset, ids); err != nil {
				return err
			}
		}
		if !l.Look.IsEmpty() {
			if err := p.SetLook(ids, l.Look); err != nil {
				return err
			}
		}
	}
	for _, e := range live.Effects {
		if _, err := p.StartEffect(e); err != nil {
			return err
		}
	}
	return nil
}
