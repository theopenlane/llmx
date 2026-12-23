package cloudflare

import (
	"cmp"

	cf "github.com/cloudflare/cloudflare-go/v7"
	"github.com/cloudflare/cloudflare-go/v7/option"
)

const (
	// defaultModel is the Workers AI model used when none is configured
	defaultModel = "@cf/google/gemma-4-26b-a4b-it"
	// defaultMaxOutputTokens caps one response
	defaultMaxOutputTokens = int32(4096)
	// defaultTemperature is the sampling temperature when none is configured, low to keep output close to the input
	defaultTemperature = float32(0.1)
)

// Credentials are the Cloudflare account and api token every Cloudflare client in llmx calls with
type Credentials struct {
	// AccountID is the Cloudflare account the calls run under
	AccountID string `json:"accountid" koanf:"accountid" jsonschema:"description=Cloudflare account ID"`
	// APIKey is a Cloudflare api token with access to the product being called
	APIKey string `json:"apikey" koanf:"apikey" jsonschema:"description=Cloudflare API token" sensitive:"true"`
	// BaseURL overrides the Cloudflare api endpoint, the public api when empty
	BaseURL string `json:"baseurl" koanf:"baseurl" jsonschema:"description=Cloudflare API endpoint override"`
}

// Provisioned reports whether the account id and api key are set
func (c Credentials) Provisioned() bool {
	return c.AccountID != "" && c.APIKey != ""
}

// Config configures the Cloudflare provider
type Config struct {
	Credentials `koanf:",squash"`
	// Model is the Workers AI model generations run against, WithModel overrides it
	Model string `json:"model" koanf:"model" jsonschema:"description=Workers AI model,default=@cf/google/gemma-4-26b-a4b-it" default:"@cf/google/gemma-4-26b-a4b-it"`
}

// ClientOptions are the Cloudflare sdk options for the token and endpoint, with sdk retries off
func (c Credentials) ClientOptions() []option.RequestOption {
	// retries are left to the caller through Classify, matching the other providers
	opts := []option.RequestOption{option.WithAPIToken(c.APIKey), option.WithMaxRetries(0)}

	if c.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(c.BaseURL))
	}

	return opts
}

// Provider runs llmx generations against Workers AI
type Provider struct {
	client            *cf.Client
	accountID         string
	model             string
	systemInstruction string
	temperature       float32
	maxOutputTokens   int32
	clientOptions     []option.RequestOption
}

// Option configures a Provider
type Option func(*Provider)

// WithModel sets the Workers AI model used for content generation over the config's, an empty model keeps the config's
func WithModel(model string) Option {
	return func(p *Provider) {
		if model != "" {
			p.model = model
		}
	}
}

// WithSystemInstruction sets the system prompt applied to every generation, none when empty
func WithSystemInstruction(instruction string) Option {
	return func(p *Provider) {
		p.systemInstruction = instruction
	}
}

// WithTemperature sets the sampling temperature, defaulting to 0.1
func WithTemperature(temperature float32) Option {
	return func(p *Provider) {
		p.temperature = temperature
	}
}

// WithMaxOutputTokens sets the token cap for one response, defaulting to 4096
func WithMaxOutputTokens(maxOutputTokens int32) Option {
	return func(p *Provider) {
		p.maxOutputTokens = maxOutputTokens
	}
}

// WithClientOptions passes request options to the underlying Cloudflare sdk client, such as an http client
func WithClientOptions(opts ...option.RequestOption) Option {
	return func(p *Provider) {
		p.clientOptions = append(p.clientOptions, opts...)
	}
}

// New creates a Workers AI provider from the supplied configuration
func New(config Config, opts ...Option) (*Provider, error) {
	if !config.Provisioned() {
		return nil, ErrConfigInvalid
	}

	provider := &Provider{
		accountID:       config.AccountID,
		model:           cmp.Or(config.Model, defaultModel),
		temperature:     defaultTemperature,
		maxOutputTokens: defaultMaxOutputTokens,
	}

	for _, opt := range opts {
		opt(provider)
	}

	provider.client = cf.NewClient(append(config.ClientOptions(), provider.clientOptions...)...)

	return provider, nil
}

// Model is the model generations run against
func (p *Provider) Model() string { return p.model }

// completionsPath is the OpenAI compatible chat completions path for the account
func (p *Provider) completionsPath() string {
	return "accounts/" + p.accountID + "/ai/v1/chat/completions"
}
