package gemini

import (
	"cmp"
	"context"
	"time"

	"google.golang.org/genai"

	"github.com/theopenlane/llmx"
)

const (
	// defaultModel is the Gemini model used when none is configured
	defaultModel = "gemini-3.1-pro-preview"
	// defaultMaxOutputTokens caps one response
	defaultMaxOutputTokens = int32(65536)
	// defaultMaxInlineBytes is the largest document sent inline on Vertex AI, the request size limit
	defaultMaxInlineBytes = 20 << 20
	// defaultFilePollInterval is how often an uploaded file's processing state is checked
	defaultFilePollInterval = time.Second
)

// Backend names the API the Gemini client talks to
type Backend string

const (
	// BackendGemini is the Gemini Developer API, authenticated with an api key
	BackendGemini Backend = "gemini"
	// BackendVertex is Vertex AI, authenticated with Google Cloud credentials
	BackendVertex Backend = "vertex"
)

// GenAI maps the backend name to the genai client backend, defaulting to the Gemini Developer API
func (b Backend) GenAI() genai.Backend {
	if b == BackendVertex {
		return genai.BackendVertexAI
	}

	return genai.BackendGeminiAPI
}

// Config configures the Gemini provider
type Config struct {
	// Backend selects the API the client talks to: gemini for the Gemini Developer API or vertex for Vertex AI
	Backend Backend `json:"backend" koanf:"backend" jsonschema:"description=Gemini backend to use: gemini for the Gemini Developer API or vertex for Vertex AI,enum=gemini,enum=vertex,default=gemini"`
	// APIKey authenticates with the Gemini Developer API, on Vertex AI it enables express mode
	APIKey string `json:"apikey" koanf:"apikey" jsonschema:"description=Gemini API key" sensitive:"true"`
	// Project is the Google Cloud project, required for the Vertex AI backend
	Project string `json:"project" koanf:"project" jsonschema:"description=Google Cloud project for the Vertex AI backend"`
	// Location is the Google Cloud region, required for the Vertex AI backend
	Location string `json:"location" koanf:"location" jsonschema:"description=Google Cloud region for the Vertex AI backend, for example us-central1"`
	// Model is the Gemini model generations run against, WithModel overrides it
	Model string `json:"model" koanf:"model" jsonschema:"description=Gemini model,default=gemini-3.1-pro-preview" default:"gemini-3.1-pro-preview"`
}

// Provisioned reports whether the config has the minimum required fields to make Gemini calls
func (c Config) Provisioned() bool {
	if c.Backend == BackendVertex {
		return c.Project != "" && c.Location != ""
	}

	return c.APIKey != ""
}

// Provider runs llmx generations against Gemini
type Provider struct {
	client            *genai.Client
	backend           genai.Backend
	model             string
	temperature       *float32
	maxOutputTokens   int32
	thinkingBudget    *int32
	thinkingLevel     llmx.ThinkingLevel
	systemInstruction *genai.Content
	maxInlineBytes    int64
	filePollInterval  time.Duration
}

// Option configures a Provider
type Option func(*Provider)

// WithModel sets the Gemini model used for content generation over the config's, an empty model keeps the config's
func WithModel(model string) Option {
	return func(p *Provider) {
		if model != "" {
			p.model = model
		}
	}
}

// WithSystemInstruction sets the system prompt applied to every generation and cache, none when empty
func WithSystemInstruction(instruction string) Option {
	return func(p *Provider) {
		if instruction != "" {
			p.systemInstruction = genai.NewContentFromText(instruction, "")
		}
	}
}

// WithTemperature sets the sampling temperature, the model's default when unset
func WithTemperature(temperature float32) Option {
	return func(p *Provider) {
		p.temperature = &temperature
	}
}

// WithMaxOutputTokens sets the token cap for one response, defaulting to 65536
func WithMaxOutputTokens(maxOutputTokens int32) Option {
	return func(p *Provider) {
		p.maxOutputTokens = maxOutputTokens
	}
}

// WithThinkingBudget sets the thinking token budget, 0 turns thinking off and -1 lets the model decide, replacing any thinking level
func WithThinkingBudget(budget int32) Option {
	return func(p *Provider) {
		p.thinkingBudget = &budget
		p.thinkingLevel = ""
	}
}

// WithThinkingLevel sets the thinking level, for models that take a level instead of a budget, replacing any thinking budget
func WithThinkingLevel(level llmx.ThinkingLevel) Option {
	return func(p *Provider) {
		p.thinkingLevel = level
		p.thinkingBudget = nil
	}
}

// New creates a Gemini provider from the supplied configuration
func New(ctx context.Context, config Config, opts ...Option) (*Provider, error) {
	if !config.Provisioned() {
		return nil, ErrConfigInvalid
	}

	provider := &Provider{
		backend:          config.Backend.GenAI(),
		model:            cmp.Or(config.Model, defaultModel),
		maxOutputTokens:  defaultMaxOutputTokens,
		maxInlineBytes:   defaultMaxInlineBytes,
		filePollInterval: defaultFilePollInterval,
	}

	for _, opt := range opts {
		opt(provider)
	}

	if err := provider.thinkingLevel.Validate(); err != nil {
		return nil, err
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:   config.APIKey,
		Backend:  provider.backend,
		Project:  config.Project,
		Location: config.Location,
	})
	if err != nil {
		return nil, err
	}

	provider.client = client

	return provider, nil
}

// Model is the model generations run against
func (p *Provider) Model() string { return p.model }
