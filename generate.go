package llmx

import (
	"context"
	"strings"
)

// Response is a whole generation collected from its stream
type Response struct {
	// Text is the full response text
	Text string
	// ToolCalls are the tool calls the model made, in order, empty when it answered with text only
	ToolCalls []ToolCall
	// FinishReason is why the model stopped generating
	FinishReason FinishReason
	// Usage is the token count the provider reported, nil when it reported none
	Usage *Usage
}

// Message returns the response as a model turn, to send back ahead of the tool results it asked for, so only call it when ToolCalls is not empty
func (r Response) Message() Message {
	parts := make([]Part, 0, len(r.ToolCalls)+1)

	if r.Text != "" {
		parts = append(parts, TextPart(r.Text))
	}

	for _, call := range r.ToolCalls {
		parts = append(parts, ToolCallPart(call))
	}

	return Message{Role: RoleModel, Parts: parts}
}

// Generate runs one generation and collects the stream into a single response
func Generate(ctx context.Context, generator Generator, req GenerateRequest) (Response, error) {
	var (
		text     strings.Builder
		response Response
	)

	for chunk, err := range generator.Stream(ctx, req) {
		if err != nil {
			return Response{}, err
		}

		text.WriteString(chunk.Text)

		response.ToolCalls = append(response.ToolCalls, chunk.ToolCalls...)

		if chunk.FinishReason != FinishUnknown {
			response.FinishReason = chunk.FinishReason
		}

		if chunk.Usage != nil {
			response.Usage = chunk.Usage
		}
	}

	response.Text = text.String()

	return response, nil
}
