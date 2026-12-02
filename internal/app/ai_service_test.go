package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lumenos/internal/ai"
	"lumenos/internal/appdir"
	"lumenos/internal/showfile"
)

func TestAIServiceSettingsIsolationFromShowfile(t *testing.T) {
	dirs := appdir.At(t.TempDir())
	if err := dirs.Ensure(); err != nil {
		t.Fatal(err)
	}

	c := NewConsole()
	if err := c.UseDataDirs(dirs); err != nil {
		t.Fatal(err)
	}
	svc := NewAIService(c)

	s := svc.GetSettings()
	s.ActiveProvider = ai.ProviderAnthropic
	ant := s.Providers[ai.ProviderAnthropic]
	ant.APIKey = "secret-anthropic-key-123"
	s.Providers[ai.ProviderAnthropic] = ant

	if err := svc.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if _, err := os.Stat(dirs.AISettings); err != nil {
		t.Fatalf("expected settings file at %s: %v", dirs.AISettings, err)
	}

	showPath := filepath.Join(dirs.Projects, "demo.lshow")
	if err := c.SaveShow(showPath); err != nil {
		t.Fatalf("SaveShow: %v", err)
	}
	rawShow, err := os.ReadFile(showPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawShow), "secret-anthropic-key-123") {
		t.Fatal("show file leaked API key")
	}

	// Reloading a fresh AIService reads saved settings back.
	svc2 := NewAIService(c)
	reloaded := svc2.GetSettings()
	if reloaded.ActiveProvider != ai.ProviderAnthropic || reloaded.Providers[ai.ProviderAnthropic].APIKey != "secret-anthropic-key-123" {
		t.Fatalf("reloaded settings = %+v", reloaded)
	}
}

func TestAIApplyAndUndoRestoresShowAndProgrammer(t *testing.T) {
	c := NewConsole()
	patchSvc := NewPatchService(c)
	if _, err := patchSvc.AddFixtures(AddFixturesRequest{
		DefinitionID: "generic/rgbw", Mode: "4ch", Count: 2, Name: "Wash", Universe: 1,
	}); err != nil {
		t.Fatal(err)
	}

	// Establish initial programmer state before AI runs.
	if err := c.Programmer.SetLook([]int{1}, showfile.Look{Dimmer: showfile.F(0.4), Color: showfile.S("#00ff00")}); err != nil {
		t.Fatal(err)
	}
	svc := NewAIService(c)
	if svc.CanUndo() {
		t.Fatal("CanUndo should be false initially")
	}

	plan := ai.AIActionPlan{
		Summary: "Red strobe + timeline",
		Groups:  []ai.GroupAction{{Name: "All Washes", Targets: ai.Targets{FixtureIDs: []int{1, 2}}}},
		Presets: []ai.PresetAction{{Name: "Hot Red", Type: showfile.PresetColor, Look: showfile.Look{Color: showfile.S("#ff0000")}}},
		Programmer: &ai.ProgrammerAction{
			Clear: true,
			Looks: []ai.LookAction{{Targets: ai.Targets{FixtureIDs: []int{2}}, Preset: "Hot Red", Look: &showfile.Look{Dimmer: showfile.F(1.0)}}},
			Effects: []ai.EffectAction{{
				Targets: ai.Targets{FixtureIDs: []int{1, 2}},
				Effect:  showfile.EffectSpec{Type: showfile.EffectDimmerWave, SpeedBeats: 2, PhaseSpread: 1, Size: 0.8},
			}},
		},
		Timeline: &ai.TimelineAction{
			Name: "AI Song",
			BPM:  128,
			Events: []ai.EventAction{{
				Track: showfile.TrackCues, Name: "Cue 1", StartBeat: 0, Beats: 8, Preset: "Hot Red",
			}},
		},
	}

	if _, err := c.ApplyAIActionPlan(plan); err != nil {
		t.Fatalf("ApplyAIActionPlan: %v", err)
	}
	if !svc.CanUndo() {
		t.Fatal("CanUndo should be true after ApplyAIActionPlan")
	}
	if len(c.show.Groups) != 1 || len(c.show.Presets) != 1 || len(c.show.Timelines) != 1 {
		t.Fatalf("show not updated: groups=%d presets=%d timelines=%d", len(c.show.Groups), len(c.show.Presets), len(c.show.Timelines))
	}
	stAfter := c.Programmer.State()
	if len(stAfter.Effects) != 1 {
		t.Fatalf("expected 1 live effect, got %d", len(stAfter.Effects))
	}

	if err := svc.UndoLastAIAction(); err != nil {
		t.Fatalf("UndoLastAIAction: %v", err)
	}
	if svc.CanUndo() {
		t.Fatal("CanUndo should be false after undo")
	}
	if len(c.show.Groups) != 0 || len(c.show.Presets) != 0 || len(c.show.Timelines) != 0 {
		t.Fatalf("show not restored: groups=%d presets=%d timelines=%d", len(c.show.Groups), len(c.show.Presets), len(c.show.Timelines))
	}

	stRestored := c.Programmer.State()
	if len(stRestored.Effects) != 0 {
		t.Fatalf("expected 0 live effects after undo, got %d", len(stRestored.Effects))
	}
	if len(stRestored.Fixtures) != 1 || stRestored.Fixtures[0].FixtureID != 1 || *stRestored.Fixtures[0].Look.Color != "#00ff00" {
		t.Fatalf("programmer fixtures not restored: %+v", stRestored.Fixtures)
	}
}

func TestAudioMiddleware(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "beat.wav")
	if err := os.WriteFile(wavPath, []byte("RIFFfakewav"), 0o644); err != nil {
		t.Fatal(err)
	}
	txtPath := filepath.Join(dir, "secret.json")
	if err := os.WriteFile(txtPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	handler := AudioMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	// Passthrough for non-audio routes.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	if rec.Code != http.StatusTeapot {
		t.Errorf("passthrough status = %d, want 418", rec.Code)
	}

	// Serves valid audio file.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio?path="+wavPath, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "RIFFfakewav" {
		t.Errorf("valid audio status=%d body=%q", rec.Code, rec.Body.String())
	}

	// Rejects non-audio extension.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio?path="+txtPath, nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-audio extension status = %d, want 403", rec.Code)
	}

	// Missing audio file returns 404.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/audio?path="+filepath.Join(dir, "missing.mp3"), nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing file status = %d, want 404", rec.Code)
	}
}
