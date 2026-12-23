package aisearch

import "errors"

var (
	// ErrConfigInvalid is returned when the config is missing the account id, api key, or instance
	ErrConfigInvalid = errors.New("aisearch: account id, api key, and instance are required")
	// ErrMatchThresholdInvalid is returned when the match threshold is outside 0 to 1
	ErrMatchThresholdInvalid = errors.New("aisearch: match threshold must be from 0 to 1")
	// ErrRetrieveFailed is returned when the search request failed
	ErrRetrieveFailed = errors.New("aisearch: search request failed")
)
