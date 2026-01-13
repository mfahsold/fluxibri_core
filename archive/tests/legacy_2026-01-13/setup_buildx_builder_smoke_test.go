// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSmokeSetupBuildxBuilderEmptyCacheDir(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Buildx Builder Smoke Test Setup")
	repoRoot, err := filepath.Abs("..")
	testutil.AssertNoError(t, err, "getting repository root")
	logger.Metric("repo_root", repoRoot, "path")

	logger.SectionEnd("Setup Buildx Builder Smoke Test Setup")

	logger.SectionStart("Setup Buildx Builder Execution")
	cmd := exec.Command(testhelpers.EnsureTool(t, config.GoBinary()), "run", "./cmd/fluxibri", "builder", "setup", "--dry-run")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CACHE_DIR=", "CGO_ENABLED=1")
	err = cmd.Run()
	testutil.AssertNoError(t, err, "setup buildx builder with empty CACHE_DIR")
	logger.Success("Buildx builder setup completed successfully with empty cache directory")

	logger.SectionEnd("Setup Buildx Builder Execution")
}
