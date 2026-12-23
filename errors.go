package llmx

import "errors"

var (
	// ErrUnsupportedPart is returned when a provider cannot send a part of the given kind
	ErrUnsupportedPart = errors.New("llmx: part kind not supported by this provider")
	// ErrSystemWithCache is returned when a request overrides the system instruction while naming a cache that holds one
	ErrSystemWithCache = errors.New("llmx: system instruction cannot be overridden on a cached request")
	// ErrToolsWithCache is returned when a request offers tools while naming a cache, set them on the CacheRequest instead
	ErrToolsWithCache = errors.New("llmx: tools cannot be offered on a cached request")
	// ErrToolsUnsupported is returned when a request offers tools to a provider that cannot call them
	ErrToolsUnsupported = errors.New("llmx: tool calling not supported by this provider")
	// ErrToolPayload is returned when a tool call's arguments or a tool result's content is not valid json
	ErrToolPayload = errors.New("llmx: tool arguments or result are not valid json")
	// ErrSchemaInvalid is returned when a response schema or a tool's parameters are not valid json
	ErrSchemaInvalid = errors.New("llmx: response schema or tool parameters are not valid json")
	// ErrThinkingUnsupported is returned when a request sets a thinking budget or level on a provider that cannot apply one
	ErrThinkingUnsupported = errors.New("llmx: thinking not supported by this provider")
	// ErrThinkingLevelInvalid is returned when a thinking level is not one of ThinkingLevels
	ErrThinkingLevelInvalid = errors.New("llmx: unknown thinking level")
	// ErrThinkingConflict is returned when a request sets both a thinking budget and a thinking level
	ErrThinkingConflict = errors.New("llmx: set a thinking budget or a thinking level, not both")
)

// permanentErrors are the llmx errors no retry can fix, because the request itself is wrong
var permanentErrors = []error{
	ErrUnsupportedPart,
	ErrSystemWithCache,
	ErrToolsWithCache,
	ErrToolsUnsupported,
	ErrToolPayload,
	ErrSchemaInvalid,
	ErrThinkingUnsupported,
	ErrThinkingLevelInvalid,
	ErrThinkingConflict,
}
