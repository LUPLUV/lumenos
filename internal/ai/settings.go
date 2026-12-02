package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Provider IDs supported out of the box.
const (
	ProviderGemini    = "gemini"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
	ProviderCustom    = "custom"
)

// ProviderConfig holds credentials and model selection for one AI provider.
type ProviderConfig struct {
	APIKey     string `json:"apiKey"`
	Model      string `json:"model"`
	AudioModel string `json:"audioModel,omitempty"`
	BaseURL    string `json:"baseUrl,omitempty"`
}

// Settings stores the active provider and per-provider configurations.
// It lives in the local app data directory rather than inside .lshow files
// so show files never contain API keys and can be shared safely.
type Settings struct {
	ActiveProvider string                    `json:"activeProvider"`
	Providers      map[string]ProviderConfig `json:"providers"`
}

// DefaultSettings returns default provider settings with recommended models.
func DefaultSettings() Settings {
	return Settings{
		ActiveProvider: ProviderGemini,
		Providers: map[string]ProviderConfig{
			ProviderGemini: {
				Model:      "gemini-3.8-flash",
				AudioModel: "gemini-4-neon",
			},
			ProviderOpenAI: {
				Model: "gpt-6.2-astra",
			},
			ProviderAnthropic: {
				Model: "claude-sonnet-5-5",
			},
			ProviderCustom: {
				Model:   "llama3.1",
				BaseURL: "http://localhost:11434/v1",
			},
		},
	}
}

// Normalise fills missing defaults without overwriting user values.
func (s Settings) Normalise() Settings {
	def := DefaultSettings()
	if s.Providers == nil {
		s.Providers = map[string]ProviderConfig{}
	}
	if strings.TrimSpace(s.ActiveProvider) == "" {
		s.ActiveProvider = def.ActiveProvider
	}
	out := Settings{
		ActiveProvider: strings.TrimSpace(s.ActiveProvider),
		Providers:      make(map[string]ProviderConfig, len(def.Providers)+len(s.Providers)),
	}
	for id, dcfg := range def.Providers {
		cfg := s.Providers[id]
		if strings.TrimSpace(cfg.Model) == "" {
			cfg.Model = dcfg.Model
		}
		if strings.TrimSpace(cfg.AudioModel) == "" && dcfg.AudioModel != "" {
			cfg.AudioModel = dcfg.AudioModel
		}
		if strings.TrimSpace(cfg.BaseURL) == "" && dcfg.BaseURL != "" {
			cfg.BaseURL = dcfg.BaseURL
		}
		out.Providers[id] = cfg
	}
	for id, cfg := range s.Providers {
		if _, exists := out.Providers[id]; !exists {
			out.Providers[id] = cfg
		}
	}
	if _, ok := out.Providers[out.ActiveProvider]; !ok {
		out.ActiveProvider = def.ActiveProvider
	}
	return out
}

// ActiveConfig returns the config for ActiveProvider.
func (s Settings) ActiveConfig() (string, ProviderConfig) {
	norm := s.Normalise()
	return norm.ActiveProvider, norm.Providers[norm.ActiveProvider]
}

// LoadSettings reads AI settings from path, returning DefaultSettings() if the
// file does not exist yet.
func LoadSettings(path string) (Settings, error) {
	if strings.TrimSpace(path) == "" {
		return DefaultSettings(), nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultSettings(), nil
	}
	if err != nil {
		return DefaultSettings(), fmt.Errorf("read ai settings: %w", err)
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		return DefaultSettings(), fmt.Errorf("parse ai settings: %w", err)
	}
	return s.Normalise(), nil
}

// SaveSettings writes AI settings atomically to path with owner-only permissions (0600).
func SaveSettings(path string, s Settings) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("ai settings path is empty")
	}
	norm := s.Normalise()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal ai settings: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".ai_settings_*.tmp")
	if err != nil {
		return fmt.Errorf("create temp settings file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp settings file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp settings file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp settings file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("save ai settings: %w", err)
	}
	cleanup = false
	return nil
}
