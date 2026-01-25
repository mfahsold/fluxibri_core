// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package errors provides a comprehensive error handling framework for Fluxibri Core,
// supporting structured errors with Go 1.13+ error wrapping and inspection capabilities.
// This package enables consistent error categorization and chaining across the distributed
// AI inference system.
//
// # Error Types
//
// The package defines both sentinel errors and structured error types:
//
//   - Sentinel errors: package-level variables for errors.Is() comparison
//   - Structured errors: typed errors with additional context and Unwrap() methods
//
// # Usage Examples
//
//	// Check for specific error categories
//	if errors.Is(err, errors.ErrBackendUnavailable) {
//	    // Handle backend-specific issues
//	}
//
//	// Wrap errors with context
//	return fmt.Errorf("failed to connect to redis: %w", errors.ErrConnectionFailed)
//
//	// Use structured errors for rich context
//	return errors.BackendError{
//	    Backend:   "redis",
//	    Operation: "connect",
//	    URL:       "localhost:6379",
//	    original:  originalError,
//	}
package errors

import (
	"fmt"
	"time"
)

// Base error variables for common error categories.
// These are package-level sentinel errors that can be used with errors.Is()
// and provide consistent error handling patterns across the codebase.

var (
	// Configuration errors - when configuration lookup or parsing fails
	ErrConfigNotFound = fmt.Errorf("configuration not found")
	ErrInvalidConfig  = fmt.Errorf("invalid configuration")

	// Service errors - when services are not ready or available
	ErrServiceUnavailable = fmt.Errorf("service unavailable")
	ErrServiceTimeout     = fmt.Errorf("service timeout")

	// Backend errors - when backend services or external dependencies fail
	ErrBackendNotFound    = fmt.Errorf("backend not found")
	ErrBackendUnavailable = fmt.Errorf("backend unavailable")

	// Connection errors - when network or transport layer fails
	ErrConnectionFailed  = fmt.Errorf("connection failed")
	ErrConnectionTimeout = fmt.Errorf("connection timeout")

	// Resource errors - when required resources are not available
	ErrResourceNotFound    = fmt.Errorf("resource not found")
	ErrResourceUnavailable = fmt.Errorf("resource unavailable")

	// Validation errors - when input or state validation fails
	ErrValidationFailed = fmt.Errorf("validation failed")
)

// ConfigNotFoundError wraps configuration lookup failures with additional context.
type ConfigNotFoundError struct {
	Key   string // Configuration key that was not found
	Scope string // Optional scope/context (e.g., "environment", "file")
}

func (e ConfigNotFoundError) Error() string {
	if e.Scope != "" {
		return fmt.Sprintf("configuration key '%s' not found in %s", e.Key, e.Scope)
	}
	return fmt.Sprintf("configuration key '%s' not found", e.Key)
}

func (e ConfigNotFoundError) Unwrap() error {
	return ErrConfigNotFound
}

// InvalidConfigError wraps configuration parsing or validation failures.
type InvalidConfigError struct {
	Key    string // Configuration key that failed validation
	Value  any    // The invalid value (may be nil)
	Reason string // Human-readable explanation of why it's invalid
}

func (e InvalidConfigError) Error() string {
	msg := fmt.Sprintf("invalid configuration for key '%s': %s", e.Key, e.Reason)
	if e.Value != nil {
		msg += fmt.Sprintf(" (value: %v)", e.Value)
	}
	return msg
}

func (e InvalidConfigError) Unwrap() error {
	return ErrInvalidConfig
}

// ServiceUnavailableError indicates a service is temporarily not available.
type ServiceUnavailableError struct {
	Service string // Name of the unavailable service
	Reason  string // Optional reason for unavailability
}

func (e ServiceUnavailableError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("%s service unavailable: %s", e.Service, e.Reason)
	}
	return fmt.Sprintf("%s service unavailable", e.Service)
}

func (e ServiceUnavailableError) Unwrap() error {
	return ErrServiceUnavailable
}

// BackendError wraps backend-specific errors with additional context.
type BackendError struct {
	Backend   string // Name/type of the backend (e.g., "redis", "llama.cpp")
	Operation string // Operation that failed (e.g., "connect", "query")
	URL       string // Optional endpoint URL for the backend
	original  error  // The original error from the backend
}

func (e BackendError) Error() string {
	msg := fmt.Sprintf("%s backend %s failed", e.Backend, e.Operation)
	if e.URL != "" {
		msg += fmt.Sprintf(" at %s", e.URL)
	}
	if e.original != nil {
		msg += fmt.Sprintf(": %v", e.original)
	}
	return msg
}

func (e BackendError) Unwrap() error {
	if e.original != nil {
		return e.original
	}
	return ErrBackendUnavailable
}

