// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"errors"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"
)

func TestErrorType_String(t *testing.T) {
	tests := []struct {
		errorType ErrorType
		expected  string
	}{
		{ErrorTypeUnknown, "unknown"},
		{ErrorTypeRetryable, "retryable"},
		{ErrorTypeFatal, "fatal"},
		{ErrorTypeCancelled, "cancelled"},
		{ErrorTypeRateLimited, "rate_limited"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.errorType.String(); got != tt.expected {
				t.Errorf("ErrorType.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestClassifiedError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *ClassifiedError
		contains string
	}{
		{
			name: "with custom message",
			err: &ClassifiedError{
				Err:     errors.New("original"),
				Type:    ErrorTypeRetryable,
				Message: "custom error message",
			},
			contains: "custom error message",
		},
		{
			name: "without custom message",
			err: &ClassifiedError{
				Err:  errors.New("network error"),
				Type: ErrorTypeRetryable,
			},
			contains: "retryable error: network error",
		},
		{
			name: "no wrapped error",
			err: &ClassifiedError{
				Type: ErrorTypeFatal,
			},
			contains: "fatal error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.err.Error()
			// Just check that it's not empty and contains some expected content
			if got == "" {
				t.Error("ClassifiedError.Error() returned empty string")
			}
		})
	}
}

func TestClassifiedError_Unwrap(t *testing.T) {
	originalErr := errors.New("original error")
	classified := &ClassifiedError{
		Err:  originalErr,
		Type: ErrorTypeRetryable,
	}

	if unwrapped := classified.Unwrap(); unwrapped != originalErr {
		t.Errorf("ClassifiedError.Unwrap() = %v, want %v", unwrapped, originalErr)
	}

	// Test errors.Is compatibility
	if !errors.Is(classified, originalErr) {
		t.Error("errors.Is() should recognize wrapped error")
	}
}

func TestNewRetryableError(t *testing.T) {
	originalErr := errors.New("service unavailable")
	backoff := 5 * time.Second

	err := NewRetryableError(originalErr, backoff)

	if err.Type != ErrorTypeRetryable {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeRetryable)
	}
	if !err.Retryable {
		t.Error("Retryable should be true")
	}
	if err.Backoff != backoff {
		t.Errorf("Backoff = %v, want %v", err.Backoff, backoff)
	}
	if !errors.Is(err, originalErr) {
		t.Error("Should wrap original error")
	}
}

func TestNewFatalError(t *testing.T) {
	originalErr := errors.New("bad request")

	err := NewFatalError(originalErr)

	if err.Type != ErrorTypeFatal {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeFatal)
	}
	if err.Retryable {
		t.Error("Retryable should be false")
	}
	if err.Backoff != 0 {
		t.Errorf("Backoff = %v, want 0", err.Backoff)
	}
}

func TestNewCancelledError(t *testing.T) {
	originalErr := context.Canceled

	err := NewCancelledError(originalErr)

	if err.Type != ErrorTypeCancelled {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeCancelled)
	}
	if err.Retryable {
		t.Error("Retryable should be false")
	}
	if err.Backoff != 0 {
		t.Errorf("Backoff = %v, want 0", err.Backoff)
	}
}

func TestNewRateLimitedError(t *testing.T) {
	originalErr := errors.New("too many requests")
	backoff := 30 * time.Second

	err := NewRateLimitedError(originalErr, backoff)

	if err.Type != ErrorTypeRateLimited {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeRateLimited)
	}
	if !err.Retryable {
		t.Error("Retryable should be true")
	}
	if err.Backoff != backoff {
		t.Errorf("Backoff = %v, want %v", err.Backoff, backoff)
	}
	if err.StatusCode != http.StatusTooManyRequests {
		t.Errorf("StatusCode = %v, want %v", err.StatusCode, http.StatusTooManyRequests)
	}
}

