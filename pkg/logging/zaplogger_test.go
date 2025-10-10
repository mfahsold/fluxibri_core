// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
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
