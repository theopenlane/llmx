package mock

import "github.com/theopenlane/llmx"

// chunkStream is one Stream call's chunks and the error that ends it
type chunkStream struct {
	chunks []llmx.Chunk
	err    error
}

// yieldChunks walks the chunks and ends on the error
func (s chunkStream) yieldChunks(yield func(llmx.Chunk, error) bool) {
	for _, chunk := range s.chunks {
		if !yield(chunk, nil) {
			return
		}
	}

	if s.err != nil {
		yield(llmx.Chunk{}, s.err)
	}
}
