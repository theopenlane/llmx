package mock_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/mock"
)

var errMock = errors.New("mock failure")

func TestTurns(t *testing.T) {
	t.Parallel()

	call := llmx.ToolCall{Name: "lookup"}
	provider := &mock.Provider{Turns: [][]llmx.Chunk{mock.ToolCallChunks(call)}, Chunks: mock.TextChunks("done")}

	first, err := llmx.Generate(t.Context(), provider, llmx.GenerateRequest{})
	assert.NilError(t, err)
	assert.Check(t, is.DeepEqual(first.ToolCalls, []llmx.ToolCall{call}))

	second, err := llmx.Generate(t.Context(), provider, llmx.GenerateRequest{
		Messages: []llmx.Message{first.Message(), llmx.ToolResultMessage(llmx.ToolResult{Name: "lookup", Content: json.RawMessage(`{}`)})},
	})
	assert.NilError(t, err)
	assert.Check(t, is.Equal(second.Text, "done"))
	assert.Check(t, is.Len(provider.Generated, 2))
}

func TestUpload(t *testing.T) {
	t.Parallel()

	provider := &mock.Provider{}

	doc, err := provider.Upload(t.Context(), strings.NewReader("data"), llmx.MIMETypePDF)
	assert.NilError(t, err)

	doc.Release(t.Context())

	assert.Check(t, is.DeepEqual(provider.Uploaded, []string{llmx.MIMETypePDF}))
	assert.Check(t, is.Equal(provider.Doc.Released, 1))

	_, err = (&mock.Provider{UploadErr: errMock}).Upload(t.Context(), strings.NewReader("data"), llmx.MIMETypePDF)
	assert.Check(t, is.ErrorIs(err, errMock))
}

func TestCache(t *testing.T) {
	t.Parallel()

	provider := &mock.Provider{CacheName: "cachedContents/1"}

	name, err := provider.CreateCache(t.Context(), llmx.CacheRequest{Model: "m"})
	assert.NilError(t, err)
	assert.NilError(t, provider.DeleteCache(t.Context(), name))

	assert.Check(t, is.Equal(name, "cachedContents/1"))
	assert.Check(t, is.DeepEqual(provider.CacheReqs, []llmx.CacheRequest{{Model: "m"}}))
	assert.Check(t, is.DeepEqual(provider.Deleted, []string{"cachedContents/1"}))
}

func TestStreamError(t *testing.T) {
	t.Parallel()

	provider := &mock.Provider{Chunks: mock.TextChunks("partial"), StreamErr: errMock}

	response, err := llmx.Generate(t.Context(), provider, llmx.GenerateRequest{})

	assert.Check(t, is.ErrorIs(err, errMock))
	assert.Check(t, is.Equal(response.Text, ""))
}
