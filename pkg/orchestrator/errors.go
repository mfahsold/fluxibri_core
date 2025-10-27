// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides error classification for intelligent retry and circuit breaker logic.
//
// This file implements error classification to distinguish between:
//   - Retryable errors (temporary failures like 503, timeouts)
//   - Fatal errors (permanent failures like 400, 404)
//   - Cancelled operations (context.Canceled)
//   - Rate limited errors (429 Too Many Requests)
//
// Error classification enables:
//   - Circuit breakers to make intelligent open/close decisions
//   - Retry logic to know when to retry vs give up
//   - Better error messages for users
//   - Metrics tracking by error type

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"
)

// ErrorType classifies errors for retry and circuit breaker logic
type ErrorType int

const (
	// ErrorTypeUnknown represents an unclassified error (default to retryable for safety)
	ErrorTypeUnknown ErrorType = iota

	// ErrorTypeRetryable represents temporary failures that should be retried
	// Examples: 503 Service Unavailable, connection refused, timeout
	ErrorTypeRetryable

	// ErrorTypeFatal represents permanent failures that should not be retried
	// Examples: 400 Bad Request, 401 Unauthorized, 404 Not Found, invalid input
	ErrorTypeFatal

	// ErrorTypeCancelled represents user or context cancellation
	// Examples: context.Canceled, user abort
	ErrorTypeCancelled

	// ErrorTypeRateLimited represents rate limiting (429 Too Many Requests)
	// Should be retried with exponential backoff
	ErrorTypeRateLimited
)

// String returns the string representation of ErrorType
func (e ErrorType) String() string {
	switch e {
	case ErrorTypeUnknown:
		return "unknown"
	case ErrorTypeRetryable:
		return "retryable"
	case ErrorTypeFatal:
		return "fatal"
	case ErrorTypeCancelled:
		return "cancelled"
	case ErrorTypeRateLimited:
		return "rate_limited"
	default:
		return fmt.Sprintf("ErrorType(%d)", e)
	}
}

// ClassifiedError wraps an error with classification metadata
type ClassifiedError struct {
	Err        error         // Original error
	Type       ErrorType     // Error classification
	StatusCode int           // HTTP status code if applicable (0 if not HTTP)
	Retryable  bool          // Whether this error should be retried
	Backoff    time.Duration // Suggested backoff duration for retry
	Message    string        // Human-readable message
}

// Error implements the error interface
func (e *ClassifiedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return fmt.Sprintf("%s error: %v", e.Type, e.Err)
	}
	return fmt.Sprintf("%s error", e.Type)
}

// Unwrap returns the wrapped error for errors.Is and errors.As
func (e *ClassifiedError) Unwrap() error {
	return e.Err
}

// NewRetryableError creates a retryable error with suggested backoff
func NewRetryableError(err error, backoff time.Duration) *ClassifiedError {
	return &ClassifiedError{
		Err:       err,
		Type:      ErrorTypeRetryable,
		Retryable: true,
		Backoff:   backoff,
		Message:   fmt.Sprintf("retryable error (backoff %s): %v", backoff, err),
	}
}

// NewFatalError creates a fatal error that should not be retried
func NewFatalError(err error) *ClassifiedError {
	return &ClassifiedError{
		Err:       err,
		Type:      ErrorTypeFatal,
		Retryable: false,
		Backoff:   0,
		Message:   fmt.Sprintf("fatal error: %v", err),
	}
}

// NewCancelledError creates a cancelled error
func NewCancelledError(err error) *ClassifiedError {
	return &ClassifiedError{
		Err:       err,
		Type:      ErrorTypeCancelled,
		Retryable: false,
		Backoff:   0,
		Message:   "operation cancelled",
	}
}

// NewRateLimitedError creates a rate limited error with backoff
func NewRateLimitedError(err error, backoff time.Duration) *ClassifiedError {
	return &ClassifiedError{
		Err:        err,
		Type:       ErrorTypeRateLimited,
		StatusCode: http.StatusTooManyRequests,
		Retryable:  true,
		Backoff:    backoff,
		Message:    fmt.Sprintf("rate limited (backoff %s): %v", backoff, err),
	}
}

