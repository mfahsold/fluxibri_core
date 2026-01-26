// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package bench

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestCompareEmitsMetrics(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup metrics registry")
	if _, err := metrics.Start(":0", nil); err != nil {
		testutil.AssertNoError(t, err, "metrics registry start")
	}
	logger.Success("Metrics registry initialized")
	logger.SectionEnd("Setup metrics registry")

	logger.SectionStart("Define benchmark functions")
	ctx := context.Background()
	latent := func(ctx context.Context) (string, int, float64, error) {
		time.Sleep(5 * time.Millisecond)
		return "42", 64, 0.25, nil
	}
	classic := func(ctx context.Context) (string, int, float64, error) {
		time.Sleep(5 * time.Millisecond)
		return "42", 128, 0.6, nil
	}
	logger.Success("Benchmark functions defined")
	logger.SectionEnd("Define benchmark functions")

	logger.SectionStart("Execute comparison benchmark")
	r := Compare(ctx, latent, classic)
	testutil.AssertNotEqual(t, "", r.Latent.Answer, "latent answer not empty")
	testutil.AssertNotEqual(t, "", r.Classic.Answer, "classic answer not empty")
	testutil.AssertTrue(t, r.Latent.Tokens > 0, "latent tokens positive")
	testutil.AssertTrue(t, r.Classic.Tokens > 0, "classic tokens positive")
	testutil.AssertTrue(t, r.Latent.Latency > 0, "latent latency positive")
	testutil.AssertTrue(t, r.Classic.Latency > 0, "classic latency positive")
	logger.Metric("latent_tokens", r.Latent.Tokens, "count")
	logger.Metric("classic_tokens", r.Classic.Tokens, "count")
	logger.Metric("latent_latency", r.Latent.Latency, "nanoseconds")
	logger.Metric("classic_latency", r.Classic.Latency, "nanoseconds")
	logger.Success("Benchmark comparison completed")
	logger.SectionEnd("Execute comparison benchmark")
}
