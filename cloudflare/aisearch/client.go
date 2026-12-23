package aisearch

import (
	"cmp"
	"context"
	"fmt"
	"html"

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
	// cleanupExtraResults are asked for beyond TopK when cleanup is set, to make up for the passages it drops
	cleanupExtraResults = 5
	// maxSearchResults is the most results AI Search returns for one search
	maxSearchResults = 50
)

// Config configures the AI Search retriever, its api token needs AI Search read access
type Config struct {
	cloudflare.Credentials `koanf:",squash"`
	// Namespace is the AI Search namespace the instance is in, default when empty
	Namespace string `json:"namespace" koanf:"namespace" jsonschema:"description=AI Search namespace, default when empty"`
	// Instance is the AI Search instance to search
	Instance string `json:"instance" koanf:"instance" jsonschema:"description=AI Search instance name"`
	// MatchThreshold is the lowest score a result needs, 0 to 1, 0 keeps the instance's default
	MatchThreshold float64 `json:"matchthreshold" koanf:"matchthreshold" jsonschema:"description=Lowest score a search result needs from 0 to 1 and 0 keeps the instance default,minimum=0,maximum=1"`
}

// Provisioned reports whether the config has the minimum required fields to search
func (c Config) Provisioned() bool {
	return c.Credentials.Provisioned() && c.Instance != ""
}

// Client retrieves passages from one AI Search instance
type Client struct {
	api           *ai_search.NamespaceInstanceService
	accountID     string
	namespace     string
	instance      string
	threshold     float64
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

	if config.MatchThreshold < 0 || config.MatchThreshold > 1 {
		return nil, ErrMatchThresholdInvalid
	}

	client := &Client{
		accountID: config.AccountID,
		namespace: cmp.Or(config.Namespace, defaultNamespace),
		instance:  config.Instance,
		threshold: config.MatchThreshold,
	}

	for _, opt := range opts {
		opt(client)
	}

	client.api = cf.NewClient(append(config.ClientOptions(), client.clientOptions...)...).AISearch.Namespaces.Instances

	return client, nil
}

// Retrieve returns the instance's passages that best match the query
func (c *Client) Retrieve(ctx context.Context, req llmx.RetrieveRequest) ([]llmx.Passage, error) {
	resp, err := c.api.Search(ctx, c.namespace, c.instance, c.searchParams(req))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRetrieveFailed, err)
	}

	passages := c.passages(resp)
	if req.TopK > 0 && len(passages) > req.TopK {
		passages = passages[:req.TopK]
	}

	return passages, nil
}

// searchParams builds the search request for one query, asking for extra results when cleanup may drop some
func (c *Client) searchParams(req llmx.RetrieveRequest) ai_search.NamespaceInstanceSearchParams {
	params := ai_search.NamespaceInstanceSearchParams{AccountID: cf.F(c.accountID), Query: cf.F(req.Query)}

	if req.TopK == 0 && c.threshold == 0 {
		return params
	}

	var retrieval ai_search.NamespaceInstanceSearchParamsAISearchOptionsRetrieval

	if req.TopK > 0 {
		maxResults := req.TopK
		if c.cleanup != nil {
			maxResults = min(req.TopK+cleanupExtraResults, maxSearchResults)
		}

		retrieval.MaxNumResults = cf.F(int64(maxResults))
	}

	if c.threshold > 0 {
		retrieval.MatchThreshold = cf.F(c.threshold)
	}

	params.AISearchOptions = cf.F(ai_search.NamespaceInstanceSearchParamsAISearchOptions{Retrieval: cf.F(retrieval)})

	return params
}

// passages converts the returned chunks, cleaned when cleanup is set, skipping any without text
func (c *Client) passages(resp *ai_search.NamespaceInstanceSearchResponse) []llmx.Passage {
	return lo.FilterMap(resp.Chunks, func(chunk ai_search.NamespaceInstanceSearchResponseChunk, _ int) (llmx.Passage, bool) {
		title, _ := chunk.Item.Metadata[titleKey].(string)
		passage := llmx.Passage{Text: chunk.Text, SourceURI: chunk.Item.Key, SourceName: html.UnescapeString(title), Score: &chunk.Score}

		if c.cleanup != nil {
			return c.cleanup.apply(passage)
		}

		return passage, passage.Text != ""
	})
}
