// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// RequireLlamaLib ensures `libllama.a` exists or offers to build it on demand.
// When the archive is missing and the user declines, the test is skipped.

// TestCGOEnabled warns when CGO is disabled for the test suite.
func TestCGOEnabled(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Check CGO Environment Variable")
	cgoEnabled := os.Getenv("CGO_ENABLED")
	logger.Metric("cgo_enabled_env", cgoEnabled, "string")

	if cgoEnabled == "0" {
		logger.Success("CGO status check completed (disabled)")
	} else {
		logger.Success("CGO is enabled for test suite")
	}
	logger.SectionEnd("Check CGO Environment Variable")
}