// ClassifyHTTPError classifies an HTTP error based on status code
//
// Classification rules:
//   - 400-499 (except 408, 429): Fatal (client error, won't fix by retrying)
//   - 408 Request Timeout: Retryable (temporary timeout)
//   - 429 Too Many Requests: Rate limited (backoff 30s)
//   - 500 Internal Server Error: Fatal (server bug, won't fix by retrying)
//   - 502 Bad Gateway: Retryable (upstream issue, might recover)
//   - 503 Service Unavailable: Retryable (temporary overload)
//   - 504 Gateway Timeout: Retryable (temporary timeout)
func ClassifyHTTPError(statusCode int, err error) *ClassifiedError {
	// If err is already a ClassifiedError, return it
	var classified *ClassifiedError
	if errors.As(err, &classified) {
		return classified
	}

	// Default backoff for retryable errors
	defaultBackoff := 2 * time.Second

	switch {
	case statusCode == 0:
		// No status code, classify based on error content
		return ClassifyNetworkError(err)

	case statusCode == http.StatusRequestTimeout: // 408
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeRetryable,
			StatusCode: statusCode,
			Retryable:  true,
			Backoff:    defaultBackoff,
			Message:    fmt.Sprintf("request timeout (HTTP %d)", statusCode),
		}

	case statusCode == http.StatusTooManyRequests: // 429
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeRateLimited,
			StatusCode: statusCode,
			Retryable:  true,
			Backoff:    30 * time.Second, // Longer backoff for rate limiting
			Message:    fmt.Sprintf("rate limited (HTTP %d)", statusCode),
		}

	case statusCode >= 400 && statusCode < 500:
		// Client errors (4xx) are fatal - won't fix by retrying
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeFatal,
			StatusCode: statusCode,
			Retryable:  false,
			Backoff:    0,
			Message:    fmt.Sprintf("client error (HTTP %d)", statusCode),
		}

	case statusCode == http.StatusInternalServerError: // 500
		// Internal server errors are often bugs, not transient issues
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeFatal,
			StatusCode: statusCode,
			Retryable:  false,
			Backoff:    0,
			Message:    "internal server error (HTTP 500)",
		}

	case statusCode == http.StatusBadGateway: // 502
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeRetryable,
			StatusCode: statusCode,
			Retryable:  true,
			Backoff:    defaultBackoff,
			Message:    "bad gateway (HTTP 502) - upstream service issue",
		}

	case statusCode == http.StatusServiceUnavailable: // 503
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeRetryable,
			StatusCode: statusCode,
			Retryable:  true,
			Backoff:    defaultBackoff,
			Message:    "service unavailable (HTTP 503) - temporary overload",
		}

	case statusCode == http.StatusGatewayTimeout: // 504
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeRetryable,
			StatusCode: statusCode,
			Retryable:  true,
			Backoff:    defaultBackoff,
			Message:    "gateway timeout (HTTP 504) - upstream timeout",
		}

	case statusCode >= 500:
		// Other 5xx errors are retryable (server might recover)
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeRetryable,
			StatusCode: statusCode,
			Retryable:  true,
			Backoff:    defaultBackoff,
			Message:    fmt.Sprintf("server error (HTTP %d)", statusCode),
		}

	default:
		// 1xx, 2xx, 3xx are not errors
		return &ClassifiedError{
			Err:        err,
			Type:       ErrorTypeUnknown,
			StatusCode: statusCode,
			Retryable:  false,
			Backoff:    0,
			Message:    fmt.Sprintf("unexpected status (HTTP %d)", statusCode),
		}
	}
}

