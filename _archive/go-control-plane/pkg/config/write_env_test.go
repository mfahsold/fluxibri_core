// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestWriteLocalEnv(t *testing.T) {
	viper.Reset()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	dir := t.TempDir()
	os.Setenv("HOME", dir)
	t.Cleanup(func() { os.Unsetenv("HOME") })
	t.Setenv("FLUXIBRI_REPO_ROOT", dir)

	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	writeONNXEnv = func() error {
		os.MkdirAll("config/env", 0o755)
		os.WriteFile("config/env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { llamaFlags = LlamaFlags; writeONNXEnv = WriteONNXEnv })

	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	t.Cleanup(func() { os.Chdir(cwd) })
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Write Local Environment")
	testutil.AssertNoError(t, WriteLocalEnv(), "write local environment files")
	logger.SectionEnd("Write Local Environment")

	logger.SectionStart("Verify Files Created")
	if _, err := os.Stat("config/env/llama_env.sh"); err != nil {
		testutil.AssertNoError(t, err, "llama_env.sh should exist")
	}
	if _, err := os.Stat("config/env/onnx_env.sh"); err != nil {
		testutil.AssertNoError(t, err, "onnx_env.sh should exist")
	}
	logger.Success("All environment files created successfully")
	logger.SectionEnd("Verify Files Created")
}

func TestWriteLlamaEnvTrimColon(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	dir := t.TempDir()
	t.Setenv("PKG_CONFIG_PATH", "")
	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	t.Cleanup(func() { llamaFlags = LlamaFlags })

	arch := runtime.GOARCH
	pcDir := filepath.Join(dir, "third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	testutil.AssertNoError(t, os.MkdirAll(pcDir, 0o755), "create pkgconfig directory")

	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	t.Cleanup(func() { os.Chdir(cwd) })
	t.Setenv("FLUXIBRI_REPO_ROOT", dir)
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Write Llama Environment")
	testutil.AssertNoError(t, WriteLlamaEnv(), "write llama environment")
	logger.SectionEnd("Write Llama Environment")

	logger.SectionStart("Verify PKG_CONFIG_PATH")
	b, err := os.ReadFile("config/env/llama_env.sh")
	testutil.AssertNoError(t, err, "read environment file")

	content := string(b)
	testutil.AssertTrue(t, strings.Contains(content, "PKG_CONFIG_PATH="), "PKG_CONFIG_PATH should be present")

	absPC, _ := filepath.Abs(pcDir)
	line := fmt.Sprintf("PKG_CONFIG_PATH=\"%s", absPC)
	testutil.AssertFalse(t, strings.Contains(content, line+":"), "PKG_CONFIG_PATH should not have trailing colon")
	logger.Success("PKG_CONFIG_PATH correctly trimmed")
	logger.SectionEnd("Verify PKG_CONFIG_PATH")
}

func TestWriteLlamaEnvNoDir(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
	dir := t.TempDir()
	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	t.Cleanup(func() { llamaFlags = LlamaFlags })

	cwd, _ := os.Getwd()
	testutil.AssertNoError(t, os.Chdir(dir), "change to temp directory")
	t.Cleanup(func() { os.Chdir(cwd) })
	t.Setenv("FLUXIBRI_REPO_ROOT", dir)
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Write Llama Environment")
	testutil.AssertNoError(t, WriteLlamaEnv(), "write llama environment")
	logger.SectionEnd("Write Llama Environment")

	logger.SectionStart("Verify No PKG_CONFIG_PATH")
	b, err := os.ReadFile("config/env/llama_env.sh")
	testutil.AssertNoError(t, err, "read environment file")

	content := string(b)
	testutil.AssertFalse(t, strings.Contains(content, "PKG_CONFIG_PATH"), "PKG_CONFIG_PATH should not be present when no directory exists")
	logger.Success("PKG_CONFIG_PATH correctly omitted")
	logger.SectionEnd("Verify No PKG_CONFIG_PATH")
}
