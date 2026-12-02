package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"lumenos/internal/audio"
	"lumenos/internal/fixture"
	"lumenos/internal/showfile"
)

func TestDefaultRegistryAndBuild(t *testing.T) {
	reg := NewDefaultRegistry()
	metas := reg.ListMeta()
	if len(metas) != 4 {
		t.Fatalf("expected 4 providers, got %d", len(metas))
	}

	seen := map[string]ProviderMeta{}
	for _, m := range metas {
		seen[m.ID] = m
	}

	if !seen[ProviderGemini].SupportsNativeAudio {
		t.Error("gemini should support native audio")
	}
	for _, id := range []string{ProviderOpenAI, ProviderAnthropic, ProviderCustom} {
		m, ok := seen[id]
		if !ok {
			t.Fatalf("missing provider %q", id)
		}
		if m.SupportsNativeAudio {
			t.Errorf("%s should not claim native audio support", id)
		}
	}

	if _, err := reg.Build("unknown", ProviderConfig{}); err == nil {
		t.Error("expected error for unknown provider")
	}
	if _, err := reg.Build(ProviderGemini, ProviderConfig{}); err == nil {
		t.Error("expected error when gemini APIKey is empty")
	}
	if _, err := reg.Build(ProviderOpenAI, ProviderConfig{}); err == nil {
		t.Error("expected error when openai APIKey is empty")
	}
	if _, err := reg.Build(ProviderAnthropic, ProviderConfig{}); err == nil {
		t.Error("expected error when anthropic APIKey is empty")
	}
	if _, err := reg.Build(ProviderCustom, ProviderConfig{}); err == nil {
		t.Error("expected error when custom BaseURL is empty")
	}

	gp, err := reg.Build(ProviderGemini, ProviderConfig{APIKey: "gem-test"})
	if err != nil || !gp.SupportsNativeAudio() || gp.ID() != ProviderGemini {
		t.Fatalf("gemini build failed: %v, %+v", err, gp)
	}
	cp, err := reg.Build(ProviderCustom, ProviderConfig{BaseURL: "http://localhost:11434/v1"})
	if err != nil || cp.SupportsNativeAudio() || cp.ID() != ProviderCustom {
		t.Fatalf("custom build failed: %v, %+v", err, cp)
	}
}

func TestSettingsPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ai_settings.json")

	def, err := LoadSettings(path)
	if err != nil {
		t.Fatalf("LoadSettings missing file: %v", err)
	}
	if def.ActiveProvider != ProviderGemini || def.Providers[ProviderGemini].AudioModel != "gemini-4-neon" {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	def.ActiveProvider = ProviderCustom
	cCfg := def.Providers[ProviderCustom]
	cCfg.BaseURL = "https://openrouter.ai/api/v1"
	cCfg.Model = "openai/gpt-6.2-astra"
	cCfg.APIKey = "sk-or-secret"
	def.Providers[ProviderCustom] = cCfg

	if err := SaveSettings(path, def); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if runtime.GOOS != "windows" {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("settings permissions = %o, want 0600", st.Mode().Perm())
		}
	}

	loaded, err := LoadSettings(path)
	if err != nil {
		t.Fatalf("LoadSettings saved: %v", err)
	}
	if loaded.ActiveProvider != ProviderCustom {
		t.Errorf("ActiveProvider = %q, want %q", loaded.ActiveProvider, ProviderCustom)
	}
	if got := loaded.Providers[ProviderCustom]; got.APIKey != "sk-or-secret" || got.Model != "openai/gpt-6.2-astra" || got.BaseURL != "https://openrouter.ai/api/v1" {
		t.Errorf("loaded custom config = %+v", got)
	}
}

