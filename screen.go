package llmx

import "context"

// Screener checks untrusted content before any provider receives it
type Screener interface {
	// Screen reports which filters matched the part, a text part or a bytes part of a supported mime type
	Screen(ctx context.Context, part Part) (Verdict, error)
}

// Verdict is the outcome of screening one part
type Verdict struct {
	// Blocked is true when a filter that must stop the part reaching a model matched
	Blocked bool
	// Filters names the matched filters that stop the part
	Filters []string
	// Reported names matched filters that do not stop the part, such as sensitive data the caller handles by policy
	Reported []string
	// Skipped names blocking filters that did not run, so the caller decides whether an unscreened part is acceptable
	// a screener that splits a part may list a filter in both Filters and Skipped when it ran on some pieces only
	Skipped []string
}
