// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestLoadAll(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	env := []byte("REDIS_HOST=1.2.3.4\n")
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), env, 0o644), "write .env file")
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	defer os.Chdir(cwd)
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PORT", "")
	viper.Reset()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Configuration")
	testutil.AssertNoError(t, LoadAll(), "load all configuration")
	logger.SectionEnd("Load Configuration")

	logger.SectionStart("Verify Environment Variables")
	testutil.AssertEqual(t, os.Getenv("REDIS_HOST"), "1.2.3.4", "REDIS_HOST environment variable")
	testutil.AssertEqual(t, viper.GetString("REDIS_HOST"), "1.2.3.4", "REDIS_HOST in viper")
	testutil.AssertEqual(t, viper.GetString("REDIS_PORT"), "6379", "REDIS_PORT default value")
	logger.Success("All environment variables correctly loaded")
	logger.SectionEnd("Verify Environment Variables")
}

func TestLoadEnvPrefersExistingEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_URL=redis://localhost:6379/0\n"), 0o644), "write .env file")
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	defer os.Chdir(cwd)
	viper.Reset()
	t.Setenv("REDIS_URL", "redis://localhost:45791")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Configuration")
	testutil.AssertNoError(t, LoadAll(), "load all configuration")
	logger.SectionEnd("Load Configuration")

	logger.SectionStart("Verify Environment Override")
	envURL := os.Getenv("REDIS_URL")
	testutil.AssertEqual(t, envURL, "redis://localhost:45791", "environment variable override preserved")
	configURL := RedisURL()
	testutil.AssertEqual(t, configURL, "redis://localhost:45791", "viper override preserved")
	logger.Success("Environment variables correctly override .env file")
	logger.SectionEnd("Verify Environment Override")
}

func TestLoadAllWritesEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error {
		os.MkdirAll("config/env", 0o755)
		os.WriteFile("config/env/llama_env.sh", []byte(""), 0o644)
		os.WriteFile("config/env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0o644), "write .env file")
	os.Setenv("HOME", dir)
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	defer func() { os.Chdir(cwd); os.Unsetenv("HOME") }()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Configuration")
	testutil.AssertNoError(t, LoadAll(), "load all configuration")
	logger.SectionEnd("Load Configuration")

	logger.SectionStart("Verify Environment Files Written")
	if _, err := os.Stat("config/env/llama_env.sh"); err != nil {
		testutil.AssertNoError(t, err, "llama_env.sh should exist")
	}
	if _, err := os.Stat("config/env/onnx_env.sh"); err != nil {
		testutil.AssertNoError(t, err, "onnx_env.sh should exist")
	}
	logger.Success("All environment files written successfully")
	logger.SectionEnd("Verify Environment Files Written")
}

func TestLoadAllSetsLatentWarpStorePath(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	testutil.AssertNoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0o644), "write .env file")
	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	defer os.Chdir(cwd)
	viper.Reset()
	t.Setenv("LATENT_WARP_STORE_PATH", "")
	warpPath := filepath.Join(dir, "snapshots", "warp.gob")
	t.Setenv("WARP_STORE_PATH", warpPath)
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Load Configuration")
	testutil.AssertNoError(t, LoadAll(), "load all configuration")
	logger.SectionEnd("Load Configuration")

	logger.SectionStart("Verify Latent Warp Store Path")
	expected := warpPath
	envPath := os.Getenv("LATENT_WARP_STORE_PATH")
	testutil.AssertEqual(t, envPath, expected, "LATENT_WARP_STORE_PATH environment variable")
	viperPath := viper.GetString("LATENT_WARP_STORE_PATH")
	testutil.AssertEqual(t, viperPath, expected, "LATENT_WARP_STORE_PATH in viper")
	logger.Success("Latent warp store path correctly set")
	logger.SectionEnd("Verify Latent Warp Store Path")
}
