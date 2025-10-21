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
	"github.com/spf13/viper"
)

func TestWorkerNameEnvOverride_NoCGO(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Worker Name Env Override Test Setup")
	orig := viper.GetString("WORKER_NAME")
	t.Cleanup(func() { viper.Set("WORKER_NAME", orig) })
	viper.Set("WORKER_NAME", "tinybird")
	logger.Metric("worker_name_override", "tinybird", "text")

	logger.SectionEnd("Worker Name Env Override Test Setup")

	logger.SectionStart("Worker Name Env Override Execution")
	got := workerName()
	testutil.AssertEqual(t, "tinybird", got, "worker name override")
	logger.Success("Worker name environment override working correctly")

	logger.SectionEnd("Worker Name Env Override Execution")
}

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
