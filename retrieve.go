package llmx

import "context"

// RetrieveRequest is a query against a retrieval corpus
type RetrieveRequest struct {
	// Query is the text passages are matched against
	Query string
	// TopK caps how many passages come back, 0 keeps the retriever's default
	TopK int
}

// Passage is one piece of a corpus that matched a query
type Passage struct {
	// Text is the passage's content
	Text string
	// SourceURI is where the passage came from, such as a gs:// object, empty when the corpus does not say
	SourceURI string
	// SourceName is the source's display name, empty when the corpus does not say
	SourceName string
	// Score is the retriever's relevance score, its meaning depends on the retriever, nil when it reports none
	Score *float64
}

// Retriever finds the passages of a corpus that match a query, for grounding a generation
type Retriever interface {
	// Retrieve returns the best matching passages, most relevant first
	Retrieve(ctx context.Context, req RetrieveRequest) ([]Passage, error)
}
