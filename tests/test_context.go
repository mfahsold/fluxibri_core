// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// TestContext bundles common test scaffolding (logger + perf tracker) so tests
// can focus on assertions instead of repeating boilerplate setup.
type TestContext struct {
	T      *testing.T
	Logger *testutil.SimpleLogger
	Perf   *testutil.SimplePerformanceTracker
}

// NewTestContext prepares a logger and performance tracker and wires them into
// t.Cleanup so summaries are always reported, even when tests fail early.
func NewTestContext(t *testing.T) *TestContext {
	t.Helper()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	t.Cleanup(func() {
		logger.Summary()
		perf.Report()
	})
	return &TestContext{
		T:      t,
		Logger: logger,
		Perf:   perf,
	}
}
