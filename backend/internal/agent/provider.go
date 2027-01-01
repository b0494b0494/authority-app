package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	ProviderAnthropic = "anthropic"
	ProviderOllama    = "ollama"

	defaultClaudeModel = "claude-opus-5-6"
	defaultLocalModel  = "qwen3:1.7b"
	defaultOllamaURL   = "http://ollama:11434"

	hostedTimeout = 2 * time.Minute
	localTimeout  = 10 * time.Minute // CPU inference is slow
)

// Config says which model answers, and how long one request may take.
type Config struct {
	Model   Model // nil: the assistant is disabled
	Name    string
	Timeout time.Duration
}

// FromEnv picks the model from AGENT_PROVIDER, AGENT_MODEL, OLLAMA_URL and ANTHROPIC_API_KEY.
// Without AGENT_PROVIDER, an API key selects Claude and no key disables the assistant.
func FromEnv(getenv func(string) string) (Config, error) {
	or := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	provider := getenv("AGENT_PROVIDER")
	if provider == "" {
		if getenv("ANTHROPIC_API_KEY") == "" {
			return Config{Timeout: hostedTimeout}, nil
		}
		provider = ProviderAnthropic
	}
	switch provider {
	case ProviderAnthropic:
		name := or("AGENT_MODEL", defaultClaudeModel)
		return Config{Model: NewClaude(name), Name: name, Timeout: hostedTimeout}, nil
	case ProviderOllama:
		name := or("AGENT_MODEL", defaultLocalModel)
		// Ollama forwards "cloud" models to a hosted service, which would defeat running locally.
		if strings.HasSuffix(name, "cloud") {
			return Config{}, errors.New("AGENT_MODEL must be a local model, not a cloud one")
		}
		return Config{Model: NewOllama(or("OLLAMA_URL", defaultOllamaURL), name), Name: name, Timeout: localTimeout}, nil
	default:
		return Config{}, fmt.Errorf("unknown AGENT_PROVIDER %q (use %q or %q)", provider, ProviderAnthropic, ProviderOllama)
	}
}

// Ollama talks to a local Ollama server through its Anthropic-compatible API.
type Ollama struct {
	client anthropic.Client
	model  anthropic.Model
}

func NewOllama(url, model string) *Ollama {
	return &Ollama{
		client: anthropic.NewClient(
			// Keeps the user's Anthropic credentials from being sent to the local server.
			option.WithoutEnvironmentDefaults(),
			option.WithBaseURL(url),
			option.WithAPIKey("ollama"), // required by the SDK, ignored by Ollama
			option.WithMaxRetries(0),    // a retry would repeat minutes of CPU work
		),
		model: anthropic.Model(model),
	}
}

func (o *Ollama) Next(ctx context.Context, messages []anthropic.BetaMessageParam) (*anthropic.BetaMessage, error) {
	// Only what Ollama supports: no fallbacks, effort or prompt caching.
	return o.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     o.model,
		MaxTokens: 2000,
		// Tool choice should be as repeatable as a small model allows.
		Temperature: anthropic.Float(0),
		System:      []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Tools:       toolParams(),
		Messages:    messages,
	})
}