// ClassifyNetworkError classifies network-level errors
//
// Classification rules:
//   - context.Canceled: Cancelled (user abort)
//   - context.DeadlineExceeded: Retryable (timeout)
//   - connection refused: Retryable (service might recover)
//   - DNS errors: Retryable (transient DNS issues)
//   - network unreachable: Retryable (temporary network issue)
//   - Other errors: Unknown (default to retryable for safety)
func ClassifyNetworkError(err error) *ClassifiedError {
	if err == nil {
		return &ClassifiedError{
			Err:       nil,
			Type:      ErrorTypeUnknown,
			Retryable: false,
		}
	}

	// Check for context cancellation
	if errors.Is(err, context.Canceled) {
		return &ClassifiedError{
			Err:       err,
			Type:      ErrorTypeCancelled,
			Retryable: false,
			Backoff:   0,
			Message:   "operation cancelled by user or context",
		}
	}

	// Check for context timeout
	if errors.Is(err, context.DeadlineExceeded) {
		return &ClassifiedError{
			Err:       err,
			Type:      ErrorTypeRetryable,
			Retryable: true,
			Backoff:   2 * time.Second,
			Message:   "operation timed out (context deadline exceeded)",
		}
	}

	// Check for network errors
	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return &ClassifiedError{
				Err:       err,
				Type:      ErrorTypeRetryable,
				Retryable: true,
				Backoff:   2 * time.Second,
				Message:   "network timeout",
			}
		}
		// Other network errors are retryable (might be temporary)
		return &ClassifiedError{
			Err:       err,
			Type:      ErrorTypeRetryable,
			Retryable: true,
			Backoff:   2 * time.Second,
			Message:   fmt.Sprintf("network error: %v", err),
		}
	}

	// Check for syscall errors (connection refused, etc.)
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		var syscallErr *syscall.Errno
		if errors.As(opErr.Err, &syscallErr) {
			switch *syscallErr {
			case syscall.ECONNREFUSED:
				return &ClassifiedError{
					Err:       err,
					Type:      ErrorTypeRetryable,
					Retryable: true,
					Backoff:   2 * time.Second,
					Message:   "connection refused - service may be starting",
				}
			case syscall.ENETUNREACH:
				return &ClassifiedError{
					Err:       err,
					Type:      ErrorTypeRetryable,
					Retryable: true,
					Backoff:   5 * time.Second,
					Message:   "network unreachable - temporary network issue",
				}
			case syscall.EHOSTUNREACH:
				return &ClassifiedError{
					Err:       err,
					Type:      ErrorTypeRetryable,
					Retryable: true,
					Backoff:   5 * time.Second,
					Message:   "host unreachable - temporary network issue",
				}
			}
		}
	}

	// Unknown error - default to retryable for safety
	return &ClassifiedError{
		Err:       err,
		Type:      ErrorTypeUnknown,
		Retryable: true, // Be conservative: retry unless we know it's fatal
		Backoff:   2 * time.Second,
		Message:   fmt.Sprintf("unknown error (defaulting to retryable): %v", err),
	}
}

// IsRetryable checks if an error is retryable
func IsRetryable(err error) bool {
	if err == nil {
		return false
	}

	var classified *ClassifiedError
	if errors.As(err, &classified) {
		return classified.Retryable
	}

	// Unknown errors default to retryable (conservative approach)
	return true
}

// GetBackoff returns the suggested backoff duration for an error
func GetBackoff(err error) time.Duration {
	if err == nil {
		return 0
	}

	var classified *ClassifiedError
	if errors.As(err, &classified) {
		return classified.Backoff
	}

	// Default backoff for unknown errors
	return 2 * time.Second
}

// GetErrorType returns the ErrorType of an error
func GetErrorType(err error) ErrorType {
	if err == nil {
		return ErrorTypeUnknown
	}

	var classified *ClassifiedError
	if errors.As(err, &classified) {
		return classified.Type
	}

	return ErrorTypeUnknown
}

