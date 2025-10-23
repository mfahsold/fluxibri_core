// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/mfahsold/fluxibri_core/tests"

	"github.com/spf13/cobra"
)

func unsetPathVars(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"SMALL_MODEL_PATH", "MICRO_MODEL_PATH", "BIG_MODEL_PATH", "ONNX_MODEL_PATH", "LATENT_MODEL_PATH",
		"SMALL_MODEL_REPO", "MICRO_MODEL_REPO", "BIG_MODEL_REPO", "ONNX_MODEL_REPO", "LATENT_MODEL_REPO",
	} {
		t.Setenv(k, "")
	}
}

func TestEnvPathExpand(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	unsetPathVars(t)
	t.Setenv("HOME", "/home/test")
	t.Setenv("FOO", "$HOME/bar")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Path Expansion")
	got := envPath("FOO")
	testutil.AssertEqual(t, "/home/test/bar", got, "expanded path")
	logger.Success("Path expansion works correctly")
	logger.SectionEnd("Test Path Expansion")
}

func TestTargetPathDefault(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	cache := t.TempDir()
	t.Setenv("MODEL_CACHE", cache)
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Target Path")
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	want := filepath.Join(cache, "m.gguf")
	testutil.AssertEqual(t, want, got, "target path")
	logger.Success("Default target path computed correctly")
	logger.SectionEnd("Test Target Path")
}

