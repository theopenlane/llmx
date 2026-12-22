package llmx

import (
	"context"
	"errors"
	"net/http"

	"github.com/samber/lo"
)

// retryableStatusCodes are the http statuses every provider treats as transient
var retryableStatusCodes = map[int]struct{}{
	http.StatusRequestTimeout:      {},
	http.StatusTooManyRequests:     {},
	http.StatusInternalServerError: {},
	http.StatusBadGateway:          {},
	http.StatusServiceUnavailable:  {},
	http.StatusGatewayTimeout:      {},
}

// RetryableStatus reports whether an http status is transient and worth re-requesting
func RetryableStatus(statusCode int) bool {
	_, ok := retryableStatusCodes[statusCode]

	return ok
}

// ContextDone reports whether the error is a cancelled or expired context, which is never worth retrying
func ContextDone(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// Permanent reports whether no retry can fix the error: a done context, an llmx request error, or one of the provider's own sentinels
func Permanent(err error, sentinels ...error) bool {
	return ContextDone(err) || isAny(err, permanentErrors) || isAny(err, sentinels)
}

// isAny reports whether err matches any of the sentinels
func isAny(err error, sentinels []error) bool {
	return lo.ContainsBy(sentinels, func(sentinel error) bool { return errors.Is(err, sentinel) })
}
