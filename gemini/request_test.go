package gemini

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/theopenlane/httpsling"
	"google.golang.org/genai"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

func TestRequestParts(t *testing.T) {
	t.Parallel()

	doc := &document{part: genai.NewPartFromText("doc")}

	tests := []struct {
		name        string
		parts       []llmx.Part
		expected    int
		expectedErr error
	}{
		{name: "cached document sends only the prompt", parts: []llmx.Part{llmx.TextPart("prompt")}, expected: 1},
		{name: "document and prompt", parts: []llmx.Part{llmx.DocumentPart(doc), llmx.TextPart("prompt")}, expected: 2},
		{name: "document without a prompt", parts: []llmx.Part{llmx.DocumentPart(doc)}, expected: 1},
		{name: "neither document nor prompt", parts: []llmx.Part{llmx.DocumentPart(nil), llmx.TextPart("")}},
		{name: "inline bytes", parts: []llmx.Part{llmx.BytesPart([]byte("%PDF"), llmx.MIMETypePDF), llmx.TextPart("prompt")}, expected: 2},
		{name: "empty bytes are skipped", parts: []llmx.Part{llmx.BytesPart(nil, llmx.MIMETypePDF)}},
		{name: "document from another provider is rejected", parts: []llmx.Part{llmx.DocumentPart(&foreignDocument{}), llmx.TextPart("prompt")}, expectedErr: ErrForeignDocument},
		{name: "unknown kind is rejected", parts: []llmx.Part{{Kind: llmx.PartKind(99)}}, expectedErr: llmx.ErrUnsupportedPart},
		{name: "tool call and result", parts: []llmx.Part{llmx.ToolCallPart(llmx.ToolCall{Name: "lookup", Arguments: json.RawMessage(`{"q":"x"}`)}), llmx.ToolResultPart(llmx.ToolResult{Name: "lookup", Content: json.RawMessage(`[1]`)})}, expected: 2},
		{name: "tool call with invalid arguments", parts: []llmx.Part{llmx.ToolCallPart(llmx.ToolCall{Name: "lookup", Arguments: json.RawMessage(`{`)})}, expectedErr: llmx.ErrToolPayload},
		{name: "tool result with invalid content", parts: []llmx.Part{llmx.ToolResultPart(llmx.ToolResult{Name: "lookup", Content: json.RawMessage(`{`)})}, expectedErr: llmx.ErrToolPayload},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parts, err := requestParts(tt.parts)
			if tt.expectedErr != nil {
				assert.Check(t, is.ErrorIs(err, tt.expectedErr))

				return
			}

			assert.NilError(t, err)
			assert.Check(t, is.Len(parts, tt.expected))
		})
	}
}

type foreignDocument struct{}

func (foreignDocument) Release(context.Context) {}

func TestRequestContents(t *testing.T) {
	contents, err := requestContents([]llmx.Message{
		llmx.UserMessage(llmx.TextPart("question")),
		{Role: llmx.RoleModel, Parts: []llmx.Part{llmx.TextPart("answer")}},
		llmx.UserMessage(),
	})

	assert.NilError(t, err)
	assert.Assert(t, is.Len(contents, 2))

	assert.Check(t, is.Equal(contents[0].Role, genai.RoleUser))
	assert.Check(t, is.Equal(contents[1].Role, genai.RoleModel))
}

func TestRequestContentsRejectsForeignDocument(t *testing.T) {
	_, err := requestContents([]llmx.Message{llmx.UserMessage(llmx.DocumentPart(&foreignDocument{}))})

	assert.Check(t, is.ErrorIs(err, ErrForeignDocument))
}

func TestResponseChunk(t *testing.T) {
	chunk := responseChunk(&genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{
			Content:      &genai.Content{Parts: []*genai.Part{{Text: "a"}, nil, {Text: "b"}}},
			FinishReason: genai.FinishReasonMaxTokens,
		}},
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{
			PromptTokenCount:        10,
			CachedContentTokenCount: 6,
			CandidatesTokenCount:    4,
			ThoughtsTokenCount:      3,
		},
	})

	assert.Check(t, is.Equal(chunk.Text, "ab"))
	assert.Check(t, is.Equal(chunk.FinishReason, llmx.FinishMaxTokens))
	assert.Check(t, is.DeepEqual(chunk.Usage, &llmx.Usage{InputTokens: 10, CachedInputTokens: 6, OutputTokens: 7}))
}

