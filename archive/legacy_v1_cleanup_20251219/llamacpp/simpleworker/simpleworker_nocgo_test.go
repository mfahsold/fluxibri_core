// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package simpleworker

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// Ensure the stubbed simpleworker returns a clear error without CGO.
func TestRun_NoCGO(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Options")
	opts := Options{Name: "test"}
	logger.Metric("worker_name", opts.Name, "string")
	logger.SectionEnd("Setup Test Options")

	logger.SectionStart("Execute Run Without CGO")
	err := Run(context.Background(), opts, nil)
	testutil.AssertError(t, err, "expected error from Run without CGO")
	logger.Success("SimpleWorker correctly returns error without CGO")
	logger.SectionEnd("Execute Run Without CGO")
}
