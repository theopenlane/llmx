package llmx

import "encoding/json"

// Tool is a function the model may call, offered on a GenerateRequest
type Tool struct {
	// Name is how the model refers to the tool
	Name string
	// Description tells the model what the tool does and when to call it
	Description string
	// Parameters is a json schema document of the tool's arguments, empty for a tool that takes none
	Parameters json.RawMessage
}

// ToolCall is the model asking to run a tool
type ToolCall struct {
	// ID pairs the call with its result, empty when the provider assigns none
	ID string
	// Name is the tool to run
	Name string
	// Arguments is the json object of arguments the model chose
	Arguments json.RawMessage
	// Signature is provider state that must go back with the call, such as Gemini's thought signature
	Signature []byte
}

// ToolResult is the outcome of a tool call, sent back so the model can continue
type ToolResult struct {
	// ID is the ID of the call this answers
	ID string
	// Name is the tool that ran
	Name string
	// Content is the tool's json result, or a json description of its error
	Content json.RawMessage
	// IsError marks a result that reports the tool failed
	IsError bool
}

// ToolCallPart returns a part holding a tool call, for replaying a model turn
func ToolCallPart(call ToolCall) Part {
	return Part{Kind: PartToolCall, ToolCall: &call}
}

// ToolResultPart returns a part holding a tool result
func ToolResultPart(result ToolResult) Part {
	return Part{Kind: PartToolResult, ToolResult: &result}
}

// ToolResultMessage returns a caller message answering the model's tool calls
func ToolResultMessage(results ...ToolResult) Message {
	parts := make([]Part, 0, len(results))
	for _, result := range results {
		parts = append(parts, ToolResultPart(result))
	}

	return Message{Role: RoleUser, Parts: parts}
}
