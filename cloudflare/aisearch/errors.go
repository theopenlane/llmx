package aisearch

import "errors"

var (
	// ErrConfigInvalid is returned when the config is missing the account id, api key, or instance
	ErrConfigInvalid = errors.New("aisearch: account id, api key, and instance are required")
	// ErrRetrieveFailed is returned when the search request failed
	ErrRetrieveFailed = errors.New("aisearch: search request failed")
)