func TestExtractJSON(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"raw", `{"summary":"ok"}`, `{"summary":"ok"}`},
		{"fenced", "```json\n{\"summary\":\"ok\"}\n```", `{"summary":"ok"}`},
		{"prose", "Here is the plan:\n```\n{\"summary\":\"ok\"}\n```\nDone.", `{"summary":"ok"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := string(ExtractJSON(tc.in))
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if _, err := ParsePlan([]byte(got)); err != nil {
				t.Fatalf("ParsePlan failed: %v", err)
			}
		})
	}
}

func TestValidateActionPlan(t *testing.T) {
	s, rig := testShow()

	valid, err := ParsePlan([]byte(plan))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActionPlan(s, rig, valid); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	if len(s.Groups) != 1 || len(s.Timelines) != 0 {
		t.Fatal("ValidateActionPlan mutated original show")
	}

	badDimmer := AIActionPlan{
		Programmer: &ProgrammerAction{
			Looks: []LookAction{{Targets: Targets{FixtureIDs: []int{1}}, Look: &showfile.Look{Dimmer: showfile.F(1.5)}}},
		},
	}
	if err := ValidateActionPlan(s, rig, badDimmer); err == nil || !strings.Contains(err.Error(), "0–1") {
		t.Errorf("expected dimmer bounds error, got: %v", err)
	}

	badEffectFixture := AIActionPlan{
		Timeline: &TimelineAction{
			Name: "BadFX",
			BPM:  128,
			Events: []EventAction{{
				Track: showfile.TrackFX, StartBeat: 0, Beats: 4,
				Effect: &showfile.EffectSpec{
					Type: showfile.EffectDimmerWave, SpeedBeats: 2, PhaseSpread: 1, Size: 1,
					Fixtures: showfile.FixtureSet{FixtureIDs: []int{999}},
				},
			}},
		},
	}
	if err := ValidateActionPlan(s, rig, badEffectFixture); err == nil || !strings.Contains(err.Error(), "999") {
		t.Errorf("expected unknown fixture 999 error in effect.fixtures, got: %v", err)
	}

	badBPM := AIActionPlan{
		Timeline: &TimelineAction{Name: "TooFast", BPM: 450},
	}
	if err := ValidateActionPlan(s, rig, badBPM); err == nil {
		t.Error("expected out-of-range BPM error")
	}
}

func TestSchemasExist(t *testing.T) {
	js := ActionPlanJSONSchema()
	props, ok := js["properties"].(map[string]any)
	if !ok {
		t.Fatal("ActionPlanJSONSchema missing properties")
	}
	for _, k := range []string{"summary", "groups", "presets", "programmer", "timeline"} {
		if _, exists := props[k]; !exists {
			t.Errorf("JSON schema missing property %q", k)
		}
	}

	gs := ActionPlanGenAISchema()
	if gs == nil || len(gs.Properties) != 5 {
		t.Fatalf("unexpected GenAI schema: %+v", gs)
	}
}

func TestOpenAIProviderMock(t *testing.T) {
	var seenAuth, seenBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		seenBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "chatcmpl-1",
			"object": "chat.completion",
			"choices": [{
				"index": 0,
				"message": {
					"role": "assistant",
					"content": "{\"summary\":\"Techno Drop\",\"timeline\":{\"name\":\"Drop\",\"bpm\":128,\"sections\":[{\"name\":\"Drop\",\"startBeat\":0,\"beats\":16}],\"events\":[{\"track\":\"cues\",\"startBeat\":0,\"beats\":16,\"look\":{\"color\":\"#ff0000\",\"dimmer\":1}}]}}"
				},
				"finish_reason": "stop"
			}]
		}`))
	}))
	defer srv.Close()

	p, err := NewOpenAIProvider(ProviderCustom, "Ollama Test", ProviderConfig{
		BaseURL: srv.URL,
		Model:   "llama3.1",
		APIKey:  "test-token",
	})
	if err != nil {
		t.Fatal(err)
	}

	s, rig := testShow()
	plan, err := p.GenerateActionPlan(context.Background(), ActionPlanRequest{
		Mode:         "timeline",
		Prompt:       "Techno",
		StageContext: BuildStageContext(s, rig),
		AudioAnalysis: &audio.Analysis{
			DurationMs: 30000,
			BPM:        128,
			DropsMs:    []int{8000},
		},
	})
	if err != nil {
		t.Fatalf("OpenAIProvider GenerateActionPlan: %v", err)
	}
	if seenAuth != "Bearer test-token" {
		t.Errorf("auth header = %q", seenAuth)
	}
	if !strings.Contains(seenBody, "Estimated BPM: 128.0") || !strings.Contains(seenBody, "Detected drops (ms): [8000]") {
		t.Errorf("prompt did not include audio analysis:\n%s", seenBody)
	}
	if plan.Summary != "Techno Drop" || plan.Timeline == nil || plan.Timeline.BPM != 128 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if err := ValidateActionPlan(s, rig, *plan); err != nil {
		t.Fatalf("returned plan failed validation: %v", err)
	}
}

