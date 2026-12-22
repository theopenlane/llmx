package mock_test

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/mock"
)

func TestScreener(t *testing.T) {
	t.Parallel()

	screener := &mock.Screener{Verdict: llmx.Verdict{Blocked: true}}

	verdict, err := screener.Screen(t.Context(), llmx.TextPart("text"))

	assert.NilError(t, err)
	assert.Check(t, verdict.Blocked)
	assert.Check(t, is.DeepEqual(screener.Screened, []llmx.Part{llmx.TextPart("text")}))
}
