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

func TestLoadEnvDefaults(t *testing.T) {
	t.Parallel()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error {
		os.MkdirAll("local_env", 0o755)
		os.WriteFile("local_env/llama_env.sh", []byte(""), 0o644)
		os.WriteFile("local_env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=1.2.3.4"), 0o644), "write .env file")
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change directory")
	defer func() {
		os.Chdir(cwd)
	}()
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PORT", "")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Environment")
	testutil.AssertNoError(t, LoadEnv(), "load environment")
	logger.SectionEnd("Load Environment")

	logger.SectionStart("Verify Environment Variables")
	testutil.AssertEqual(t, "1.2.3.4", os.Getenv("REDIS_HOST"), "REDIS_HOST")
	testutil.AssertEqual(t, "6379", os.Getenv("REDIS_PORT"), "REDIS_PORT default")
	testutil.AssertEqual(t, "warp", os.Getenv("CTX_STORE"), "CTX_STORE default")
	logger.SectionEnd("Verify Environment Variables")

	logger.SectionStart("Verify Local Environment Files")
	if _, err := os.Stat("local_env/llama_env.sh"); err != nil {
		testutil.AssertNoError(t, err, "llama_env.sh should exist")
	}
	if _, err := os.Stat("local_env/onnx_env.sh"); err != nil {
		testutil.AssertNoError(t, err, "onnx_env.sh should exist")
	}
	logger.Success("Environment loading with defaults works correctly")
	logger.SectionEnd("Verify Local Environment Files")
}

func TestLoadEnvNoFile(t *testing.T) {
	t.Parallel()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change directory")
	defer func() {
		os.Chdir(cwd)
	}()

	os.Unsetenv("REDIS_HOST")
	os.Unsetenv("REDIS_PORT")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Environment")
	testutil.AssertNoError(t, LoadEnv(), "load environment")
	logger.SectionEnd("Load Environment")

	logger.SectionStart("Verify Default Values")
	testutil.AssertEqual(t, "localhost", os.Getenv("REDIS_HOST"), "default REDIS_HOST")
	testutil.AssertEqual(t, "6379", os.Getenv("REDIS_PORT"), "default REDIS_PORT")
	logger.Success("Environment loading without file uses defaults correctly")
	logger.SectionEnd("Verify Default Values")
}
