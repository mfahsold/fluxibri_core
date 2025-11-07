//go:build ignore
//go:build ignore
//go:build ignore
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package main

import (
	"flag"
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestRunERequiresTLS_NoCGO(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("RunE Requires TLS Test Setup")
	// Ensure no leftover flags from other tests
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_small"}
	logger.Metric("command_args", os.Args, "array")

	logger.SectionEnd("RunE Requires TLS Test Setup")

	logger.SectionStart("RunE Requires TLS Execution")
	err := RunE()
	testutil.AssertError(t, err, "expected TLS configuration error")
	logger.Success("TLS requirement correctly enforced without certificates")

	logger.SectionEnd("RunE Requires TLS Execution")
}