// ConnectionError wraps network/connection related failures.
type ConnectionError struct {
	Target   string // Connection target (host:port, URL)
	Timeout  int    // Timeout in seconds (0 if not applicable)
	original error  // Original connection error
}

func (e ConnectionError) Error() string {
	msg := fmt.Sprintf("connection to %s failed", e.Target)
	if e.Timeout > 0 {
		msg += fmt.Sprintf(" (timeout: %ds)", e.Timeout)
	}
	if e.original != nil {
		msg += fmt.Sprintf(": %v", e.original)
	}
	return msg
}

func (e ConnectionError) Unwrap() error {
	if e.original != nil {
		return e.original
	}
	return ErrConnectionFailed
}

// ResourceError wraps resource-related failures (disk, memory, etc.).
type ResourceError struct {
	Resource  string // Type of resource (e.g., "disk", "memory", "file")
	Operation string // Operation that failed (e.g., "read", "write", "allocate")
	Path      string // Optional file path for file-related resources
	original  error  // Original resource error
}

func (e ResourceError) Error() string {
	msg := fmt.Sprintf("resource %s %s failed", e.Resource, e.Operation)
	if e.Path != "" {
		msg += fmt.Sprintf(" (%s)", e.Path)
	}
	if e.original != nil {
		msg += fmt.Sprintf(": %v", e.original)
	}
	return msg
}

func (e ResourceError) Unwrap() error {
	if e.original != nil {
		return e.original
	}
	return ErrResourceUnavailable
}

// ValidationError wraps input/state validation failures.
type ValidationError struct {
	Field   string // Field or input that failed validation
	Value   any    // The invalid value (may be nil)
	Rule    string // Validation rule that was violated
	Message string // Human-readable error message
}

func (e ValidationError) Error() string {
	msg := fmt.Sprintf("validation failed for %s", e.Field)
	if e.Rule != "" {
		msg += fmt.Sprintf(" (%s)", e.Rule)
	}
	if e.Message != "" {
		msg += fmt.Sprintf(": %s", e.Message)
	} else if e.Value != nil {
		msg += fmt.Sprintf(" (value: %v)", e.Value)
	}
	return msg
}

func (e ValidationError) Unwrap() error {
	return ErrValidationFailed
}

// ErrorKind represents a category of error for structured error handling.
type ErrorKind string

const (
	TimeoutError         ErrorKind = "timeout"
	InputValidationError ErrorKind = "validation"
	NetworkError         ErrorKind = "network"
	ConfigurationError   ErrorKind = "configuration"
	BackendUnavailable   ErrorKind = "backend_unavailable"
	InvalidInput         ErrorKind = "invalid_input"
	CircuitOpen          ErrorKind = "circuit_open"
	QueueFull            ErrorKind = "queue_full"
	ResourceExhausted    ErrorKind = "resource_exhausted"
)

// ContextualError wraps errors with additional context and metadata.
// This implements advanced error handling patterns inspired by Uber and Google practices.
// Provides fluent builder methods: WithKind(), WithContext(), Wrap().
type ContextualError struct {
	Op      string         // operation being performed
	Kind    ErrorKind      // category of error
	Context map[string]any // structured context
	Err     error          // underlying error
	Time    time.Time      // when error occurred
}

func (e ContextualError) Error() string {
	msg := fmt.Sprintf("%s", e.Op)
	if e.Err != nil {
		msg += fmt.Sprintf(": %v", e.Err)
	}
	return msg
}

func (e ContextualError) Unwrap() error {
	if e.Err != nil {
		return e.Err
	}
	return nil
}

// Error creates a new ContextualError with the given operation name.
// Returns a builder for fluent error construction.
func Error(op string) *ContextualError {
	return &ContextualError{
		Op:      op,
		Time:    time.Now(),
		Context: make(map[string]any),
	}
}

// WithKind sets the error category for structured error handling.
func (e *ContextualError) WithKind(kind ErrorKind) *ContextualError {
	e.Kind = kind
	return e
}

// WithContext adds structured context information to the error.
// Useful for debugging and observability.
func (e *ContextualError) WithContext(key string, value any) *ContextualError {
	e.Context[key] = value
	return e
}

// Wrap wraps an underlying error, preserving the original error chain.
func (e *ContextualError) Wrap(err error) *ContextualError {
	e.Err = err
	return e
}

// GetContext returns the structured context map.
func (e *ContextualError) GetContext() map[string]any {
	return e.Context
}

// GetKind returns the error category.
func (e *ContextualError) GetKind() ErrorKind {
	return e.Kind
}

// GetTime returns when the error occurred.
func (e *ContextualError) GetTime() time.Time {
	return e.Time
}
