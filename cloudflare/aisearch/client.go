package aisearch

import (
	"context"
	"fmt"

	cf "github.com/cloudflare/cloudflare-go/v7"
	"github.com/cloudflare/cloudflare-go/v7/ai_search"
	"github.com/cloudflare/cloudflare-go/v7/option"
	"github.com/samber/lo"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/cloudflare"
)

const (
	// defaultNamespace holds every instance created before namespaces existed
	defaultNamespace = "default"
	// titleKey is the metadata key AI Search stores a crawled page's title under
	titleKey = "title"
)

// Config configures the AI Search retriever
type Config struct {
	// AccountID is the Cloudflare account the instance is in
	AccountID string `json:"accountid" koanf:"accountid" jsonschema:"description=Cloudflare account ID"`
	// APIKey is a Cloudflare api token with AI Search read access
	APIKey string `json:"apikey" koanf:"apikey" jsonschema:"description=Cloudflare API token with AI Search read access" sensitive:"true"`
	// BaseURL overrides the Cloudflare api endpoint, the public api when empty
	BaseURL string `json:"baseurl" koanf:"baseurl" jsonschema:"description=Cloudflare API endpoint override"`
	// Namespace is the AI Search namespace the instance is in, default when empty
	Namespace string `json:"namespace" koanf:"namespace" jsonschema:"description=AI Search namespace, default when empty"`
	// Instance is the AI Search instance to search
	Instance string `json:"instance" koanf:"instance" jsonschema:"description=AI Search instance name"`
}

// Provisioned reports whether the config has the minimum required fields to search
func (c Config) Provisioned() bool {
	return c.AccountID != "" && c.APIKey != "" && c.Instance != ""
}

// Client retrieves passages from one AI Search instance
type Client struct {
	api           *ai_search.NamespaceInstanceService
	accountID     string
	namespace     string
	instance      string
	cleanup       *Cleanup
	clientOptions []option.RequestOption
}

// ensure the client satisfies the llmx retriever seam
var _ llmx.Retriever = (*Client)(nil)

// Option configures a Client
type Option func(*Client)

// WithClientOptions passes request options to the underlying Cloudflare sdk client, such as an http client or a header
func WithClientOptions(opts ...option.RequestOption) Option {
	return func(c *Client) {
		c.clientOptions = append(c.clientOptions, opts...)
	}
}

// New builds a client for the configured instance
func New(config Config, opts ...Option) (*Client, error) {
	if !config.Provisioned() {
		return nil, ErrConfigInvalid
	}

	client := &Client{
		accountID: config.AccountID,
		namespace: lo.CoalesceOrEmpty(config.Namespace, defaultNamespace),
		instance:  config.Instance,
	}

	for _, opt := range opts {
		opt(client)
	}

	sdkConfig := cloudflare.Config{AccountID: config.AccountID, APIKey: config.APIKey, BaseURL: config.BaseURL}
	client.api = cf.NewClient(append(sdkConfig.ClientOptions(), client.clientOptions...)...).AISearch.Namespaces.Instances

	return client, nil
}

// Retrieve returns the instance's passages that best match the query
func (c *Client) Retrieve(ctx context.Context, req llmx.RetrieveRequest) ([]llmx.Passage, error) {
	resp, err := c.api.Search(ctx, c.namespace, c.instance, c.searchParams(req))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRetrieveFailed, err)
	}

	return c.passages(resp), nil
}

// searchParams builds the search request for one query
func (c *Client) searchParams(req llmx.RetrieveRequest) ai_search.NamespaceInstanceSearchParams {
	params := ai_search.NamespaceInstanceSearchParams{AccountID: cf.F(c.accountID), Query: cf.F(req.Query)}

	if req.TopK > 0 {
		params.AISearchOptions = cf.F(ai_search.NamespaceInstanceSearchParamsAISearchOptions{
			Retrieval: cf.F(ai_search.NamespaceInstanceSearchParamsAISearchOptionsRetrieval{MaxNumResults: cf.F(int64(req.TopK))}),
		})
	}

	return params
}

// passages converts the returned chunks, cleaned when cleanup is set, skipping any without text
func (c *Client) passages(resp *ai_search.NamespaceInstanceSearchResponse) []llmx.Passage {
	return lo.FilterMap(resp.Chunks, func(chunk ai_search.NamespaceInstanceSearchResponseChunk, _ int) (llmx.Passage, bool) {
		title, _ := chunk.Item.Metadata[titleKey].(string)
		passage := llmx.Passage{Text: chunk.Text, SourceURI: chunk.Item.Key, SourceName: title, Score: &chunk.Score}

		if c.cleanup != nil {
			return c.cleanup.apply(passage)
		}

		return passage, passage.Text != ""
	})
}
