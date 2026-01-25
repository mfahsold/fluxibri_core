// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package errors

import (
	"errors"
	"testing"
)

func TestConfigNotFoundError(t *testing.T) {
	t.Parallel()

	err := ConfigNotFoundError{
		Key:   "REDIS_HOST",
		Scope: "environment",
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("ConfigNotFoundError.Error() returned empty string")
	}

	if !errors.Is(err, ErrConfigNotFound) {
		t.Error("ConfigNotFoundError should wrap ErrConfigNotFound")
	}

	// Test without scope
	errNoScope := ConfigNotFoundError{Key: "TEST_KEY"}
	if !errors.Is(errNoScope, ErrConfigNotFound) {
		t.Error("ConfigNotFoundError without scope should still wrap ErrConfigNotFound")
	}
}

func TestInvalidConfigError(t *testing.T) {
	t.Parallel()

	err := InvalidConfigError{
		Key:    "PORT",
		Value:  "not-a-number",
		Reason: "must be numeric",
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("InvalidConfigError.Error() returned empty string")
	}

	if !errors.Is(err, ErrInvalidConfig) {
		t.Error("InvalidConfigError should wrap ErrInvalidConfig")
	}
}

func TestServiceUnavailableError(t *testing.T) {
	t.Parallel()

	err := ServiceUnavailableError{
		Service: "redis",
		Reason:  "connection refused",
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("ServiceUnavailableError.Error() returned empty string")
	}

	if !errors.Is(err, ErrServiceUnavailable) {
		t.Error("ServiceUnavailableError should wrap ErrServiceUnavailable")
	}

	// Test without reason
	errNoReason := ServiceUnavailableError{Service: "test"}
	if !errors.Is(errNoReason, ErrServiceUnavailable) {
		t.Error("ServiceUnavailableError without reason should still wrap ErrServiceUnavailable")
	}
}

func TestBackendError(t *testing.T) {
	t.Parallel()

	originalErr := errors.New("connection refused")
	err := BackendError{
		Backend:   "redis",
		Operation: "connect",
		URL:       "localhost:6379",
		original:  originalErr,
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("BackendError.Error() returned empty string")
	}

	// Should wrap the original error
	if !errors.Is(err, originalErr) {
		t.Error("BackendError should wrap the original error")
	}

	// Test without URL - should still work
	errNoURL := BackendError{
		Backend:   "test",
		Operation: "query",
	}
	if !errors.Is(errNoURL, ErrBackendUnavailable) {
		t.Error("BackendError without original error should wrap ErrBackendUnavailable")
	}
}

func TestConnectionError(t *testing.T) {
	t.Parallel()

	originalErr := errors.New("dial tcp: connection refused")
	err := ConnectionError{
		Target:   "localhost:6379",
		Timeout:  30,
		original: originalErr,
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("ConnectionError.Error() returned empty string")
	}

	// Should wrap the original error
	if !errors.Is(err, originalErr) {
		t.Error("ConnectionError should wrap the original error")
	}

	// Should also wrap the base connection error when no original
	errNilOrig := ConnectionError{Target: "test:1234"}
	if !errors.Is(errNilOrig, ErrConnectionFailed) {
		t.Error("ConnectionError without original error should wrap ErrConnectionFailed")
	}
}

func TestValidationError(t *testing.T) {
	t.Parallel()

	err := ValidationError{
		Field:   "email",
		Value:   "invalid-email",
		Rule:    "email_format",
		Message: "must be a valid email address",
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("ValidationError.Error() returned empty string")
	}

	if !errors.Is(err, ErrValidationFailed) {
		t.Error("ValidationError should wrap ErrValidationFailed")
	}

	// Test with minimal fields
	errMinimal := ValidationError{Field: "name"}
	if !errors.Is(errMinimal, ErrValidationFailed) {
		t.Error("ValidationError with minimal fields should still wrap ErrValidationFailed")
	}
}

func TestResourceError(t *testing.T) {
	t.Parallel()

	originalErr := errors.New("disk full")
	err := ResourceError{
		Resource:  "disk",
		Operation: "write",
		Path:      "/tmp/test.txt",
		original:  originalErr,
	}

	msg := err.Error()
	if msg == "" {
		t.Fatal("ResourceError.Error() returned empty string")
	}

	// Should wrap the original error
	if !errors.Is(err, originalErr) {
		t.Error("ResourceError should wrap the original error")
	}

	// Should also wrap the base resource error when no original
	errNilOrig := ResourceError{Resource: "memory", Operation: "allocate"}
	if !errors.Is(errNilOrig, ErrResourceUnavailable) {
		t.Error("ResourceError without original error should wrap ErrResourceUnavailable")
	}
}

// TestSentinelErrors tests that all base sentinel errors are properly defined
func TestSentinelErrors(t *testing.T) {
	t.Parallel()

	sentinels := []error{
		ErrConfigNotFound,
		ErrInvalidConfig,
		ErrServiceUnavailable,
		ErrServiceTimeout,
		ErrBackendNotFound,
		ErrBackendUnavailable,
		ErrConnectionFailed,
		ErrConnectionTimeout,
		ErrResourceNotFound,
		ErrResourceUnavailable,
		ErrValidationFailed,
	}

	for _, err := range sentinels {
		if err == nil {
			t.Errorf("Sentinel error is nil: %v", err)
		}
		if err.Error() == "" {
			t.Errorf("Sentinel error has empty message: %v", err)
		}
	}
}