func TestAnthropicProviderMock(t *testing.T) {
	var seenAPIKey string
	var seenToolChoice bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAPIKey = r.Header.Get("X-Api-Key")
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(raw, &payload)
		if tc, ok := payload["tool_choice"].(map[string]any); ok && tc["name"] == anthropicPlanToolName {
			seenToolChoice = true
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "msg_1",
			"type": "message",
			"role": "assistant",
			"model": "claude-sonnet-5-5",
			"stop_reason": "tool_use",
			"content": [{
				"type": "tool_use",
				"id": "toolu_1",
				"name": "apply_action_plan",
				"input": {
					"summary": "Warm lounge look",
					"programmer": {
						"clear": true,
						"looks": [{"fixtures": {"tag": "spot"}, "look": {"dimmer": 0.7, "cct": 2800}}]
					}
				}
			}],
			"usage": {"input_tokens": 100, "output_tokens": 50}
		}`))
	}))
	defer srv.Close()

	p, err := NewAnthropicProvider(ProviderConfig{
		APIKey:  "ant-key",
		BaseURL: srv.URL,
		Model:   "claude-sonnet-5-5",
	})
	if err != nil {
		t.Fatal(err)
	}

	s, rig := testShow()
	plan, err := p.GenerateActionPlan(context.Background(), ActionPlanRequest{
		Mode:         "live",
		Prompt:       "Warmes Lounge-Licht",
		StageContext: BuildStageContext(s, rig),
	})
	if err != nil {
		t.Fatalf("AnthropicProvider GenerateActionPlan: %v", err)
	}
	if seenAPIKey != "ant-key" || !seenToolChoice {
		t.Errorf("apiKey=%q seenToolChoice=%v", seenAPIKey, seenToolChoice)
	}
	if plan.Summary != "Warm lounge look" || plan.Programmer == nil || len(plan.Programmer.Looks) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if err := ValidateActionPlan(s, rig, *plan); err != nil {
		t.Fatalf("returned plan failed validation: %v", err)
	}
}

func TestMapFixtureWithProviderPreservesImagesAndValidates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		// Base64 gobo image must be stripped from prompt to save tokens.
		if strings.Contains(string(body), "data:image/png;base64,KEEPME") {
			t.Error("prompt leaked base64 image data")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "chatcmpl-map",
			"object": "chat.completion",
			"choices": [{
				"index": 0,
				"message": {
					"role": "assistant",
					"content": "{\"manufacturer\":\"Acme\",\"name\":\"Spot 1\",\"category\":\"Moving Head\",\"panRange\":540,\"tiltRange\":270,\"modes\":[{\"name\":\"2ch\",\"footprint\":2,\"channels\":[{\"name\":\"Color\",\"type\":\"ColorWheel\",\"resolution\":1,\"offset\":0,\"capabilities\":[{\"from\":0,\"to\":127,\"description\":\"Red\",\"wheelMode\":\"solid\",\"color\":\"#ff0000\"},{\"from\":128,\"to\":255,\"description\":\"Scroll CW\",\"wheelMode\":\"scroll_cw\"}]},{\"name\":\"Gobo\",\"type\":\"Gobo\",\"resolution\":1,\"offset\":1,\"capabilities\":[{\"from\":0,\"to\":255,\"description\":\"Star\"}]}]}]}"
				},
				"finish_reason": "stop"
			}]
		}`))
	}))
	defer srv.Close()

	p, err := NewOpenAIProvider(ProviderCustom, "Mock", ProviderConfig{BaseURL: srv.URL, Model: "llama3.1"})
	if err != nil {
		t.Fatal(err)
	}

	input := fixture.FixtureDefinition{
		ID:           "acme/spot-1",
		Manufacturer: "Acme",
		Name:         "Spot 1",
		Source:       fixture.SourceOFL,
		Modes: []fixture.Mode{{
			Name:      "2ch",
			Footprint: 2,
			Channels: []fixture.Channel{
				{Name: "Color", Type: fixture.TypeGeneric, Resolution: fixture.Bit8, Offset: 0},
				{
					Name: "Gobo", Type: fixture.TypeGobo, Resolution: fixture.Bit8, Offset: 1,
					Capabilities: []fixture.Capability{
						{From: 0, To: 255, Description: "Star", Image: "data:image/png;base64,KEEPME"},
					},
				},
			},
		}},
	}

	mapped, err := MapFixtureWithProvider(context.Background(), p, FixtureMapRequest{
		Fixture: input,
		RawOFL:  `{"name":"Spot 1"}`,
		Notes:   "Channel 1 is ColorWheel",
	})
	if err != nil {
		t.Fatalf("MapFixtureWithProvider: %v", err)
	}
	if mapped.ID != "acme/spot-1" || mapped.Source != fixture.SourceOFL {
		t.Errorf("identity/source not preserved: %+v", mapped)
	}
	if mapped.Modes[0].Channels[0].Type != fixture.TypeColorWheel || mapped.Modes[0].Channels[0].Capabilities[0].Color != "#ff0000" {
		t.Errorf("color wheel not mapped: %+v", mapped.Modes[0].Channels[0])
	}
	if mapped.Modes[0].Channels[1].Capabilities[0].Image != "data:image/png;base64,KEEPME" {
		t.Errorf("existing gobo image was lost: %+v", mapped.Modes[0].Channels[1].Capabilities[0])
	}
}
