package vertexrag

import "errors"

var (
	// ErrCorpusInvalid is returned when the corpus is not a full resource name
	ErrCorpusInvalid = errors.New("vertexrag: corpus must be projects/<project>/locations/<location>/ragCorpora/<corpus>")
	// ErrRetrieveFailed is returned when the retrieve request failed
	ErrRetrieveFailed = errors.New("vertexrag: retrieve request failed")
)
