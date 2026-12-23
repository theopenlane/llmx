package llmx_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

var errProviderSentinel = errors.New("provider: bad request")

func TestRetryableStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		statusCode int
		expected   bool
	}{
		{statusCode: http.StatusRequestTimeout, expected: true},
		{statusCode: http.StatusTooManyRequests, expected: true},
		{statusCode: http.StatusInternalServerError, expected: true},
		{statusCode: http.StatusBadGateway, expected: true},
		{statusCode: http.StatusServiceUnavailable, expected: true},
		{statusCode: http.StatusGatewayTimeout, expected: true},
		{statusCode: http.StatusBadRequest},
		{statusCode: http.StatusNotFound},
		{statusCode: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.statusCode), func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.Equal(llmx.RetryableStatus(tt.statusCode), tt.expected))
		})
	}
}

func TestContextDone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "canceled", err: context.Canceled, expected: true},
		{name: "deadline", err: context.DeadlineExceeded, expected: true},
		{name: "wrapped", err: fmt.Errorf("request failed: %w", context.Canceled), expected: true},
		{name: "other", err: errors.New("connection reset")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.Equal(llmx.ContextDone(tt.err), tt.expected))
		})
	}
}

func TestPermanent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "context done", err: context.Canceled, expected: true},
		{name: "llmx request error", err: fmt.Errorf("wrapped: %w", llmx.ErrSchemaInvalid), expected: true},
		{name: "tool payload", err: llmx.ErrToolPayload, expected: true},
		{name: "thinking unsupported", err: llmx.ErrThinkingUnsupported, expected: true},
		{name: "thinking level invalid", err: llmx.ErrThinkingLevelInvalid, expected: true},
		{name: "thinking conflict", err: llmx.ErrThinkingConflict, expected: true},
		{name: "provider sentinel", err: fmt.Errorf("wrapped: %w", errProviderSentinel), expected: true},
		{name: "transport failure", err: errors.New("connection reset")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.Equal(llmx.Permanent(tt.err, errProviderSentinel), tt.expected))
		})
	}
}
