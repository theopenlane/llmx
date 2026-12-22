package mock

import (
	"context"

	"github.com/theopenlane/llmx"
)

// Screener is a llmx.Screener that returns a fixed verdict and records what it screened
type Screener struct {
	// Verdict is returned for every part
	Verdict llmx.Verdict
	// Err fails Screen when set
	Err error
	// Screened are the parts Screen received, in order
	Screened []llmx.Part
}

var _ llmx.Screener = (*Screener)(nil)

// Screen records the part and returns the configured verdict
func (s *Screener) Screen(_ context.Context, part llmx.Part) (llmx.Verdict, error) {
	s.Screened = append(s.Screened, part)

	return s.Verdict, s.Err
}
