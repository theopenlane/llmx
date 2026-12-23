package gemini

import (
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/samber/lo"
	"github.com/theopenlane/httpsling"
	"github.com/theopenlane/utils/jsonx"
	"google.golang.org/genai"

	"github.com/theopenlane/llmx"
)

// responseChunk is the text, tool calls, finish reason, and usage of a response's first candidate
func responseChunk(resp *genai.GenerateContentResponse) llmx.Chunk {
	var chunk llmx.Chunk

	if usage := resp.UsageMetadata; usage != nil {
		chunk.Usage = &llmx.Usage{
			InputTokens:       int(usage.PromptTokenCount),
			CachedInputTokens: int(usage.CachedContentTokenCount),
			OutputTokens:      int(usage.CandidatesTokenCount + usage.ThoughtsTokenCount),
		}
	}

	if len(resp.Candidates) == 0 {
		return chunk
	}

	candidate := resp.Candidates[0]
	chunk.FinishReason = finishReason(candidate.FinishReason)

	if candidate.Content == nil {
		return chunk
	}

	for _, part := range candidate.Content.Parts {
		if part == nil {
			continue
		}

		if part.FunctionCall != nil {
			chunk.ToolCalls = append(chunk.ToolCalls, toolCall(part))

			continue
		}

		chunk.Text += part.Text
	}

	return chunk
}

// toolCall converts a function call part, keeping its thought signature so the call can be replayed
func toolCall(part *genai.Part) llmx.ToolCall {
	call := part.FunctionCall
	// the args were decoded from json, so encoding them again cannot fail, and no args encode as an empty object
	args, _ := json.Marshal(lo.CoalesceMapOrEmpty(call.Args))

	return llmx.ToolCall{ID: call.ID, Name: call.Name, Arguments: args, Signature: part.ThoughtSignature}
}

// finishReason maps a genai finish reason onto the provider-neutral one
func finishReason(reason genai.FinishReason) llmx.FinishReason {
	switch reason {
	case "", genai.FinishReasonUnspecified:
		return llmx.FinishUnknown
	case genai.FinishReasonStop:
		return llmx.FinishStop
	case genai.FinishReasonMaxTokens:
		return llmx.FinishMaxTokens
	case genai.FinishReasonSafety, genai.FinishReasonBlocklist, genai.FinishReasonProhibitedContent,
		genai.FinishReasonSPII, genai.FinishReasonRecitation:
		return llmx.FinishFiltered
	default:
		return llmx.FinishOther
	}
}

// requestContents builds one genai content per message, skipping messages with nothing to send
func requestContents(messages []llmx.Message) ([]*genai.Content, error) {
	contents := make([]*genai.Content, 0, len(messages))

	for _, message := range messages {
		parts, err := requestParts(message.Parts)
		if err != nil {
			return nil, err
		}

		if len(parts) == 0 {
			continue
		}

		role := genai.Role(genai.RoleUser)
		if message.Role == llmx.RoleModel {
			role = genai.RoleModel
		}

		contents = append(contents, genai.NewContentFromParts(parts, role))
	}

	return contents, nil
}

// requestParts converts message parts, skipping empty ones and rejecting documents from another provider
func requestParts(parts []llmx.Part) ([]*genai.Part, error) {
	var converted []*genai.Part

	for _, part := range parts {
		switch part.Kind {
		case llmx.PartText:
			if part.Text != "" {
				converted = append(converted, genai.NewPartFromText(part.Text))
			}
		case llmx.PartDocument:
			if part.Document == nil {
				continue
			}

			geminiDoc, ok := part.Document.(*document)
			if !ok {
				return nil, ErrForeignDocument
			}

			converted = append(converted, geminiDoc.part)
		case llmx.PartBytes:
			if len(part.Data) > 0 {
				converted = append(converted, genai.NewPartFromBytes(part.Data, part.MIMEType))
			}
		case llmx.PartToolCall:
			if part.ToolCall == nil {
				continue
			}

			callPart, err := functionCallPart(*part.ToolCall)
			if err != nil {
				return nil, err
			}

			converted = append(converted, callPart)
		case llmx.PartToolResult:
			if part.ToolResult == nil {
				continue
			}

			resultPart, err := functionResponsePart(*part.ToolResult)
			if err != nil {
				return nil, err
			}

			converted = append(converted, resultPart)
		default:
			return nil, llmx.ErrUnsupportedPart
		}
	}

	return converted, nil
}

