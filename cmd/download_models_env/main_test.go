// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers"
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
	unsetPathVars(t)
	t.Setenv("HOME", "/home/test")
	t.Setenv("FOO", "$HOME/bar")
	if got := envPath("FOO"); got != "/home/test/bar" {
		t.Fatalf("envPath expand failed: %s", got)
	}
}

func TestTargetPathDefault(t *testing.T) {
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	cache := t.TempDir()
	t.Setenv("MODEL_CACHE", cache)
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	want := filepath.Join(cache, "m.gguf")
	if got != want {
		t.Fatalf("targetPath=%s want %s", got, want)
	}
}

func TestTargetPathHome(t *testing.T) {
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	t.Setenv("MODEL_CACHE", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	want := filepath.Join(home, "fluxibri-models", "m.gguf")
	if got != want {
		t.Fatalf("targetPath=%s want %s", got, want)
	}
}

func TestTargetPathAlias(t *testing.T) {
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	t.Setenv("PHI3_PATH", "/opt/phi3.gguf")
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	if got != "/opt/phi3.gguf" {
		t.Fatalf("alias not used: %s", got)
	}
}

func TestRunMissingRepo(t *testing.T) {
	tests.RequireLlamaLib(t)
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	cmd := &cobra.Command{}
	noDotenv = true
	t.Setenv("NO_DOTENV", "1")
	err := run(cmd, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDownloadPermissionMessage(t *testing.T) {
	tests.RequireLlamaLib(t)
	testhelpers.UnsetAliases(t)
	unsetPathVars(t)
	tmp := t.TempDir()
	cache := filepath.Join(tmp, "cache")
	if err := os.Mkdir(cache, 0o555); err != nil {
		t.Fatal(err)
	}

	oldPull := pull
	defer func() { pull = oldPull }()
	pull = func(src, dest, reg, want string, check bool, progress func(int64, int64)) (string, error) {
		cmd := exec.Command("touch", dest)
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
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
	err := run(&cobra.Command{}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("permission not propagated: %v", err)
	}
	want := "open " + filepath.Join(cache, "m.gguf") + ": permission denied: set MODEL_CACHE to a writable directory"
	if err.Error() != want {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSkipsDownloadWithoutFlag(t *testing.T) {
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
	err := run(&cobra.Command{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if called {
		t.Fatal("download triggered without flag")
	}
}

func TestRunDownloadsWithFlag(t *testing.T) {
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
	err := run(&cobra.Command{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("download not triggered")
	}
}

func TestDownloadNestedResolvePath(t *testing.T) {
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
	if err := download("ONNX_MODEL_REPO", "ONNX_MODEL_PATH"); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	want := repo + "/resolve/main/cpu_and_mobile/cpu-int4-rtn-block-32/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx"
	if gotSrc != want {
		t.Fatalf("src mismatch: got %q want %q", gotSrc, want)
	}
}

func TestDownloadNestedResolveRepoPrefix(t *testing.T) {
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
	if err := download("ONNX_MODEL_REPO", "ONNX_MODEL_PATH"); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	want := repo + "/phi3-mini-4k-instruct-cpu-int4-rtn-block-32.onnx"
	if gotSrc != want {
		t.Fatalf("src mismatch: got %q want %q", gotSrc, want)
	}
}
