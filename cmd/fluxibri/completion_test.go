// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestCompletionCommands(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Completion Commands Test Setup")
	shells := []string{"bash", "zsh", "fish", "powershell"}
	tmp := t.TempDir()
	os.Setenv("LOG_FILE", filepath.Join(tmp, "fluxi.log"))
	t.Cleanup(func() { os.Unsetenv("LOG_FILE") })
	logger.Metric("supported_shells", shells, "array")
	logger.Metric("temp_dir", tmp, "path")

	logger.SectionEnd("Completion Commands Test Setup")

	logger.SectionStart("Completion Commands Execution")
	for _, sh := range shells {
		logger.SectionStart("Testing shell completion")
		r, w, err := os.Pipe()
		testutil.AssertNoError(t, err, "creating pipe for shell "+sh)

		old := os.Stdout
		os.Stdout = w
		t.Cleanup(func() { os.Stdout = old })
		os.Args = []string{"fluxibri", "completion", sh}

		err = RunE()
		testutil.AssertNoError(t, err, sh+" completion should succeed")

		w.Close()
		io.ReadAll(r)
		r.Close()
		logger.Success("Shell completion generated successfully")
		logger.SectionEnd("Testing shell completion")
	}

	logger.Success("All shell completion commands tested successfully")
	logger.SectionEnd("Completion Commands Execution")
}