// functionCallPart replays a model's tool call with the thought signature Gemini requires back
func functionCallPart(call llmx.ToolCall) (*genai.Part, error) {
	var args map[string]any

	if err := jsonx.UnmarshalIfPresent(call.Arguments, &args); err != nil {
		return nil, fmt.Errorf("%w: call to %s: %w", llmx.ErrToolPayload, call.Name, err)
	}

	return &genai.Part{
		FunctionCall:     &genai.FunctionCall{ID: call.ID, Name: call.Name, Args: args},
		ThoughtSignature: call.Signature,
	}, nil
}

// functionResponsePart wraps a tool result as Gemini expects, under output or error
func functionResponsePart(result llmx.ToolResult) (*genai.Part, error) {
	var content any

	if err := jsonx.UnmarshalIfPresent(result.Content, &content); err != nil {
		return nil, fmt.Errorf("%w: result of %s: %w", llmx.ErrToolPayload, result.Name, err)
	}

	key := "output"
	if result.IsError {
		key = "error"
	}

	return &genai.Part{
		FunctionResponse: &genai.FunctionResponse{ID: result.ID, Name: result.Name, Response: map[string]any{key: content}},
	}, nil
}

// functionTools declares the request's tools to Gemini, nil when it offers none
func functionTools(tools []llmx.Tool) []*genai.Tool {
	if len(tools) == 0 {
		return nil
	}

	declarations := lo.Map(tools, func(tool llmx.Tool, _ int) *genai.FunctionDeclaration {
		declaration := &genai.FunctionDeclaration{Name: tool.Name, Description: tool.Description}
		if len(tool.Parameters) > 0 {
			declaration.ParametersJsonSchema = tool.Parameters
		}

		return declaration
	})

	return []*genai.Tool{{FunctionDeclarations: declarations}}
}

// systemContent returns the request's system instruction, or the provider's when the request sets none
func (p *Provider) systemContent(instruction string) *genai.Content {
	if instruction != "" {
		return genai.NewContentFromText(instruction, "")
	}

	return p.systemInstruction
}

// thinkingLevels maps each llmx thinking level to Gemini's
var thinkingLevels = map[llmx.ThinkingLevel]genai.ThinkingLevel{
	llmx.ThinkingMinimal: genai.ThinkingLevelMinimal,
	llmx.ThinkingLow:     genai.ThinkingLevelLow,
	llmx.ThinkingMedium:  genai.ThinkingLevelMedium,
	llmx.ThinkingHigh:    genai.ThinkingLevelHigh,
}

// thinkingConfig is the request's thinking level or budget, else the provider's, nil leaves the model's default
func (p *Provider) thinkingConfig(req llmx.GenerateRequest) *genai.ThinkingConfig {
	switch {
	case req.ThinkingLevel != "":
		return &genai.ThinkingConfig{ThinkingLevel: thinkingLevels[req.ThinkingLevel]}
	case req.ThinkingBudget != nil:
		return &genai.ThinkingConfig{ThinkingBudget: req.ThinkingBudget}
	case p.thinkingLevel != "":
		return &genai.ThinkingConfig{ThinkingLevel: thinkingLevels[p.thinkingLevel]}
	case p.thinkingBudget != nil:
		return &genai.ThinkingConfig{ThinkingBudget: p.thinkingBudget}
	default:
		return nil
	}
}

// generateConfig returns the generation configuration, using the named cache when there is one
func (p *Provider) generateConfig(req llmx.GenerateRequest) *genai.GenerateContentConfig {
	cfg := &genai.GenerateContentConfig{
		Temperature:     cmp.Or(req.Temperature, p.temperature),
		MaxOutputTokens: cmp.Or(req.MaxOutputTokens, p.maxOutputTokens),
		Tools:           functionTools(req.Tools),
		ThinkingConfig:  p.thinkingConfig(req),
	}

	if req.JSON || len(req.ResponseSchema) > 0 {
		cfg.ResponseMIMEType = httpsling.ContentTypeJSON
	}

	if len(req.ResponseSchema) > 0 {
		cfg.ResponseJsonSchema = req.ResponseSchema
	}

	if req.Cache != "" {
		cfg.CachedContent = req.Cache
	} else {
		cfg.SystemInstruction = p.systemContent(req.SystemInstruction)
	}

	return cfg
}
