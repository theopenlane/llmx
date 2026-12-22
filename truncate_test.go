package llmx_test

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

func TestTruncate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		limit    int
		expected string
	}{
		{name: "short text unchanged", text: "abc", limit: 5, expected: "abc"},
		{name: "cuts at a line break", text: "first line\nsecond line", limit: 15, expected: "first line\n…"},
		{name: "cuts mid line without a break", text: "abcdefgh", limit: 4, expected: "abcd\n…"},
		{name: "closes a code block it cuts into", text: "intro\n```go\nx := 1\ny := 2\n```", limit: 20, expected: "intro\n```go\nx := 1\n```\n…"},
		{name: "zero limit", text: "abc", limit: 0, expected: ""},
		{name: "negative limit", text: "abc", limit: -1, expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.Equal(llmx.Truncate(tt.text, tt.limit), tt.expected))
		})
	}
}
