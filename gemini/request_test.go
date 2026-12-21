package gemini

import (
	"context"
	"encoding/json"
	"testing"

	"google.golang.org/genai"
	"gotest.tools/v3/assert"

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
		{name: "inline bytes", parts: []llmx.Part{llmx.BytesPart([]byte("%PDF"), "application/pdf"), llmx.TextPart("prompt")}, expected: 2},
		{name: "empty bytes are skipped", parts: []llmx.Part{llmx.BytesPart(nil, "application/pdf")}},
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
				assert.ErrorIs(t, err, tt.expectedErr)

				return
			}

			assert.NilError(t, err)
			assert.Check(t, len(parts) == tt.expected)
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
	if !assert.Check(t, len(contents) == 2) {
		return
	}

	assert.Check(t, contents[0].Role == genai.RoleUser)
	assert.Check(t, contents[1].Role == genai.RoleModel)
}

func TestRequestContentsRejectsForeignDocument(t *testing.T) {
	_, err := requestContents([]llmx.Message{llmx.UserMessage(llmx.DocumentPart(&foreignDocument{}))})

	assert.ErrorIs(t, err, ErrForeignDocument)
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

	assert.Check(t, chunk.Text == "ab")
	assert.Check(t, chunk.FinishReason == llmx.FinishMaxTokens)
	if !assert.Check(t, chunk.Usage != nil) {
		return
	}

	assert.Check(t, chunk.Usage.InputTokens == 10)
	assert.Check(t, chunk.Usage.CachedInputTokens == 6)
	assert.Check(t, chunk.Usage.OutputTokens == 7)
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

	assert.Check(t, chunk.Text == "checking")
	if !assert.Check(t, len(chunk.ToolCalls) == 2) {
		return
	}

	assert.Check(t, chunk.ToolCalls[0].ID == "1")
	assert.Check(t, chunk.ToolCalls[0].Name == "lookup")
	assert.Check(t, string(chunk.ToolCalls[0].Arguments) == `{"q":"x"}`)
	assert.Check(t, string(chunk.ToolCalls[0].Signature) == "sig")
	assert.Check(t, string(chunk.ToolCalls[1].Arguments) == "{}")
}

func TestToolRoundTrip(t *testing.T) {
	call := llmx.ToolCall{ID: "1", Name: "lookup", Arguments: json.RawMessage(`{"q":"x"}`), Signature: []byte("sig")}

	parts, err := requestParts([]llmx.Part{
		llmx.ToolCallPart(call),
		llmx.ToolResultPart(llmx.ToolResult{ID: "1", Name: "lookup", Content: json.RawMessage(`{"found":true}`)}),
		llmx.ToolResultPart(llmx.ToolResult{ID: "2", Name: "lookup", Content: json.RawMessage(`"denied"`), IsError: true}),
	})

	assert.NilError(t, err)
	if !assert.Check(t, len(parts) == 3) {
		return
	}

	assert.Check(t, parts[0].FunctionCall.Name == "lookup")
	assert.Check(t, parts[0].FunctionCall.Args["q"] == "x")
	assert.Check(t, string(parts[0].ThoughtSignature) == "sig")
	assert.DeepEqual(t, parts[1].FunctionResponse.Response, map[string]any{"output": map[string]any{"found": true}})
	assert.DeepEqual(t, parts[2].FunctionResponse.Response, map[string]any{"error": "denied"})
}

func TestGenerateConfigDeclaresTools(t *testing.T) {
	params := json.RawMessage(`{"type":"object"}`)

	cfg := (&Provider{}).generateConfig(llmx.GenerateRequest{Tools: []llmx.Tool{
		{Name: "lookup", Description: "find a record", Parameters: params},
		{Name: "list"},
	}})

	if !assert.Check(t, len(cfg.Tools) == 1 && len(cfg.Tools[0].FunctionDeclarations) == 2) {
		return
	}

	lookup := cfg.Tools[0].FunctionDeclarations[0]
	assert.Check(t, lookup.Name == "lookup" && lookup.Description == "find a record")
	assert.DeepEqual(t, lookup.ParametersJsonSchema, params)
	assert.Check(t, cfg.Tools[0].FunctionDeclarations[1].ParametersJsonSchema == nil)
	assert.Check(t, (&Provider{}).generateConfig(llmx.GenerateRequest{}).Tools == nil)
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

			assert.Check(t, finishReason(tt.reason) == tt.expected)
		})
	}
}

func TestGenerateConfigSendsJSONSchema(t *testing.T) {
	schema := json.RawMessage(`{"type":"object"}`)

	cfg := (&Provider{}).generateConfig(llmx.GenerateRequest{ResponseSchema: schema})

	sent, ok := cfg.ResponseJsonSchema.(json.RawMessage)
	assert.Check(t, ok && string(sent) == string(schema))
	assert.Check(t, cfg.ResponseSchema == nil)
	assert.Check(t, cfg.ResponseMIMEType == "application/json")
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
				assert.Check(t, cfg.SystemInstruction == nil)

				return
			}

			if !assert.Check(t, cfg.SystemInstruction != nil && len(cfg.SystemInstruction.Parts) == 1) {
				return
			}

			assert.Check(t, cfg.SystemInstruction.Parts[0].Text == tt.expected)
		})
	}
}

func TestGenerateConfigOmitsMissingSchema(t *testing.T) {
	cfg := (&Provider{}).generateConfig(llmx.GenerateRequest{})

	assert.Check(t, cfg.ResponseJsonSchema == nil)
	assert.Check(t, cfg.ResponseMIMEType == "")
}

func TestGenerateConfigAppliesOverrides(t *testing.T) {
	temperature := float32(0.7)

	cfg := (&Provider{temperature: 0.1, maxOutputTokens: 100}).generateConfig(llmx.GenerateRequest{
		JSON:            true,
		Temperature:     &temperature,
		MaxOutputTokens: 50,
	})

	assert.Check(t, *cfg.Temperature == temperature)
	assert.Check(t, cfg.MaxOutputTokens == 50)
	assert.Check(t, cfg.ResponseMIMEType == "application/json")
}

func TestGenerateConfigThinkingBudget(t *testing.T) {
	providerBudget := int32(0)
	requestBudget := int32(1024)

	tests := []struct {
		name     string
		provider *Provider
		req      llmx.GenerateRequest
		expected *int32
	}{
		{name: "unset leaves the model default", provider: &Provider{}},
		{name: "provider default", provider: &Provider{thinkingBudget: &providerBudget}, expected: &providerBudget},
		{name: "request overrides provider", provider: &Provider{thinkingBudget: &providerBudget}, req: llmx.GenerateRequest{ThinkingBudget: &requestBudget}, expected: &requestBudget},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.provider.generateConfig(tt.req)

			if tt.expected == nil {
				assert.Check(t, cfg.ThinkingConfig == nil)

				return
			}

			assert.Assert(t, cfg.ThinkingConfig != nil)
			assert.Check(t, *cfg.ThinkingConfig.ThinkingBudget == *tt.expected)
		})
	}
}
