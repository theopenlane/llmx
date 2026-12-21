package mock

import (
	"context"

	"github.com/theopenlane/llmx"
)

// Screener is a llmx.Screener and llmx.TextScreener that returns a fixed verdict and records what it screened
type Screener struct {
	// Verdict is returned for every document
	Verdict llmx.Verdict
	// Err fails Screen when set
	Err error
	// Screened are the documents Screen received, in order
	Screened [][]byte
	// ScreenedText are the texts ScreenText received, in order
	ScreenedText []string
}

var (
	_ llmx.Screener     = (*Screener)(nil)
	_ llmx.TextScreener = (*Screener)(nil)
)

// Screen records the document and returns the configured verdict
func (s *Screener) Screen(_ context.Context, pdf []byte) (llmx.Verdict, error) {
	s.Screened = append(s.Screened, pdf)

	return s.Verdict, s.Err
}

// ScreenText records the text and returns the configured verdict
func (s *Screener) ScreenText(_ context.Context, text string) (llmx.Verdict, error) {
	s.ScreenedText = append(s.ScreenedText, text)

	return s.Verdict, s.Err
}
