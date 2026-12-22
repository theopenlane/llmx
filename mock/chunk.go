package mock

import (
	"github.com/samber/lo"

	"github.com/theopenlane/llmx"
)

// TextChunks returns one text chunk per string, for a stream that needs no finish reason or usage
func TextChunks(texts ...string) []llmx.Chunk {
	return lo.Map(texts, func(text string, _ int) llmx.Chunk { return llmx.Chunk{Text: text} })
}

// ToolCallChunks returns one chunk carrying the given tool calls, a turn where the model asks to run tools
func ToolCallChunks(calls ...llmx.ToolCall) []llmx.Chunk {
	return []llmx.Chunk{{ToolCalls: calls, FinishReason: llmx.FinishStop}}
}
