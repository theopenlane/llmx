package mock

import (
	"context"

	"github.com/theopenlane/llmx"
)

var _ llmx.Retriever = (*Retriever)(nil)

// Retriever is a llmx.Retriever that returns canned passages and records every request
type Retriever struct {
	// Passages are what Retrieve returns
	Passages []llmx.Passage
	// Err fails Retrieve when set
	Err error

	// Requests are the retrieve requests received, in order
	Requests []llmx.RetrieveRequest
}

// Retrieve records the request and returns the configured passages or error
func (r *Retriever) Retrieve(_ context.Context, req llmx.RetrieveRequest) ([]llmx.Passage, error) {
	r.Requests = append(r.Requests, req)

	if r.Err != nil {
		return nil, r.Err
	}

	return r.Passages, nil
}