// MapLLMDError maps llm-d HTTP errors to orchestrator-specific errors.
//
// This function translates HTTP status codes from llm-d Gateway into
// Fluxibri orchestrator errors with appropriate retry/fallback semantics.
//
// # Error Mapping
//
// Retryable errors (should retry or cascade to next tier):
//   - 429 Too Many Requests → "rate limited (tier overloaded, try fallback)"
//   - 503 Service Unavailable → "service unavailable (InferencePool down)"
//   - 502 Bad Gateway → "gateway error (vLLM pod crash?)"
//
// Fatal errors (should not retry):
//   - 404 Not Found → "model not found (check tier config)"
//   - 400 Bad Request → "invalid request (check prompt/parameters)"
//   - 401 Unauthorized → "unauthorized (check API key)"
//   - 403 Forbidden → "forbidden (insufficient permissions)"
//
// Unknown errors:
//   - Other HTTP status codes → "llm-d HTTP {status}: {error}"
//   - Non-HTTP errors → wrapped as-is
//
// # Usage with Cascade Fallback
//
// The shouldFallback() function in llmd_stream.go uses these errors
// to determine if tier escalation should occur:
//
//	err := s.generateStreamLLMD(ctx, tier, req, stream)
//	if shouldFallback(err) && tier != TierBig {
//	    logging.Logger.Sugar().Warnw("Tier overloaded, cascading up",
//	        "tier", tier.String(),
//	        "next_tier", tier.NextUp().String(),
//	    )
//	    err = s.generateStreamLLMD(ctx, tier.NextUp(), req, stream)
//	}
//
// # Error Unwrapping
//
// All errors are wrapped with context information using fmt.Errorf("%w")
// to preserve error chains for errors.Is() and errors.As() checks.
//
// Parameters:
//   - err: Error from llm-d Gateway (HTTP or stream error)
//
// Returns:
//   - error: Mapped error with descriptive message and wrapped original error
//
// Example:
//
//	err := llmdClient.CompletionsStream(ctx, endpoint, req)
//	if err != nil {
//	    mappedErr := MapLLMDError(err)
//	    // mappedErr contains user-friendly message + original error chain
//	    return mappedErr
//	}
func MapLLMDError(err error) error {
	if err == nil {
		return nil
	}

	// Check if this is an HTTP error with status code
	// We check for the HTTPError() (int, string) interface method
	if errWithStatus, ok := err.(interface{ HTTPError() (int, string) }); ok {
		// Extract status code and message
		statusCode, _ := errWithStatus.HTTPError()

		// Map status codes to descriptive errors
		switch statusCode {
		case 429:
			// Rate limited - tier overloaded, should trigger cascade fallback
			return fmt.Errorf("rate limited (tier overloaded, try fallback): %w", err)

		case 503:
			// Service unavailable - InferencePool down, should retry or cascade
			return fmt.Errorf("service unavailable (InferencePool down): %w", err)

		case 502:
			// Bad gateway - vLLM/backend pod crash, should retry or cascade
			return fmt.Errorf("gateway error (vLLM pod crash?): %w", err)

		case 404:
			// Not found - model missing, fatal configuration error
			return fmt.Errorf("model not found (check tier config): %w", err)

		case 400:
			// Bad request - invalid prompt/parameters, fatal user error
			return fmt.Errorf("invalid request (check prompt/parameters): %w", err)

		case 401:
			// Unauthorized - API key missing/invalid, fatal auth error
			return fmt.Errorf("unauthorized (check API key): %w", err)

		case 403:
			// Forbidden - insufficient permissions, fatal auth error
			return fmt.Errorf("forbidden (insufficient permissions): %w", err)

		case 500:
			// Internal server error - backend crash, should retry
			return fmt.Errorf("internal server error (backend crash): %w", err)

		case 504:
			// Gateway timeout - backend overloaded, should retry or cascade
			return fmt.Errorf("gateway timeout (backend overloaded): %w", err)

		default:
			// Unknown HTTP status - wrap with status code for debugging
			return fmt.Errorf("llm-d HTTP %d: %w", statusCode, err)
		}
	}

	// If not an HTTP error, wrap and return as-is
	return fmt.Errorf("llm-d error: %w", err)
}
