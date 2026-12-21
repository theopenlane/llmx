package llmx_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/mock"
)

var errStream = errors.New("stream failed")

func TestGenerateCollectsChunks(t *testing.T) {
	provider := &mock.Provider{Chunks: []llmx.Chunk{
		{Text: "hello "},
		{Text: "world", FinishReason: llmx.FinishMaxTokens},
		{Usage: &llmx.Usage{InputTokens: 5, OutputTokens: 2}},
	}}

	response, err := llmx.Generate(context.Background(), provider, llmx.GenerateRequest{})

	assert.NilError(t, err)
	assert.Check(t, is.Equal(response.Text, "hello world"))
	assert.Check(t, is.Equal(response.FinishReason, llmx.FinishMaxTokens))
	assert.Check(t, is.DeepEqual(response.Usage, &llmx.Usage{InputTokens: 5, OutputTokens: 2}))
	assert.Check(t, is.Len(provider.Generated, 1))
}

func TestGenerateCollectsToolCalls(t *testing.T) {
	lookup := llmx.ToolCall{ID: "1", Name: "lookup", Arguments: json.RawMessage(`{"q":"x"}`)}
	list := llmx.ToolCall{ID: "2", Name: "list", Arguments: json.RawMessage(`{}`)}

	provider := &mock.Provider{Chunks: []llmx.Chunk{
		{Text: "checking", ToolCalls: []llmx.ToolCall{lookup}},
		{ToolCalls: []llmx.ToolCall{list}, FinishReason: llmx.FinishStop},
	}}

	response, err := llmx.Generate(context.Background(), provider, llmx.GenerateRequest{})

	assert.NilError(t, err)
	assert.Check(t, is.DeepEqual(response.ToolCalls, []llmx.ToolCall{lookup, list}))
	assert.Check(t, is.DeepEqual(response.Message(), llmx.Message{Role: llmx.RoleModel, Parts: []llmx.Part{
		llmx.TextPart("checking"), llmx.ToolCallPart(lookup), llmx.ToolCallPart(list),
	}}))
}

func TestMockTurns(t *testing.T) {
	call := llmx.ToolCall{Name: "lookup"}
	provider := &mock.Provider{Turns: [][]llmx.Chunk{mock.ToolCallChunks(call)}, Chunks: mock.TextChunks("done")}

	first, err := llmx.Generate(context.Background(), provider, llmx.GenerateRequest{})
	assert.NilError(t, err)
	assert.Check(t, is.DeepEqual(first.ToolCalls, []llmx.ToolCall{call}))

	second, err := llmx.Generate(context.Background(), provider, llmx.GenerateRequest{
		Messages: []llmx.Message{first.Message(), llmx.ToolResultMessage(llmx.ToolResult{Name: "lookup", Content: json.RawMessage(`{}`)})},
	})
	assert.NilError(t, err)
	assert.Check(t, is.Equal(second.Text, "done"))
	assert.Check(t, is.Len(provider.Generated, 2))
}

func TestGenerateReturnsStreamError(t *testing.T) {
	provider := &mock.Provider{Chunks: mock.TextChunks("partial"), StreamErr: errStream}

	response, err := llmx.Generate(context.Background(), provider, llmx.GenerateRequest{})

	assert.ErrorIs(t, err, errStream)
	assert.Check(t, is.Equal(response.Text, ""))
}