func TestResponseChunkToolCalls(t *testing.T) {
	chunk := responseChunk(&genai.GenerateContentResponse{
		Candidates: []*genai.Candidate{{
			Content: &genai.Content{Parts: []*genai.Part{
				{Text: "checking"},
				{FunctionCall: &genai.FunctionCall{ID: "1", Name: "lookup", Args: map[string]any{"q": "x"}}, ThoughtSignature: []byte("sig")},
				{FunctionCall: &genai.FunctionCall{Name: "list"}},
			}},
		}},
	})

	assert.Check(t, is.Equal(chunk.Text, "checking"))
	assert.Check(t, is.DeepEqual(chunk.ToolCalls, []llmx.ToolCall{
		{ID: "1", Name: "lookup", Arguments: json.RawMessage(`{"q":"x"}`), Signature: []byte("sig")},
		{Name: "list", Arguments: json.RawMessage(`{}`)},
	}))
}

func TestToolRoundTrip(t *testing.T) {
	call := llmx.ToolCall{ID: "1", Name: "lookup", Arguments: json.RawMessage(`{"q":"x"}`), Signature: []byte("sig")}

	parts, err := requestParts([]llmx.Part{
		llmx.ToolCallPart(call),
		llmx.ToolResultPart(llmx.ToolResult{ID: "1", Name: "lookup", Content: json.RawMessage(`{"found":true}`)}),
		llmx.ToolResultPart(llmx.ToolResult{ID: "2", Name: "lookup", Content: json.RawMessage(`"denied"`), IsError: true}),
	})

	assert.NilError(t, err)
	assert.Assert(t, is.Len(parts, 3))

	assert.Check(t, is.Equal(parts[0].FunctionCall.Name, "lookup"))
	assert.Check(t, is.DeepEqual(parts[0].FunctionCall.Args, map[string]any{"q": "x"}))
	assert.Check(t, is.DeepEqual(parts[0].ThoughtSignature, []byte("sig")))
	assert.Check(t, is.DeepEqual(parts[1].FunctionResponse.Response, map[string]any{"output": map[string]any{"found": true}}))
	assert.Check(t, is.DeepEqual(parts[2].FunctionResponse.Response, map[string]any{"error": "denied"}))
}

func TestGenerateConfigDeclaresTools(t *testing.T) {
	params := json.RawMessage(`{"type":"object"}`)

	cfg := (&Provider{}).generateConfig(llmx.GenerateRequest{Tools: []llmx.Tool{
		{Name: "lookup", Description: "find a record", Parameters: params},
		{Name: "list"},
	}})

	assert.Assert(t, is.Len(cfg.Tools, 1))
	assert.Assert(t, is.Len(cfg.Tools[0].FunctionDeclarations, 2))

	lookup := cfg.Tools[0].FunctionDeclarations[0]
	assert.Check(t, is.Equal(lookup.Name, "lookup"))
	assert.Check(t, is.Equal(lookup.Description, "find a record"))
	assert.Check(t, is.DeepEqual(lookup.ParametersJsonSchema, params))
	assert.Check(t, is.Nil(cfg.Tools[0].FunctionDeclarations[1].ParametersJsonSchema))
	assert.Check(t, is.Nil((&Provider{}).generateConfig(llmx.GenerateRequest{}).Tools))
}

func TestFinishReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		reason   genai.FinishReason
		expected llmx.FinishReason
	}{
		{reason: "", expected: llmx.FinishUnknown},
		{reason: genai.FinishReasonStop, expected: llmx.FinishStop},
		{reason: genai.FinishReasonMaxTokens, expected: llmx.FinishMaxTokens},
		{reason: genai.FinishReasonSafety, expected: llmx.FinishFiltered},
		{reason: genai.FinishReasonMalformedFunctionCall, expected: llmx.FinishOther},
	}

	for _, tt := range tests {
		t.Run(string(tt.reason), func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.Equal(finishReason(tt.reason), tt.expected))
		})
	}
}

func TestGenerateConfigSendsJSONSchema(t *testing.T) {
	schema := json.RawMessage(`{"type":"object"}`)

	cfg := (&Provider{}).generateConfig(llmx.GenerateRequest{ResponseSchema: schema})

	assert.Check(t, is.DeepEqual(cfg.ResponseJsonSchema, schema))
	assert.Check(t, is.Nil(cfg.ResponseSchema))
	assert.Check(t, is.Equal(cfg.ResponseMIMEType, httpsling.ContentTypeJSON))
}

