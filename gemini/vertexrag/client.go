package vertexrag

import (
	"context"
	"errors"
	"fmt"

	aiplatform "cloud.google.com/go/aiplatform/apiv1"
	"cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"github.com/samber/lo"
	"google.golang.org/api/option"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/gemini/internal/resourcename"
)

const (
	// corpusCollection is the collection a corpus resource name is in
	corpusCollection = "ragCorpora"
	// endpoint is the regional Vertex AI api endpoint
	endpoint = "%s-aiplatform.googleapis.com:443"
)

var (
	// ErrCorpusInvalid is returned when the corpus is not a full resource name
	ErrCorpusInvalid = errors.New("vertexrag: corpus must be projects/<project>/locations/<location>/ragCorpora/<corpus>")
	// ErrRetrieveFailed is returned when the retrieve request failed
	ErrRetrieveFailed = errors.New("vertexrag: retrieve request failed")
)

// Client retrieves passages from one RAG Engine corpus
type Client struct {
	api    *aiplatform.VertexRagClient
	corpus string
	parent string
}

// ensure the client satisfies the llmx retriever seam
var _ llmx.Retriever = (*Client)(nil)

// New builds a client for the corpus, calling its region with application default credentials
func New(ctx context.Context, corpus string) (*Client, error) {
	parent, location, ok := resourcename.Parse(corpus, corpusCollection)
	if !ok {
		return nil, ErrCorpusInvalid
	}

	api, err := aiplatform.NewVertexRagClient(ctx, option.WithEndpoint(fmt.Sprintf(endpoint, location)))
	if err != nil {
		return nil, err
	}

	return &Client{api: api, corpus: corpus, parent: parent}, nil
}

// Retrieve returns the corpus passages that best match the query
func (c *Client) Retrieve(ctx context.Context, req llmx.RetrieveRequest) ([]llmx.Passage, error) {
	resp, err := c.api.RetrieveContexts(ctx, retrieveRequest(c.parent, c.corpus, req))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRetrieveFailed, err)
	}

	return passages(resp), nil
}

// Close releases the underlying connection
func (c *Client) Close() error {
	return c.api.Close()
}

// retrieveRequest builds the RAG Engine request for one query
func retrieveRequest(parent, corpus string, req llmx.RetrieveRequest) *aiplatformpb.RetrieveContextsRequest {
	query := &aiplatformpb.RagQuery{Query: &aiplatformpb.RagQuery_Text{Text: req.Query}}
	if req.TopK > 0 {
		query.RagRetrievalConfig = &aiplatformpb.RagRetrievalConfig{TopK: int32(req.TopK)} //nolint:gosec
	}

	return &aiplatformpb.RetrieveContextsRequest{
		Parent: parent,
		Query:  query,
		DataSource: &aiplatformpb.RetrieveContextsRequest_VertexRagStore_{
			VertexRagStore: &aiplatformpb.RetrieveContextsRequest_VertexRagStore{
				RagResources: []*aiplatformpb.RetrieveContextsRequest_VertexRagStore_RagResource{{RagCorpus: corpus}},
			},
		},
	}
}

// passages converts the returned contexts, skipping any without text
func passages(resp *aiplatformpb.RetrieveContextsResponse) []llmx.Passage {
	return lo.FilterMap(resp.GetContexts().GetContexts(), func(rc *aiplatformpb.RagContexts_Context, _ int) (llmx.Passage, bool) {
		return llmx.Passage{Text: rc.GetText(), SourceURI: rc.GetSourceUri(), SourceName: rc.GetSourceDisplayName(), Score: rc.Score}, rc.GetText() != ""
	})
}
