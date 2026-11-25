// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

type bindFixture struct {
	Endpoint string `mapstructure:"endpoint"`
	Timeout  int    `mapstructure:"timeout"`
	Enabled  bool   `mapstructure:"enabled"`
}

type nestedFixture struct {
	Queue string `mapstructure:"queue"`
}

type workerFixture struct {
	Threads int           `mapstructure:"threads"`
	Redis   bindFixture   `mapstructure:"redis"`
	Voice   nestedFixture `mapstructure:"voice"`
}

func TestBind_AllSettings(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Viper")
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("endpoint", "localhost:9000")
	viper.Set("timeout", "15")
	viper.Set("enabled", "1")
	logger.SectionEnd("Setup Viper")

	logger.SectionStart("Bind Configuration")
	var cfg bindFixture
	testutil.AssertNoError(t, Bind("", &cfg), "Bind operation")
	logger.SectionEnd("Bind Configuration")

	logger.SectionStart("Verify Configuration")
	testutil.AssertEqual(t, "localhost:9000", cfg.Endpoint, "endpoint")
	testutil.AssertEqual(t, 15, cfg.Timeout, "timeout")
	testutil.AssertTrue(t, cfg.Enabled, "enabled")
	logger.Success("All settings binding works correctly")
	logger.SectionEnd("Verify Configuration")
}

func TestBind_Prefix(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Viper with Prefix")
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("worker.threads", 4)
	viper.Set("worker.redis.endpoint", "redis:6379")
	viper.Set("worker.redis.timeout", 5)
	viper.Set("worker.redis.enabled", true)
	viper.Set("worker.voice.queue", "jobs.voice")
	logger.SectionEnd("Setup Viper with Prefix")

	logger.SectionStart("Bind Configuration with Prefix")
	var cfg workerFixture
	testutil.AssertNoError(t, Bind("worker", &cfg), "Bind with prefix")
	logger.SectionEnd("Bind Configuration with Prefix")

	logger.SectionStart("Verify Worker Configuration")
	testutil.AssertEqual(t, 4, cfg.Threads, "threads")
	testutil.AssertEqual(t, "redis:6379", cfg.Redis.Endpoint, "redis endpoint")
	testutil.AssertEqual(t, 5, cfg.Redis.Timeout, "redis timeout")
	testutil.AssertTrue(t, cfg.Redis.Enabled, "redis enabled")
	logger.SectionEnd("Verify Worker Configuration")

	logger.SectionStart("Verify Voice Configuration")
	testutil.AssertEqual(t, "jobs.voice", cfg.Voice.Queue, "voice queue")
	logger.Success("Prefix binding works correctly")
	logger.SectionEnd("Verify Voice Configuration")
}

func TestBindMissingPrefix(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Viper")
	viper.Reset()
	t.Cleanup(viper.Reset)
	logger.SectionEnd("Setup Viper")

	logger.SectionStart("Test Bind with Missing Prefix")
	var cfg bindFixture
	err := Bind("unknown", &cfg)
	testutil.AssertError(t, err, "expected error for missing prefix")
	logger.Success("Missing prefix error handling works correctly")
	logger.SectionEnd("Test Bind with Missing Prefix")
}

func TestBindNilTarget(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Bind with Nil Target")
	err := Bind("", nil)
	testutil.AssertError(t, err, "expected error when target is nil")
	logger.Success("Nil target error handling works correctly")
	logger.SectionEnd("Test Bind with Nil Target")
}
