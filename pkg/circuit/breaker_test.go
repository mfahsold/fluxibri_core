// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package circuit

import (
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestBreaker(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Circuit Breaker")
	threshold := 2
	timeout := 50 * time.Millisecond
	b := New(threshold, timeout)
	logger.Metric("failure_threshold", threshold, "count")
	logger.Metric("reset_timeout", timeout, "duration")
	logger.SectionEnd("Create Circuit Breaker")

	logger.SectionStart("Test Initial Allow")
	testutil.AssertTrue(t, b.Allow("n1"), "first check should pass")
	logger.SectionEnd("Test Initial Allow")

	logger.SectionStart("Test Single Failure")
	b.RecordFailure("n1")
	testutil.AssertTrue(t, b.Allow("n1"), "after one failure still allowed")
	logger.SectionEnd("Test Single Failure")

	logger.SectionStart("Test Breaker Opens")
	b.RecordFailure("n1")
	testutil.AssertFalse(t, b.Allow("n1"), "should open breaker after threshold")
	logger.SectionEnd("Test Breaker Opens")

	logger.SectionStart("Test Breaker Resets")
	time.Sleep(60 * time.Millisecond)
	testutil.AssertTrue(t, b.Allow("n1"), "breaker should close after timeout")
	logger.Success("Circuit breaker state transitions working correctly")
	logger.SectionEnd("Test Breaker Resets")
}
