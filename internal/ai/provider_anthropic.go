package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

const anthropicPlanToolName = "apply_action_plan"

// AnthropicProvider uses the official github.com/anthropics/anthropic-sdk-go
// with a forced tool schema so responses are guaranteed valid JSON plans.
type AnthropicProvider struct {
	cfg    ProviderConfig
	client anthropic.Client
}

// NewAnthropicProvider constructs an AnthropicProvider from cfg.
func NewAnthropicProvider(cfg ProviderConfig) (AIProvider, error) {
	apiKey := strings.TrimSpace(cfg.APIKey)
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if apiKey == "" && baseURL == "" {
		return nil, errors.New("Anthropic API key is required")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = "claude-sonnet-5-5"
	}
	cfg.APIKey = apiKey
	cfg.BaseURL = strings.TrimRight(baseURL, "/")

	opts := []option.RequestOption{
		option.WithoutEnvironmentDefaults(),
	}
	if cfg.APIKey != "" {
		opts = append(opts, option.WithAPIKey(cfg.APIKey))
	}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}

	return &AnthropicProvider{
		cfg:    cfg,
		client: anthropic.NewClient(opts...),
	}, nil
}

func (p *AnthropicProvider) ID() string                { return ProviderAnthropic }
func (p *AnthropicProvider) Name() string              { return "Anthropic Claude" }
func (p *AnthropicProvider) SupportsNativeAudio() bool { return false }

func (p *AnthropicProvider) TestConnection(ctx context.Context) error {
	_, err := p.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(p.cfg.Model),
		MaxTokens: 16,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock("Reply OK")),
		},
	})
	if err != nil {
		return fmt.Errorf("Anthropic connection test (%s): %w", p.cfg.Model, err)
	}
	return nil
}

func (p *AnthropicProvider) GenerateActionPlan(ctx context.Context, req ActionPlanRequest) (*AIActionPlan, error) {
	schema := ActionPlanJSONSchema()
	toolSchema := anthropic.ToolInputSchemaParam{
		Properties: schema["properties"],
		Required:   []string{"summary"},
		ExtraFields: map[string]any{
			"additionalProperties": false,
		},
	}

	tool := anthropic.ToolUnionParamOfTool(toolSchema, anthropicPlanToolName)
	if tool.OfTool != nil {
		tool.OfTool.Description = anthropic.String("Apply a structured LumenOS lighting action plan to the show.")
	}

	msg, err := p.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:      anthropic.Model(p.cfg.Model),
		MaxTokens:  4096,
		System:     []anthropic.TextBlockParam{{Text: SystemPrompt(req.Mode)}},
		Tools:      []anthropic.ToolUnionParam{tool},
		ToolChoice: anthropic.ToolChoiceParamOfTool(anthropicPlanToolName),
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(BuildUserPrompt(req))),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("Anthropic generate (%s): %w", p.cfg.Model, err)
	}

	var fallbackText string
	for _, block := range msg.Content {
		switch block.Type {
		case "tool_use":
			tu := block.AsToolUse()
			if tu.Name == anthropicPlanToolName && len(tu.Input) > 0 {
				plan, err := ParsePlan(tu.Input)
				if err != nil {
					return nil, fmt.Errorf("Anthropic tool input: %w", err)
				}
				return &plan, nil
			}
		case "text":
			fallbackText += block.AsText().Text
		}
	}

	if strings.TrimSpace(fallbackText) != "" {
		plan, err := ParsePlan(ExtractJSON(fallbackText))
		if err != nil {
			return nil, fmt.Errorf("Anthropic response: %w", err)
		}
		return &plan, nil
	}

	return nil, errors.New("Anthropic returned no action plan tool call")
}

func (p *AnthropicProvider) GenerateJSON(ctx context.Context, systemPrompt, userPrompt string) ([]byte, error) {
	msg, err := p.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(p.cfg.Model),
		MaxTokens: 8192,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(userPrompt)),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("Anthropic generate (%s): %w", p.cfg.Model, err)
	}
	var out strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			out.WriteString(block.AsText().Text)
		}
	}
	raw := strings.TrimSpace(out.String())
	if raw == "" {
		return nil, errors.New("Anthropic returned an empty response")
	}
	return ExtractJSON(raw), nil
}
