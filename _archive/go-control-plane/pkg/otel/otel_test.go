// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package otel

import (
	"context"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// Ensure StartFromEnv returns a shutdown function under default env.
func TestStartFromEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Initialize OpenTelemetry from Environment")
	shutdown, err := StartFromEnv()
	testutil.AssertNoError(t, err, "StartFromEnv should succeed")
	testutil.AssertNotNil(t, shutdown, "shutdown function should not be nil")
	logger.SectionEnd("Initialize OpenTelemetry from Environment")

	logger.SectionStart("Test Shutdown Functionality")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	testutil.AssertNoError(t, shutdown(ctx), "shutdown should complete without error")
	logger.Success("OpenTelemetry initialization and shutdown working correctly")
	logger.SectionEnd("Test Shutdown Functionality")
}
