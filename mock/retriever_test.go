package mock_test

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/mock"
)

func TestRetriever(t *testing.T) {
	t.Parallel()

	retriever := &mock.Retriever{Passages: []llmx.Passage{{Text: "passage"}}}

	passages, err := retriever.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "q", TopK: 2})

	assert.NilError(t, err)
	assert.Check(t, is.DeepEqual(passages, []llmx.Passage{{Text: "passage"}}))
	assert.Check(t, is.DeepEqual(retriever.Requests, []llmx.RetrieveRequest{{Query: "q", TopK: 2}}))

	_, err = (&mock.Retriever{Err: errMock}).Retrieve(t.Context(), llmx.RetrieveRequest{})
	assert.Check(t, is.ErrorIs(err, errMock))
}
