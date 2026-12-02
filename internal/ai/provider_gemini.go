package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/genai"
)

// GeminiProvider uses the official google.golang.org/genai SDK with
// structured JSON output and optional native multimodal audio upload.
type GeminiProvider struct {
	cfg ProviderConfig
}

// NewGeminiProvider constructs a GeminiProvider from cfg.
func NewGeminiProvider(cfg ProviderConfig) (AIProvider, error) {
	if strings.TrimSpace(cfg.APIKey) == "" && strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("gemini API key is required")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = "gemini-3.8-flash"
	}
	if strings.TrimSpace(cfg.AudioModel) == "" {
		cfg.AudioModel = "gemini-4-neon"
	}
	return &GeminiProvider{cfg: cfg}, nil
}

func (p *GeminiProvider) ID() string                { return ProviderGemini }
func (p *GeminiProvider) Name() string              { return "Google Gemini" }
func (p *GeminiProvider) SupportsNativeAudio() bool { return true }

func (p *GeminiProvider) newClient(ctx context.Context) (*genai.Client, error) {
	cc := &genai.ClientConfig{
		APIKey:  strings.TrimSpace(p.cfg.APIKey),
		Backend: genai.BackendGeminiAPI,
	}
	if strings.TrimSpace(p.cfg.BaseURL) != "" {
		cc.HTTPOptions.BaseURL = strings.TrimSpace(p.cfg.BaseURL)
	}
	return genai.NewClient(ctx, cc)
}

func (p *GeminiProvider) TestConnection(ctx context.Context) error {
	client, err := p.newClient(ctx)
	if err != nil {
		return fmt.Errorf("gemini client: %w", err)
	}
	model := strings.TrimSpace(p.cfg.Model)
	if model == "" {
		model = "gemini-3.8-flash"
	}
	if _, err := client.Models.Get(ctx, model, nil); err != nil {
		return fmt.Errorf("gemini connection test (%s): %w", model, err)
	}
	return nil
}

func (p *GeminiProvider) GenerateActionPlan(ctx context.Context, req ActionPlanRequest) (*AIActionPlan, error) {
	client, err := p.newClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("gemini client: %w", err)
	}

	model := strings.TrimSpace(p.cfg.Model)
	if len(req.AudioData) > 0 && strings.TrimSpace(p.cfg.AudioModel) != "" {
		model = strings.TrimSpace(p.cfg.AudioModel)
	}

	parts := make([]*genai.Part, 0, 2)
	if len(req.AudioData) > 0 {
		mimeType := strings.TrimSpace(req.AudioMIME)
		if mimeType == "" {
			mimeType = "audio/mpeg"
		}
		parts = append(parts, genai.NewPartFromBytes(req.AudioData, mimeType))
	}
	parts = append(parts, genai.NewPartFromText(BuildUserPrompt(req)))

	contents := []*genai.Content{
		genai.NewContentFromParts(parts, genai.RoleUser),
	}
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromParts(
			[]*genai.Part{genai.NewPartFromText(SystemPrompt(req.Mode))},
			genai.RoleUser,
		),
		ResponseMIMEType: "application/json",
		ResponseSchema:   ActionPlanGenAISchema(),
	}

	resp, err := client.Models.GenerateContent(ctx, model, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini generate (%s): %w", model, err)
	}
	raw := strings.TrimSpace(resp.Text())
	if raw == "" {
		return nil, errors.New("gemini returned an empty response")
	}

	plan, err := ParsePlan(ExtractJSON(raw))
	if err != nil {
		return nil, fmt.Errorf("gemini response: %w", err)
	}
	return &plan, nil
}

func (p *GeminiProvider) GenerateJSON(ctx context.Context, systemPrompt, userPrompt string) ([]byte, error) {
	client, err := p.newClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("gemini client: %w", err)
	}
	model := strings.TrimSpace(p.cfg.Model)
	if model == "" {
		model = "gemini-3.8-flash"
	}
	contents := []*genai.Content{
		genai.NewContentFromParts([]*genai.Part{genai.NewPartFromText(userPrompt)}, genai.RoleUser),
	}
	cfg := &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromParts(
			[]*genai.Part{genai.NewPartFromText(systemPrompt)},
			genai.RoleUser,
		),
		ResponseMIMEType: "application/json",
	}
	resp, err := client.Models.GenerateContent(ctx, model, contents, cfg)
	if err != nil {
		return nil, fmt.Errorf("gemini generate (%s): %w", model, err)
	}
	raw := strings.TrimSpace(resp.Text())
	if raw == "" {
		return nil, errors.New("gemini returned an empty response")
	}
	return ExtractJSON(raw), nil
}
