package vertexrag

import (
	"context"
	"testing"

	aiplatform "cloud.google.com/go/aiplatform/apiv1"
	"cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/gemini/internal/grpctest"
)

const testCorpus = "projects/p/locations/us-central1/ragCorpora/123"

type fakeRag struct {
	aiplatformpb.UnimplementedVertexRagServiceServer

	resp     *aiplatformpb.RetrieveContextsResponse
	requests []*aiplatformpb.RetrieveContextsRequest
}

func (f *fakeRag) RetrieveContexts(_ context.Context, req *aiplatformpb.RetrieveContextsRequest) (*aiplatformpb.RetrieveContextsResponse, error) {
	f.requests = append(f.requests, req)

	if f.resp == nil {
		return nil, status.Error(codes.InvalidArgument, "rejected")
	}

	return f.resp, nil
}

func newTestClient(t *testing.T, fake *fakeRag) *Client {
	t.Helper()

	conn := grpctest.Conn(t, &aiplatformpb.VertexRagService_ServiceDesc, fake)

	api, err := aiplatform.NewVertexRagClient(t.Context(), option.WithGRPCConn(conn))
	assert.NilError(t, err)

	client := &Client{api: api, corpus: testCorpus, parent: "projects/p/locations/us-central1"}
	t.Cleanup(func() { assert.Check(t, client.Close()) })

	return client
}

func TestNewInvalidCorpus(t *testing.T) {
	t.Parallel()

	for _, corpus := range []string{"", "123", "projects/p/locations/us-central1/ragCorpora/", "projects/p/locations/us-central1/templates/123"} {
		_, err := New(t.Context(), corpus)
		assert.Check(t, is.ErrorIs(err, ErrCorpusInvalid), corpus)
	}
}

func TestRetrieve(t *testing.T) {
	t.Parallel()

	fake := &fakeRag{resp: &aiplatformpb.RetrieveContextsResponse{Contexts: &aiplatformpb.RagContexts{Contexts: []*aiplatformpb.RagContexts_Context{
		{Text: "passage", SourceUri: "gs://docs/page.md", SourceDisplayName: "page.md"},
	}}}}

	passages, err := newTestClient(t, fake).Retrieve(t.Context(), llmx.RetrieveRequest{Query: "mfa policy", TopK: 3})

	assert.NilError(t, err)
	assert.Check(t, is.DeepEqual(passages, []llmx.Passage{{Text: "passage", SourceURI: "gs://docs/page.md", SourceName: "page.md"}}))
	assert.Assert(t, is.Len(fake.requests, 1))
	assert.Check(t, is.Equal(fake.requests[0].GetParent(), "projects/p/locations/us-central1"))
	assert.Check(t, is.Equal(fake.requests[0].GetQuery().GetText(), "mfa policy"))
}

func TestRetrieveError(t *testing.T) {
	t.Parallel()

	_, err := newTestClient(t, &fakeRag{}).Retrieve(t.Context(), llmx.RetrieveRequest{Query: "q"})

	assert.Check(t, is.ErrorIs(err, ErrRetrieveFailed))
	assert.Check(t, is.Equal(status.Code(err), codes.InvalidArgument))
}

func TestRetrieveRequest(t *testing.T) {
	t.Parallel()

	req := retrieveRequest("projects/p/locations/us-central1", testCorpus, llmx.RetrieveRequest{Query: "mfa policy", TopK: 5})

	assert.Check(t, is.Equal(req.GetParent(), "projects/p/locations/us-central1"))
	assert.Check(t, is.Equal(req.GetQuery().GetText(), "mfa policy"))
	assert.Check(t, is.Equal(req.GetQuery().GetRagRetrievalConfig().GetTopK(), int32(5)))
	assert.Check(t, is.Equal(req.GetVertexRagStore().GetRagResources()[0].GetRagCorpus(), testCorpus))

	assert.Check(t, is.Nil(retrieveRequest("parent", testCorpus, llmx.RetrieveRequest{Query: "q"}).GetQuery().GetRagRetrievalConfig()))
}

func TestPassages(t *testing.T) {
	t.Parallel()

	score := 0.8
	resp := &aiplatformpb.RetrieveContextsResponse{Contexts: &aiplatformpb.RagContexts{Contexts: []*aiplatformpb.RagContexts_Context{
		{Text: "passage", SourceUri: "gs://docs/page.md", SourceDisplayName: "page.md", Score: &score},
		{SourceUri: "gs://docs/empty.md"},
	}}}

	assert.Check(t, is.DeepEqual(passages(resp), []llmx.Passage{{Text: "passage", SourceURI: "gs://docs/page.md", SourceName: "page.md", Score: &score}}))
	assert.Check(t, is.Len(passages(&aiplatformpb.RetrieveContextsResponse{}), 0))
}