func TestGenerateConfigSystemInstruction(t *testing.T) {
	t.Parallel()

	provider := &Provider{systemInstruction: genai.NewContentFromText("provider default", "")}

	tests := []struct {
		name     string
		req      llmx.GenerateRequest
		expected string
	}{
		{name: "provider default", req: llmx.GenerateRequest{}, expected: "provider default"},
		{name: "request override", req: llmx.GenerateRequest{SystemInstruction: "summarize"}, expected: "summarize"},
		{name: "cache holds the instruction", req: llmx.GenerateRequest{Cache: "cachedContents/1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := provider.generateConfig(tt.req)
			if tt.expected == "" {
				assert.Check(t, is.Nil(cfg.SystemInstruction))

				return
			}

			assert.Assert(t, cfg.SystemInstruction != nil)
			assert.Assert(t, is.Len(cfg.SystemInstruction.Parts, 1))
			assert.Check(t, is.Equal(cfg.SystemInstruction.Parts[0].Text, tt.expected))
		})
	}
}

func TestGenerateConfigOmitsMissingSchema(t *testing.T) {
	cfg := (&Provider{}).generateConfig(llmx.GenerateRequest{})

	assert.Check(t, is.Nil(cfg.ResponseJsonSchema))
	assert.Check(t, is.Equal(cfg.ResponseMIMEType, ""))
}

func TestGenerateConfigAppliesOverrides(t *testing.T) {
	temperature := float32(0.7)
	providerTemperature := float32(0.1)

	cfg := (&Provider{temperature: &providerTemperature, maxOutputTokens: 100}).generateConfig(llmx.GenerateRequest{
		JSON:            true,
		Temperature:     &temperature,
		MaxOutputTokens: 50,
	})

	assert.Check(t, is.DeepEqual(cfg.Temperature, &temperature))
	assert.Check(t, is.Equal(cfg.MaxOutputTokens, int32(50)))
	assert.Check(t, is.Equal(cfg.ResponseMIMEType, httpsling.ContentTypeJSON))
}

func TestGenerateConfigLeavesTemperatureUnset(t *testing.T) {
	cfg := (&Provider{maxOutputTokens: 100}).generateConfig(llmx.GenerateRequest{})

	assert.Check(t, is.Nil(cfg.Temperature))
}

func TestGenerateConfigThinking(t *testing.T) {
	providerBudget := int32(0)
	requestBudget := int32(1024)

	tests := []struct {
		name     string
		provider *Provider
		req      llmx.GenerateRequest
		expected *genai.ThinkingConfig
	}{
		{name: "unset leaves the model default", provider: &Provider{}},
		{name: "provider budget", provider: &Provider{thinkingBudget: &providerBudget}, expected: &genai.ThinkingConfig{ThinkingBudget: &providerBudget}},
		{name: "request budget overrides provider", provider: &Provider{thinkingBudget: &providerBudget}, req: llmx.GenerateRequest{ThinkingBudget: &requestBudget}, expected: &genai.ThinkingConfig{ThinkingBudget: &requestBudget}},
		{name: "provider level", provider: &Provider{thinkingLevel: llmx.ThinkingLow}, expected: &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelLow}},
		{name: "request level overrides provider budget", provider: &Provider{thinkingBudget: &providerBudget}, req: llmx.GenerateRequest{ThinkingLevel: llmx.ThinkingHigh}, expected: &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelHigh}},
		{name: "request budget overrides provider level", provider: &Provider{thinkingLevel: llmx.ThinkingLow}, req: llmx.GenerateRequest{ThinkingBudget: &requestBudget}, expected: &genai.ThinkingConfig{ThinkingBudget: &requestBudget}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.provider.generateConfig(tt.req)

			assert.Check(t, is.DeepEqual(cfg.ThinkingConfig, tt.expected))
		})
	}
}

func TestThinkingOptionsReplaceEachOther(t *testing.T) {
	provider := &Provider{}

	WithThinkingBudget(0)(provider)
	WithThinkingLevel(llmx.ThinkingMedium)(provider)

	assert.Check(t, is.Nil(provider.thinkingBudget))
	assert.Check(t, is.Equal(provider.thinkingLevel, llmx.ThinkingMedium))

	WithThinkingBudget(512)(provider)

	assert.Check(t, is.Equal(provider.thinkingLevel, llmx.ThinkingLevel("")))
	assert.Check(t, is.Equal(*provider.thinkingBudget, int32(512)))
}

func TestNewRejectsAnUnknownThinkingLevel(t *testing.T) {
	_, err := New(t.Context(), Config{APIKey: "key"}, WithThinkingLevel("extreme"))

	assert.Check(t, is.ErrorIs(err, llmx.ErrThinkingLevelInvalid))
}