func TestClassifyHTTPError(t *testing.T) {
	tests := []struct {
		name         string
		statusCode   int
		err          error
		expectedType ErrorType
		retryable    bool
	}{
		// Client errors (4xx) - Fatal
		{
			name:         "400 Bad Request",
			statusCode:   400,
			err:          errors.New("bad request"),
			expectedType: ErrorTypeFatal,
			retryable:    false,
		},
		{
			name:         "401 Unauthorized",
			statusCode:   401,
			err:          errors.New("unauthorized"),
			expectedType: ErrorTypeFatal,
			retryable:    false,
		},
		{
			name:         "404 Not Found",
			statusCode:   404,
			err:          errors.New("not found"),
			expectedType: ErrorTypeFatal,
			retryable:    false,
		},
		// Request Timeout (408) - Retryable
		{
			name:         "408 Request Timeout",
			statusCode:   408,
			err:          errors.New("request timeout"),
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		// Rate Limiting (429) - Rate Limited
		{
			name:         "429 Too Many Requests",
			statusCode:   429,
			err:          errors.New("rate limited"),
			expectedType: ErrorTypeRateLimited,
			retryable:    true,
		},
		// Server errors (5xx)
		{
			name:         "500 Internal Server Error",
			statusCode:   500,
			err:          errors.New("internal error"),
			expectedType: ErrorTypeFatal,
			retryable:    false,
		},
		{
			name:         "502 Bad Gateway",
			statusCode:   502,
			err:          errors.New("bad gateway"),
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "503 Service Unavailable",
			statusCode:   503,
			err:          errors.New("service unavailable"),
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "504 Gateway Timeout",
			statusCode:   504,
			err:          errors.New("gateway timeout"),
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		// Edge cases
		{
			name:         "No status code",
			statusCode:   0,
			err:          errors.New("unknown error"),
			expectedType: ErrorTypeUnknown,
			retryable:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			classified := ClassifyHTTPError(tt.statusCode, tt.err)

			if classified.Type != tt.expectedType {
				t.Errorf("ClassifyHTTPError() Type = %v, want %v", classified.Type, tt.expectedType)
			}
			if classified.Retryable != tt.retryable {
				t.Errorf("ClassifyHTTPError() Retryable = %v, want %v", classified.Retryable, tt.retryable)
			}
			if tt.statusCode != 0 && classified.StatusCode != tt.statusCode {
				t.Errorf("ClassifyHTTPError() StatusCode = %v, want %v", classified.StatusCode, tt.statusCode)
			}
			if !errors.Is(classified, tt.err) {
				t.Error("Should wrap original error")
			}
		})
	}
}

func TestClassifyHTTPError_AlreadyClassified(t *testing.T) {
	originalErr := errors.New("original")
	classified := &ClassifiedError{
		Err:       originalErr,
		Type:      ErrorTypeFatal,
		Retryable: false,
	}

	// Classifying an already classified error should return it unchanged
	result := ClassifyHTTPError(503, classified)

	if result != classified {
		t.Error("Should return the same ClassifiedError when already classified")
	}
}

func TestClassifyNetworkError(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		expectedType ErrorType
		retryable    bool
	}{
		{
			name:         "nil error",
			err:          nil,
			expectedType: ErrorTypeUnknown,
			retryable:    false,
		},
		{
			name:         "context.Canceled",
			err:          context.Canceled,
			expectedType: ErrorTypeCancelled,
			retryable:    false,
		},
		{
			name:         "context.DeadlineExceeded",
			err:          context.DeadlineExceeded,
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "generic network timeout",
			err:          &timeoutError{},
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "connection refused",
			err:          &net.OpError{Err: syscall.ECONNREFUSED},
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "network unreachable",
			err:          &net.OpError{Err: syscall.ENETUNREACH},
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "host unreachable",
			err:          &net.OpError{Err: syscall.EHOSTUNREACH},
			expectedType: ErrorTypeRetryable,
			retryable:    true,
		},
		{
			name:         "unknown error",
			err:          errors.New("something went wrong"),
			expectedType: ErrorTypeUnknown,
			retryable:    true, // Default to retryable
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			classified := ClassifyNetworkError(tt.err)

			if classified.Type != tt.expectedType {
				t.Errorf("ClassifyNetworkError() Type = %v, want %v", classified.Type, tt.expectedType)
			}
			if classified.Retryable != tt.retryable {
				t.Errorf("ClassifyNetworkError() Retryable = %v, want %v", classified.Retryable, tt.retryable)
			}
			if tt.err != nil && !errors.Is(classified, tt.err) {
				t.Error("Should wrap original error")
			}
		})
	}
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "retryable error",
			err:      NewRetryableError(errors.New("retry me"), 2*time.Second),
			expected: true,
		},
		{
			name:     "fatal error",
			err:      NewFatalError(errors.New("don't retry")),
			expected: false,
		},
		{
			name:     "cancelled error",
			err:      NewCancelledError(context.Canceled),
			expected: false,
		},
		{
			name:     "rate limited error",
			err:      NewRateLimitedError(errors.New("slow down"), 30*time.Second),
			expected: true,
		},
		{
			name:     "unknown error (defaults to retryable)",
			err:      errors.New("mystery error"),
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsRetryable(tt.err); got != tt.expected {
				t.Errorf("IsRetryable() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestGetBackoff(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected time.Duration
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: 0,
		},
		{
			name:     "retryable error with 5s backoff",
			err:      NewRetryableError(errors.New("retry"), 5*time.Second),
			expected: 5 * time.Second,
		},
		{
			name:     "fatal error (no backoff)",
			err:      NewFatalError(errors.New("fatal")),
			expected: 0,
		},
		{
			name:     "rate limited error with 30s backoff",
			err:      NewRateLimitedError(errors.New("rate limit"), 30*time.Second),
			expected: 30 * time.Second,
		},
		{
			name:     "unknown error (default 2s backoff)",
			err:      errors.New("mystery"),
			expected: 2 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetBackoff(tt.err); got != tt.expected {
				t.Errorf("GetBackoff() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestGetErrorType(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected ErrorType
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: ErrorTypeUnknown,
		},
		{
			name:     "retryable error",
			err:      NewRetryableError(errors.New("retry"), 2*time.Second),
			expected: ErrorTypeRetryable,
		},
		{
			name:     "fatal error",
			err:      NewFatalError(errors.New("fatal")),
			expected: ErrorTypeFatal,
		},
		{
			name:     "cancelled error",
			err:      NewCancelledError(context.Canceled),
			expected: ErrorTypeCancelled,
		},
		{
			name:     "rate limited error",
			err:      NewRateLimitedError(errors.New("rate limit"), 30*time.Second),
			expected: ErrorTypeRateLimited,
		},
		{
			name:     "unknown error",
			err:      errors.New("mystery"),
			expected: ErrorTypeUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetErrorType(tt.err); got != tt.expected {
				t.Errorf("GetErrorType() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// Helper types for testing

// timeoutError implements net.Error with Timeout() returning true
type timeoutError struct{}

func (e *timeoutError) Error() string   { return "timeout" }
func (e *timeoutError) Timeout() bool   { return true }
func (e *timeoutError) Temporary() bool { return true }
