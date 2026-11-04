package helps

import (
	"net/http"
	"strconv"
)

// ApplyZAIStartConcurrency only sends local scheduler controls to the loopback bridge.
func ApplyZAIStartConcurrency(r *http.Request, limit int) {
	if r == nil || r.URL == nil || r.Header.Get("X-Device-Mid") == "" {
		return
	}
	host := r.URL.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return
	}
	if limit < 1 || limit > 8 {
		limit = 1
	}
	r.Header.Set("X-ZCode-Account-Concurrency", strconv.Itoa(limit))
}

// ClaudeStreamErrorStatus maps protocol error events to retryable HTTP status classes.
func ClaudeStreamErrorStatus(kind string) int {
	switch kind {
	case "rate_limit_error":
		return http.StatusTooManyRequests
	case "authentication_error":
		return http.StatusUnauthorized
	case "permission_error":
		return http.StatusForbidden
	case "invalid_request_error":
		return http.StatusBadRequest
	case "overloaded_error":
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadGateway
	}
}
