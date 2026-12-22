package gemini

import "errors"

var (
	// ErrConfigInvalid is returned when the config lacks an api key, or a project and location on Vertex AI
	ErrConfigInvalid = errors.New("gemini: api key, or project and location for vertex, are required")
	// ErrPromptBlocked is returned when Gemini refuses the prompt outright and sends no response
	ErrPromptBlocked = errors.New("gemini: prompt blocked")
	// ErrForeignDocument is returned when a request carries a document uploaded through another provider
	ErrForeignDocument = errors.New("gemini: document was not uploaded through this provider")
	// ErrDocumentTooLarge is returned when a document sent inline on Vertex AI is over the inline size limit
	ErrDocumentTooLarge = errors.New("gemini: document is too large to send inline")
	// ErrUploadFailed is returned when the Gemini files api could not process an uploaded document
	ErrUploadFailed = errors.New("gemini: uploaded file failed processing")
)
