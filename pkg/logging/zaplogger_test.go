// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

func TestInit(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test logger initialization")
	err := InitWithFormat("debug", "json")
	testutil.AssertNoError(t, err, "logger initialization")
	testutil.AssertNotNil(t, Logger, "logger instance created")
	logger.Success("Logger initialized successfully")
	logger.SectionEnd("Test logger initialization")
}

func TestInitWrapper(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Init wrapper function")
	defer logger.SectionEnd("Test Init wrapper function")

	// Save original logger
	originalLogger := Logger
	defer func() { Logger = originalLogger }()

	// Test Init wrapper function
	err := Init("info")
	testutil.AssertNoError(t, err, "Init wrapper should not error")
	testutil.AssertNotNil(t, Logger, "logger should be created")

	logger.Success("Init wrapper function tested")
}

func TestInitWithFileWrapper(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test InitWithFile wrapper function")
	defer logger.SectionEnd("Test InitWithFile wrapper function")

	// Save original logger
	originalLogger := Logger
	defer func() { Logger = originalLogger }()

	// Test InitWithFile wrapper function
	err := InitWithFile("debug", "test.log")
	testutil.AssertNoError(t, err, "InitWithFile wrapper should not error")
	testutil.AssertNotNil(t, Logger, "logger should be created")

	// Clean up test file
	_ = Logger.Sync()
	os.Remove("test.log")

	logger.Success("InitWithFile wrapper function tested")
}

func TestInitWithFile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test file logger initialization")
	err := InitWithFileFormat("debug", "test.log", "json")
	testutil.AssertNoError(t, err, "file logger initialization")
	testutil.AssertNotNil(t, Logger, "file logger instance created")
	_ = Logger.Sync()
	os.Remove("test.log")
	logger.Success("File logger initialized and cleaned up")
	logger.SectionEnd("Test file logger initialization")
}

func TestInitFromEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup environment variables")
	testutil.AssertNoError(t, os.Setenv("LOG_LEVEL", "debug"), "set LOG_LEVEL")
	testutil.AssertNoError(t, os.Setenv("LOG_FORMAT", "json"), "set LOG_FORMAT")
	t.Cleanup(func() { testutil.AssertNoError(t, os.Unsetenv("LOG_LEVEL"), "cleanup LOG_LEVEL") })
	t.Cleanup(func() { testutil.AssertNoError(t, os.Unsetenv("LOG_FORMAT"), "cleanup LOG_FORMAT") })
	logger.Success("Environment variables configured")
	logger.SectionEnd("Setup environment variables")

	logger.SectionStart("Test environment-based initialization")
	err := InitFromEnv("info")
	testutil.AssertNoError(t, err, "environment logger initialization")
	testutil.AssertNotNil(t, Logger, "environment logger instance created")
	logger.Success("Environment-based logger initialized")
	logger.SectionEnd("Test environment-based initialization")
}

func TestDefaultFormatForceFlags(t *testing.T) {
	viper.Reset()
	viper.AutomaticEnv()
	t.Cleanup(viper.Reset)

	t.Run("json", func(t *testing.T) {
		viper.Set("LOG_FORCE_JSON", "1")
		viper.Set("LOG_FORCE_CONSOLE", "")
		testutil.AssertEqual(t, "json", DefaultFormat(), "LOG_FORCE_JSON should force json output")
	})

	t.Run("console", func(t *testing.T) {
		viper.Set("LOG_FORCE_JSON", "")
		viper.Set("LOG_FORCE_CONSOLE", "1")
		testutil.AssertEqual(t, "console", DefaultFormat(), "LOG_FORCE_CONSOLE should force console output")
	})
}

