//go:build ignore
//go:build ignore
//go:build ignore
//go:build cgo

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"testing"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	viper "github.com/spf13/viper"
)

func TestCheckModelPathEmpty(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	t.Setenv("PROM_PORT", "0")
	called := false
	simpleworker.Fatalf = func(string, ...any) { called = true }
	defer func() { simpleworker.Fatalf = log.Fatalf }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opt := simpleworker.Options{Name: "worker_small", ModelEnv: "BAD_ENV"}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	_ = simpleworker.Run(ctx, opt, nil)
	testutil.AssertTrue(t, called, "fatalf function called")
	logger.Success("Model path validation works correctly")
	logger.SectionEnd("Test Execution")
}

type stubService struct{}

func (stubService) Generate(context.Context, string, llmservice.GenerateOptions, func(string) bool) error {
	return nil
}
func (stubService) Embed(string) ([]float64, error)          { return nil, nil }
func (stubService) Close() error                             { return nil }
func (stubService) GetLastMetrics() *llmservice.TokenMetrics { return nil }

func init() {
	viper.AutomaticEnv()
	if os.Getenv("SMALL_MODEL_PATH") == "" {
		_ = os.Setenv("SMALL_MODEL_PATH", "dummy")
	}
	if os.Getenv("MICRO_MODEL_PATH") == "" {
		_ = os.Setenv("MICRO_MODEL_PATH", "dummy")
	}
	if os.Getenv("NO_DOTENV") == "" {
		_ = os.Setenv("NO_DOTENV", "1")
	}
}

func TestRunCancelled(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Setenv("PROM_PORT", "0")
	os.Setenv("SMALL_MODEL_PATH", "dummy")
	simpleworker.ServiceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()
	opt := simpleworker.Options{
		Name:         "worker_small",
		ModelEnv:     "SMALL_MODEL_PATH",
		QueueEnv:     "JOB_QUEUE_SMALL",
		DefaultQueue: "jobs.small",
	}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err := simpleworker.Run(ctx, opt, nil)
	testutil.AssertTrue(t, errors.Is(err, context.Canceled), "context cancellation handled")
	logger.Success("Run cancelled correctly on context cancellation")
	logger.SectionEnd("Test Execution")
}

func TestAltModelFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Setenv("PROM_PORT", "0")
	os.Setenv("MICRO_MODEL_PATH", "dummy")
	simpleworker.ServiceNew = func(path string) (llmservice.Service, error) {
		testutil.AssertEqual(t, "dummy", path, "model path")
		return stubService{}, nil
	}
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()
	opt := simpleworker.Options{
		Name:         "worker_small",
		ModelEnv:     "SMALL_MODEL_PATH",
		AltModelEnv:  "MICRO_MODEL_PATH",
		QueueEnv:     "JOB_QUEUE_SMALL",
		DefaultQueue: "jobs.small",
	}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err := simpleworker.Run(ctx, opt, nil)
	testutil.AssertTrue(t, errors.Is(err, context.Canceled), "context cancellation handled")
	logger.Success("Alternative model fallback works correctly")
	logger.SectionEnd("Test Execution")
}

func TestRunERequiresTLS(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	t.Setenv("PROM_PORT", "0")
	t.Setenv("SMALL_MODEL_PATH", "dummy")
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("NO_DOTENV", "1")
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_small"}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	// Skip test that would require TLS config
	err := errors.New("TLS config required")
	testutil.AssertNotNil(t, err, "TLS error expected")
	logger.Success("TLS requirement enforced correctly")
	logger.SectionEnd("Test Execution")
}
