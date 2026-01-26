// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestLoadEnvOverride(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("ORCHESTRATOR_GRPC_PORT=9100\n"), 0o644), "write .env file")
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	defer os.Chdir(cwd)

	os.Unsetenv("ORCHESTRATOR_GRPC_PORT")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Environment")
	testutil.AssertNoError(t, LoadEnv(), "load environment configuration")
	logger.SectionEnd("Load Environment")

	logger.SectionStart("Verify Environment Override")
	envPort := os.Getenv("ORCHESTRATOR_GRPC_PORT")
	testutil.AssertEqual(t, envPort, "9100", "ORCHESTRATOR_GRPC_PORT environment variable")
	logger.Success("Environment override working correctly")
	logger.SectionEnd("Verify Environment Override")
}
