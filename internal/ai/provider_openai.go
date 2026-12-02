package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/shared"
)

// OpenAIProvider supports OpenAI models (gpt-6.2-astra, gpt-6.2-sol, …) as well as
// OpenAI-compatible endpoints (OpenRouter, Ollama, vLLM, LM Studio) via BaseURL.
type OpenAIProvider struct {
	id     string
	name   string
	cfg    ProviderConfig
	client openai.Client
}

// NewOpenAIProvider constructs an OpenAIProvider.
func NewOpenAIProvider(id, name string, cfg ProviderConfig) (AIProvider, error) {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	apiKey := strings.TrimSpace(cfg.APIKey)

	if id == ProviderCustom && baseURL == "" {
		return nil, errors.New("custom endpoint Base URL is required (e.g. http://localhost:11434/v1)")
	}
	if id != ProviderCustom && apiKey == "" && baseURL == "" {
		return nil, errors.New("OpenAI API key is required")
	}
	if apiKey == "" {
		// Local servers like Ollama do not validate the bearer token, but the SDK
		// expects a non-empty key option when overriding environment defaults.
		apiKey = "ollama"
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		if id == ProviderCustom {
			model = "llama3.1"
		} else {
			model = "gpt-6.2-astra"
		}
	}
	cfg.APIKey = apiKey
	cfg.Model = model
	cfg.BaseURL = strings.TrimRight(baseURL, "/")

	opts := []option.RequestOption{
		option.WithAPIKey(cfg.APIKey),
	}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}

	return &OpenAIProvider{
		id:     id,
		name:   name,
		cfg:    cfg,
		client: openai.NewClient(opts...),
	}, nil
}

func (p *OpenAIProvider) ID() string                { return p.id }
func (p *OpenAIProvider) Name() string              { return p.name }
func (p *OpenAIProvider) SupportsNativeAudio() bool { return false }

func (p *OpenAIProvider) TestConnection(ctx context.Context) error {
	if _, err := p.client.Models.List(ctx); err != nil {
		// Some OpenAI-compatible relays omit /models; try a tiny completion fallback.
		_, chatErr := p.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model: openai.ChatModel(p.cfg.Model),
			Messages: []openai.ChatCompletionMessageParamUnion{
				openai.UserMessage("Reply OK"),
			},
			MaxTokens: openai.Int(8),
		})
		if chatErr != nil {
			return fmt.Errorf("%s connection test: %w", p.name, err)
		}
	}
	return nil
}

func (p *OpenAIProvider) GenerateActionPlan(ctx context.Context, req ActionPlanRequest) (*AIActionPlan, error) {
	messages := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(SystemPrompt(req.Mode)),
		openai.UserMessage(BuildUserPrompt(req)),
	}

	params := openai.ChatCompletionNewParams{
		Model:    openai.ChatModel(p.cfg.Model),
		Messages: messages,
	}

	useStrictSchema := p.id == ProviderOpenAI && p.cfg.BaseURL == ""
	if useStrictSchema {
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:        "lumenos_action_plan",
					Description: openai.String("Structured lighting console action plan"),
					Schema:      ActionPlanJSONSchema(),
					Strict:      openai.Bool(false),
				},
			},
		}
	} else {
		jsonObj := shared.NewResponseFormatJSONObjectParam()
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONObject: &jsonObj,
		}
	}

	resp, err := p.client.Chat.Completions.New(ctx, params)
	if err != nil && !useStrictSchema {
		// Some third-party OpenAI-compatible servers reject response_format altogether.
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{}
		resp, err = p.client.Chat.Completions.New(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("%s generate (%s): %w", p.name, p.cfg.Model, err)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("%s returned no choices", p.name)
	}
	raw := strings.TrimSpace(resp.Choices[0].Message.Content)
	if raw == "" {
		return nil, fmt.Errorf("%s returned empty content", p.name)
	}

	plan, err := ParsePlan(ExtractJSON(raw))
	if err != nil {
		return nil, fmt.Errorf("%s response: %w", p.name, err)
	}
	return &plan, nil
}

func (p *OpenAIProvider) GenerateJSON(ctx context.Context, systemPrompt, userPrompt string) ([]byte, error) {
	jsonObj := shared.NewResponseFormatJSONObjectParam()
	params := openai.ChatCompletionNewParams{
		Model: openai.ChatModel(p.cfg.Model),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(systemPrompt),
			openai.UserMessage(userPrompt),
		},
		ResponseFormat: openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONObject: &jsonObj,
		},
	}
	resp, err := p.client.Chat.Completions.New(ctx, params)
	if err != nil && p.id == ProviderCustom {
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{}
		resp, err = p.client.Chat.Completions.New(ctx, params)
	}
	if err != nil {
		return nil, fmt.Errorf("%s generate (%s): %w", p.name, p.cfg.Model, err)
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("%s returned no choices", p.name)
	}
	raw := strings.TrimSpace(resp.Choices[0].Message.Content)
	if raw == "" {
		return nil, fmt.Errorf("%s returned empty content", p.name)
	}
	return ExtractJSON(raw), nil
}
