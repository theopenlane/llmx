package llmx_test

import (
	"encoding/json"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

func TestPartConstructors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		part     llmx.Part
		expected llmx.PartKind
	}{
		{name: "text", part: llmx.TextPart("hi"), expected: llmx.PartText},
		{name: "bare text literal", part: llmx.Part{Text: "hi"}, expected: llmx.PartText},
		{name: "document", part: llmx.DocumentPart(nil), expected: llmx.PartDocument},
		{name: "bytes", part: llmx.BytesPart([]byte("%PDF"), llmx.MIMETypePDF), expected: llmx.PartBytes},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.Equal(tt.part.Kind, tt.expected))
		})
	}
}

func TestGenerateRequestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  llmx.GenerateRequest
		want error
	}{
		{name: "empty", req: llmx.GenerateRequest{}},
		{name: "valid schema and tools", req: llmx.GenerateRequest{ResponseSchema: json.RawMessage(`{"type":"object"}`), Tools: []llmx.Tool{{Name: "lookup", Parameters: json.RawMessage(`{}`)}, {Name: "list"}}}},
		{name: "malformed schema", req: llmx.GenerateRequest{ResponseSchema: json.RawMessage(`{`)}, want: llmx.ErrSchemaInvalid},
		{name: "malformed tool parameters", req: llmx.GenerateRequest{Tools: []llmx.Tool{{Name: "lookup", Parameters: json.RawMessage(`{`)}}}, want: llmx.ErrSchemaInvalid},
		{name: "unknown thinking level", req: llmx.GenerateRequest{ThinkingLevel: "extreme"}, want: llmx.ErrThinkingLevelInvalid},
		{name: "thinking budget and level", req: llmx.GenerateRequest{ThinkingLevel: llmx.ThinkingLow, ThinkingBudget: new(int32(0))}, want: llmx.ErrThinkingConflict},
		{name: "system with cache", req: llmx.GenerateRequest{Cache: "cached", SystemInstruction: "be brief"}, want: llmx.ErrSystemWithCache},
		{name: "tools with cache", req: llmx.GenerateRequest{Cache: "cached", Tools: []llmx.Tool{{Name: "lookup"}}}, want: llmx.ErrToolsWithCache},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.req.Validate()
			if tt.want == nil {
				assert.NilError(t, err)

				return
			}

			assert.Check(t, is.ErrorIs(err, tt.want))
		})
	}
}

func TestCacheRequestValidate(t *testing.T) {
	t.Parallel()

	assert.NilError(t, llmx.CacheRequest{Tools: []llmx.Tool{{Name: "lookup", Parameters: json.RawMessage(`{}`)}}}.Validate())
	assert.Check(t, is.ErrorIs(llmx.CacheRequest{Tools: []llmx.Tool{{Name: "lookup", Parameters: json.RawMessage(`[`)}}}.Validate(), llmx.ErrSchemaInvalid))
}
