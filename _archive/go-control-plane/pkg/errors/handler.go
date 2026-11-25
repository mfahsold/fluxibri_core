// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package errors

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// ErrorHandler is an HTTP middleware that catches errors and returns RFC 7807-formatted responses.
type ErrorHandler struct {
	// IncludeStackTrace includes stack traces in error responses (for development only)
	IncludeStackTrace bool
	// Logger is optional; if nil, errors are not logged
	Logger func(msg string, args ...interface{})
}

// WriteError writes an RFC 7807 error response to w.
// It sets the correct Content-Type header and marshals the problem as JSON.
func (eh *ErrorHandler) WriteError(w http.ResponseWriter, prob *Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(prob.Status)

	if err := json.NewEncoder(w).Encode(prob); err != nil && eh.Logger != nil {
		eh.Logger("failed to encode error response: %v", err)
	}
}

// Handle returns a handler that wraps the given handler and catches panics/errors.
// It converts them to RFC 7807 responses.
func (eh *ErrorHandler) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Catch panics
		defer func() {
			if rec := recover(); rec != nil {
				if eh.Logger != nil {
					eh.Logger("panic in handler: %v", rec)
				}
				prob := InternalServerError().
					WithDetail("Internal server error").
					WithInstance(r.URL.Path)
				eh.WriteError(w, prob)
			}
		}()

		// Call the wrapped handler
		next(w, r)
	}
}

// HTTPStatusToProblem maps an HTTP status code to a suitable problem type and title.
func HTTPStatusToProblem(status int) *Problem {
	switch status {
	case http.StatusBadRequest:
		return BadRequest()
	case http.StatusUnauthorized:
		return Unauthorized()
	case http.StatusNotFound:
		return NotFound()
	case http.StatusTooManyRequests:
		return TooManyRequests()
	case http.StatusServiceUnavailable:
		return ServiceUnavailable()
	case http.StatusInternalServerError:
		return InternalServerError()
	default:
		// Generic mapping for other status codes
		return NewProblem(status, fmt.Sprintf("http-%d", status),
			http.StatusText(status))
	}
}

// ParseErrorFromBackend extracts error information from backend responses
// and converts them to RFC 7807 format.
//
// This is used when LocalAI, Ollama, or other backends return errors.
// We map their error format to RFC 7807.
func ParseErrorFromBackend(backendErr error, backendName string) *Problem {
	if backendErr == nil {
		return InternalServerError().
			WithDetail("Unknown error from backend")
	}

	errMsg := backendErr.Error()

	// Map common backend errors to RFC 7807
	switch {
	case strings.Contains(errMsg, "timeout") || strings.Contains(errMsg, "deadline"):
		return ServiceUnavailable().
			WithDetailf("Backend %q timeout: %v", backendName, errMsg).
			WithInstance("/v1/chat/completions")

	case strings.Contains(errMsg, "not found") || strings.Contains(errMsg, "404"):
		return NotFound().
			WithDetailf("Model not found on backend %q", backendName).
			WithInstance("/v1/chat/completions")

	case strings.Contains(errMsg, "connection") || strings.Contains(errMsg, "dial"):
		return ServiceUnavailable().
			WithDetailf("Cannot connect to backend %q: %v", backendName, errMsg).
			WithInstance("/v1/chat/completions")

	case strings.Contains(errMsg, "rate") || strings.Contains(errMsg, "limit"):
		return TooManyRequests().
			WithDetailf("Backend %q is rate limiting", backendName).
			WithInstance("/v1/chat/completions")

	default:
		return InternalServerError().
			WithDetailf("Error from backend %q: %v", backendName, errMsg).
			WithInstance("/v1/chat/completions")
	}
}
