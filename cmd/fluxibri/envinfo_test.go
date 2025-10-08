// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestRunEnvInfo(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Run Env Info Test Setup")
	r, w, err := os.Pipe()
	testutil.AssertNoError(t, err, "creating pipe for stdout capture")
	defer r.Close()

	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })
	defer w.Close()

	logger.SectionEnd("Run Env Info Test Setup")

	logger.SectionStart("Run Env Info Execution")
	runEnvInfo(nil, nil)
	w.Close()
	outBytes, _ := io.ReadAll(r)
	out := string(outBytes)
	logger.Metric("envinfo_output", out, "text")

	testutil.AssertTrue(t, strings.Contains(out, "go version"), "output should contain go version")
	testutil.AssertTrue(t, strings.Contains(out, "os release"), "output should contain os release")
	logger.Success("Environment info contains expected information")

	logger.SectionEnd("Run Env Info Execution")
}
