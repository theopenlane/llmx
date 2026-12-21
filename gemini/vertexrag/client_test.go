package vertexrag

import (
	"testing"

	"cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

const testCorpus = "projects/p/locations/us-central1/ragCorpora/123"

func TestCorpusParent(t *testing.T) {
	t.Parallel()

	parent, location, err := corpusParent(testCorpus)
	assert.NilError(t, err)
	assert.Check(t, is.Equal(parent, "projects/p/locations/us-central1"))
	assert.Check(t, is.Equal(location, "us-central1"))

	for _, corpus := range []string{"", "123", "projects/p/locations/us-central1/ragCorpora/", "projects/p/locations/us-central1/templates/123", "projects/p/regions/us-central1/ragCorpora/123"} {
		_, _, err := corpusParent(corpus)
		assert.Check(t, is.ErrorIs(err, ErrCorpusInvalid), corpus)
	}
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
