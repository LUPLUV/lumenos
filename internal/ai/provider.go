package ai

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"lumenos/internal/audio"
)

// ActionPlanRequest contains everything a provider needs to generate an AIActionPlan.
type ActionPlanRequest struct {
	Prompt        string
	StageContext  StageContextJSON
	AudioAnalysis *audio.Analysis
	AudioData     []byte
	AudioMIME     string
	AudioName     string
	// Mode is "live" (programmer / looks) or "timeline" (song-to-show choreography).
	Mode string
}

// AIProvider generates structured lighting action plans from natural language
// and optional audio context.
type AIProvider interface {
	ID() string
	Name() string
	SupportsNativeAudio() bool
	GenerateActionPlan(ctx context.Context, req ActionPlanRequest) (*AIActionPlan, error)
	GenerateJSON(ctx context.Context, systemPrompt, userPrompt string) ([]byte, error)
	TestConnection(ctx context.Context) error
}

// ProviderMeta describes a registered provider for UI configuration and validation.
type ProviderMeta struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	SupportsNativeAudio bool     `json:"supportsNativeAudio"`
	DefaultModel        string   `json:"defaultModel"`
	DefaultAudioModel   string   `json:"defaultAudioModel,omitempty"`
	SuggestedModels     []string `json:"suggestedModels"`
	NeedsBaseURL        bool     `json:"needsBaseUrl"`
	NeedsAPIKey         bool     `json:"needsApiKey"`
}

// ProviderFactory constructs a configured AIProvider instance.
type ProviderFactory func(cfg ProviderConfig) (AIProvider, error)

type registryEntry struct {
	meta    ProviderMeta
	factory ProviderFactory
}

// Registry maps provider IDs to metadata and constructors.
type Registry struct {
	mu      sync.RWMutex
	order   []string
	entries map[string]registryEntry
}

// NewRegistry returns an empty provider registry.
func NewRegistry() *Registry {
	return &Registry{
		entries: map[string]registryEntry{},
	}
}

// NewDefaultRegistry returns a registry pre-populated with Gemini, OpenAI,
// Anthropic, and Custom (OpenAI-compatible / OpenRouter / Ollama).
func NewDefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register(ProviderMeta{
		ID:                  ProviderGemini,
		Name:                "Google Gemini",
		SupportsNativeAudio: true,
		DefaultModel:        "gemini-3.8-flash",
		DefaultAudioModel:   "gemini-4-neon",
		SuggestedModels:     []string{"gemini-3.8-flash", "gemini-4-argon", "gemini-4-hydrogen", "gemini-4-neon"},
		NeedsBaseURL:        false,
		NeedsAPIKey:         true,
	}, NewGeminiProvider)

	r.Register(ProviderMeta{
		ID:                  ProviderOpenAI,
		Name:                "OpenAI (ChatGPT)",
		SupportsNativeAudio: false,
		DefaultModel:        "gpt-6.2-astra",
		SuggestedModels:     []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-terra", "gpt-6-luna"},
		NeedsBaseURL:        true,
		NeedsAPIKey:         true,
	}, func(cfg ProviderConfig) (AIProvider, error) {
		return NewOpenAIProvider(ProviderOpenAI, "OpenAI (ChatGPT)", cfg)
	})

	r.Register(ProviderMeta{
		ID:                  ProviderAnthropic,
		Name:                "Anthropic Claude",
		SupportsNativeAudio: false,
		DefaultModel:        "claude-sonnet-5-5",
		SuggestedModels:     []string{"claude-fable-5-2", "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"},
		NeedsBaseURL:        false,
		NeedsAPIKey:         true,
	}, NewAnthropicProvider)

	r.Register(ProviderMeta{
		ID:                  ProviderCustom,
		Name:                "Custom / Ollama / OpenRouter",
		SupportsNativeAudio: false,
		DefaultModel:        "llama3.1",
		SuggestedModels:     []string{"llama3.1", "qwen2.5:14b", "openai/gpt-6.2-astra", "anthropic/claude-sonnet-5-5"},
		NeedsBaseURL:        true,
		NeedsAPIKey:         false,
	}, func(cfg ProviderConfig) (AIProvider, error) {
		return NewOpenAIProvider(ProviderCustom, "Custom / Ollama / OpenRouter", cfg)
	})

	return r
}

// Register adds or updates a provider in the registry.
func (r *Registry) Register(meta ProviderMeta, factory ProviderFactory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.entries[meta.ID]; !exists {
		r.order = append(r.order, meta.ID)
	}
	r.entries[meta.ID] = registryEntry{meta: meta, factory: factory}
}

// ListMeta returns metadata for all registered providers in registration order.
func (r *Registry) ListMeta() []ProviderMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProviderMeta, 0, len(r.order))
	for _, id := range r.order {
		e := r.entries[id]
		m := e.meta
		m.SuggestedModels = slices.Clone(e.meta.SuggestedModels)
		out = append(out, m)
	}
	return out
}

// Meta returns metadata for id if registered.
func (r *Registry) Meta(id string) (ProviderMeta, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.entries[id]
	return e.meta, ok
}

// Build creates a configured AIProvider instance for id.
func (r *Registry) Build(id string, cfg ProviderConfig) (AIProvider, error) {
	r.mu.RLock()
	entry, ok := r.entries[id]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown AI provider %q", id)
	}
	if cfg.Model == "" {
		cfg.Model = entry.meta.DefaultModel
	}
	if cfg.AudioModel == "" {
		cfg.AudioModel = entry.meta.DefaultAudioModel
	}
	return entry.factory(cfg)
}
