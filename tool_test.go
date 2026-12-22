package llmx_test

import (
	"encoding/json"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

func TestToolCallPart(t *testing.T) {
	t.Parallel()

	call := llmx.ToolCall{ID: "1", Name: "lookup", Arguments: json.RawMessage(`{"q":"x"}`)}

	part := llmx.ToolCallPart(call)

	assert.Check(t, is.Equal(part.Kind, llmx.PartToolCall))
	assert.Check(t, is.DeepEqual(part.ToolCall, &call))
}

func TestToolResultPart(t *testing.T) {
	t.Parallel()

	result := llmx.ToolResult{ID: "1", Name: "lookup", Content: json.RawMessage(`"denied"`), IsError: true}

	part := llmx.ToolResultPart(result)

	assert.Check(t, is.Equal(part.Kind, llmx.PartToolResult))
	assert.Check(t, is.DeepEqual(part.ToolResult, &result))
}

func TestToolResultMessage(t *testing.T) {
	t.Parallel()

	first := llmx.ToolResult{ID: "1", Name: "lookup", Content: json.RawMessage(`{}`)}
	second := llmx.ToolResult{ID: "2", Name: "list", Content: json.RawMessage(`[]`)}

	assert.Check(t, is.DeepEqual(llmx.ToolResultMessage(first, second), llmx.Message{
		Role:  llmx.RoleUser,
		Parts: []llmx.Part{llmx.ToolResultPart(first), llmx.ToolResultPart(second)},
	}))
	assert.Check(t, is.Len(llmx.ToolResultMessage().Parts, 0))
}