func TestTruthy(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test truthy function")
	defer logger.SectionEnd("Test truthy function")

	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"truthy 1", "1", true},
		{"truthy true", "true", true},
		{"truthy t", "t", true},
		{"truthy yes", "yes", true},
		{"truthy y", "y", true},
		{"truthy on", "on", true},
		{"falsy 0", "0", false},
		{"falsy false", "false", false},
		{"falsy no", "no", false},
		{"falsy empty", "", false},
		{"falsy invalid", "invalid", false},
		{"truthy uppercase TRUE", "TRUE", true},
		{"truthy uppercase YES", "YES", true},
		{"truthy uppercase ON", "ON", true},
		{"falsy uppercase FALSE", "FALSE", false},
		{"falsy uppercase NO", "NO", false},
		{"truthy with spaces 1", " 1 ", true},
		{"truthy with spaces true", " true ", true},
		{"truthy with spaces yes", " yes ", true},
		{"falsy with spaces 0", " 0 ", false},
		{"falsy with spaces false", " false ", false},
		{"falsy with spaces empty", "   ", false},
		{"truthy mixed case TrUe", "TrUe", true},
		{"falsy mixed case FaLsE", "FaLsE", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truthy(tt.input)
			testutil.AssertEqual(t, tt.expected, result, "truthy(%q) should return %v", tt.input, tt.expected)
		})
	}

	logger.Success("All truthy tests completed")
}

func TestFirstNonEmpty(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test firstNonEmpty function")
	defer logger.SectionEnd("Test firstNonEmpty function")

	tests := []struct {
		name     string
		input    []string
		expected string
	}{
		{"single non-empty", []string{"hello"}, "hello"},
		{"first non-empty", []string{"", "hello", "world"}, "hello"},
		{"all empty", []string{"", "", ""}, ""},
		{"single empty", []string{""}, ""},
		{"no arguments", []string{}, ""},
		{"multiple with first empty", []string{"", "", "hello", "world"}, "hello"},
		{"all non-empty", []string{"first", "second", "third"}, "first"},
		{"with spaces only", []string{"   ", "  ", "hello"}, "hello"},
		{"mixed spaces and empty", []string{"", "   ", "hello", ""}, "hello"},
		{"trimmed spaces", []string{"  hello  ", "world"}, "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := firstNonEmpty(tt.input...)
			testutil.AssertEqual(t, tt.expected, result, "firstNonEmpty(%v) should return %q", tt.input, tt.expected)
		})
	}

	logger.Success("All firstNonEmpty tests completed")
}

func TestShutdown(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Shutdown function")
	defer logger.SectionEnd("Test Shutdown function")

	// Save original logger and otelShutdown
	originalLogger := Logger
	originalOtelShutdown := otelShutdown
	defer func() {
		Logger = originalLogger
		otelShutdown = originalOtelShutdown
	}()

	t.Run("shutdown with logger", func(t *testing.T) {
		// Create a test logger that we can verify Sync was called on
		testLogger, err := zap.NewDevelopment()
		testutil.AssertNoError(t, err, "create test logger")
		Logger = testLogger

		// Clear otelShutdown to test logger-only shutdown
		otelShutdown = nil

		// Shutdown should not panic
		testutil.AssertNoError(t, func() error {
			Shutdown()
			return nil
		}(), "shutdown should not panic")

		// Restore original logger
		Logger = originalLogger
	})

	t.Run("shutdown with otel", func(t *testing.T) {
		// Create a test logger
		testLogger, err := zap.NewDevelopment()
		testutil.AssertNoError(t, err, "create test logger")
		Logger = testLogger

		// Set up mock otelShutdown
		otelCalled := false
		otelShutdown = func(ctx context.Context) error {
			otelCalled = true
			return nil
		}

		// Shutdown should not panic
		testutil.AssertNoError(t, func() error {
			Shutdown()
			return nil
		}(), "shutdown should not panic")

		testutil.AssertEqual(t, true, otelCalled, "otelShutdown should be called")

		// Restore original values
		Logger = originalLogger
		otelShutdown = originalOtelShutdown
	})

	t.Run("shutdown without logger", func(t *testing.T) {
		// Set logger to nil
		Logger = nil
		otelShutdown = nil

		// Shutdown should not panic even with nil logger
		testutil.AssertNoError(t, func() error {
			Shutdown()
			return nil
		}(), "shutdown should not panic with nil logger")

		// Restore original logger
		Logger = originalLogger
	})

	logger.Success("All shutdown tests completed")
}
