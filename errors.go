package llmx

import "errors"

var (
	// ErrUnsupportedPart is returned when a provider cannot send a part of the given kind
	ErrUnsupportedPart = errors.New("llmx: part kind not supported by this provider")
	// ErrSystemWithCache is returned when a request overrides the system instruction while naming a cache that holds one
	ErrSystemWithCache = errors.New("llmx: system instruction cannot be overridden on a cached request")
	// ErrToolsWithCache is returned when a request offers tools while naming a cache, which must hold them instead
	ErrToolsWithCache = errors.New("llmx: tools cannot be offered on a cached request")
	// ErrToolsUnsupported is returned when a request offers tools to a provider that cannot call them
	ErrToolsUnsupported = errors.New("llmx: tool calling not supported by this provider")
	// ErrToolPayload is returned when a tool call's arguments or a tool result's content is not valid json
	ErrToolPayload = errors.New("llmx: tool arguments or result are not valid json")
)