func TestTargetPathHome(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	t.Setenv("MODEL_CACHE", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Target Path")
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	want := filepath.Join(home, "fluxibri-models", "m.gguf")
	testutil.AssertEqual(t, want, got, "target path")
	logger.Success("Home-based target path computed correctly")
	logger.SectionEnd("Test Target Path")
}

func TestTargetPathAlias(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	t.Setenv("PHI3_PATH", "/opt/phi3.gguf")
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Target Path")
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	testutil.AssertEqual(t, "/opt/phi3.gguf", got, "target path with alias")
	logger.Success("Alias-based target path resolved correctly")
	logger.SectionEnd("Test Target Path")
}

func TestRunMissingRepo(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaLib(t)
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	cmd := &cobra.Command{}
	noDotenv = true
	t.Setenv("NO_DOTENV", "1")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Run")
	err := run(cmd, nil)
	testutil.AssertError(t, err, "expected error for missing repo")
	logger.Success("Error correctly returned for missing repository")
	logger.SectionEnd("Test Run")
}

func TestDownloadPermissionMessage(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaLib(t)
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	tmp := t.TempDir()
	cache := filepath.Join(tmp, "cache")
	if err := os.Mkdir(cache, 0o555); err != nil {
		testutil.AssertNoError(t, err, "create cache directory")
	}
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Setup Mocks")
	oldPull := pull
	defer func() { pull = oldPull }()
	pull = func(src, dest, reg, want string, check bool, progress func(int64, int64)) (string, error) {
		cmd := exec.Command("touch", dest)
		// Set credentials only on Unix systems
		// Note: syscall.Credential is Unix-specific, using alternative approach for cross-platform compatibility
		if err := cmd.Run(); err != nil {
			return "", &os.PathError{Op: "open", Path: dest, Err: os.ErrPermission}
		}
		return "", nil
	}
	oldDownload := doDownload
	defer func() { doDownload = oldDownload }()
	doDownload = true
	noDotenv = true
	t.Setenv("SMALL_MODEL_REPO", "repo/m.gguf")
	t.Setenv("MODEL_CACHE", cache)
	logger.SectionEnd("Setup Mocks")

	logger.SectionStart("Test Download")
	err := run(&cobra.Command{}, nil)
	testutil.AssertError(t, err, "expected permission error")
	testutil.AssertTrue(t, errors.Is(err, os.ErrPermission), "permission error propagated")
	want := "open " + filepath.Join(cache, "m.gguf") + ": permission denied: set MODEL_CACHE to a writable directory"
	testutil.AssertEqual(t, want, err.Error(), "error message")
	logger.Success("Permission error handled correctly")
	logger.SectionEnd("Test Download")
}

func TestRunSkipsDownloadWithoutFlag(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaLib(t)
	unsetPathVars(t)
	oldPull := pull
	defer func() { pull = oldPull }()
	called := false
	pull = func(src, dest, reg, want string, check bool, progress func(int64, int64)) (string, error) {
		called = true
		return "", nil
	}
	oldDownload := doDownload
	defer func() { doDownload = oldDownload }()
	noDotenv = true
	t.Setenv("NO_DOTENV", "1")
	doDownload = false
	t.Setenv("SMALL_MODEL_REPO", "repo/m.gguf")
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Run")
	err := run(&cobra.Command{}, nil)
	testutil.AssertNoError(t, err, "run without download flag")
	testutil.AssertFalse(t, called, "download should not be triggered")
	logger.Success("Download correctly skipped without flag")
	logger.SectionEnd("Test Run")
}

func TestRunDownloadsWithFlag(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaLib(t)
	unsetPathVars(t)
	oldPull := pull
	defer func() { pull = oldPull }()
	called := false
	pull = func(src, dest, reg, want string, check bool, progress func(int64, int64)) (string, error) {
		called = true
		return "", nil
	}
	oldDownload := doDownload
	defer func() { doDownload = oldDownload }()
	noDotenv = true
	t.Setenv("NO_DOTENV", "1")
	doDownload = true
	t.Setenv("SMALL_MODEL_REPO", "repo/m.gguf")
	dest := filepath.Join(t.TempDir(), "m.gguf")
	t.Setenv("SMALL_MODEL_PATH", dest)
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Run")
	err := run(&cobra.Command{}, nil)
	testutil.AssertNoError(t, err, "run with download flag")
	testutil.AssertTrue(t, called, "download should be triggered")
	logger.Success("Download correctly triggered with flag")
	logger.SectionEnd("Test Run")
}

func TestDownloadNestedResolvePath(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaLib(t)
	unsetPathVars(t)
	oldPull := pull
	defer func() { pull = oldPull }()
	var gotSrc string
	pull = func(src, dest, reg, want string, check bool, progress func(int64, int64)) (string, error) {
		gotSrc = src
		return "", nil
	}
	oldDownload := doDownload
	defer func() { doDownload = oldDownload }()
	doDownload = true
	noDotenv = true
	t.Setenv("NO_DOTENV", "1")
	repo := "microsoft/Phi-3-mini-4k-instruct-onnx"
	dest := filepath.Join(t.TempDir(), "phi-3-mini-4k-instruct", "cpu-int4-rtn-block-32", "phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx")
	t.Setenv("ONNX_MODEL_REPO", repo)
	t.Setenv("ONNX_MODEL_PATH", dest)
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Download")
	if err := download("ONNX_MODEL_REPO", "ONNX_MODEL_PATH"); err != nil {
		testutil.AssertNoError(t, err, "download operation")
	}
	want := repo + "/resolve/main/cpu_and_mobile/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx"
	testutil.AssertEqual(t, want, gotSrc, "source URL")
	logger.Success("Nested resolve path computed correctly")
	logger.SectionEnd("Test Download")
}

func TestDownloadNestedResolveRepoPrefix(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment")
	tests.RequireLlamaLib(t)
	unsetPathVars(t)
	oldPull := pull
	defer func() { pull = oldPull }()
	var gotSrc string
	pull = func(src, dest, reg, want string, check bool, progress func(int64, int64)) (string, error) {
		gotSrc = src
		return "", nil
	}
	oldDownload := doDownload
	defer func() { doDownload = oldDownload }()
	doDownload = true
	noDotenv = true
	t.Setenv("NO_DOTENV", "1")
	repo := "microsoft/Phi-3-mini-4k-instruct-onnx/resolve/main/cpu_and_mobile/cpu-int4-rtn-block-32"
	dest := filepath.Join(t.TempDir(), "phi-3-mini-4k-instruct", "cpu-int4-rtn-block-32", "phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx")
	t.Setenv("ONNX_MODEL_REPO", repo)
	t.Setenv("ONNX_MODEL_PATH", dest)
	logger.SectionEnd("Setup Environment")

	logger.SectionStart("Test Download")
	if err := download("ONNX_MODEL_REPO", "ONNX_MODEL_PATH"); err != nil {
		testutil.AssertNoError(t, err, "download operation")
	}
	want := repo + "/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx"
	testutil.AssertEqual(t, want, gotSrc, "source URL")
	logger.Success("Nested resolve repo prefix computed correctly")
	logger.SectionEnd("Test Download")
}
