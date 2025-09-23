// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunInstallDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin specific")
	}
	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, filepath.Base(name)+" "+strings.Join(args, " "))
		if filepath.Base(name) == "go" && len(args) == 1 && args[0] == "version" {
			return exec.Command("bash", "-c", "echo 'go version go1.23 darwin/amd64'")
		}
		return exec.Command("true")
	}
	defer func() { execCommand = exec.Command }()

	dir := t.TempDir()
	brew := filepath.Join(dir, "brew")
	os.WriteFile(brew, []byte("#!/bin/sh\nexit 0"), 0755)
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)
	os.Setenv("MODEL_CACHE", filepath.Join(dir, "cache"))

	os.Setenv("REQUIRED_GO", "1.25")
	defer os.Unsetenv("REQUIRED_GO")

	if err := runInstall(true, false); err != nil {
		t.Fatalf("runInstall: %v", err)
	}

	expected := []string{
		"brew update",
		"brew install git git-lfs go cmake pkg-config redis curl pre-commit ffmpeg",
		"go version",
		"bash scripts/install_go_local.sh " + fmt.Sprintf("go%s.%s-%s.tar.gz", requiredGoVersion(), runtime.GOOS, runtime.GOARCH),
	}
	if len(calls) != len(expected) {
		t.Fatalf("expected %d calls, got %d: %v", len(expected), len(calls), calls)
	}
	for i, exp := range expected {
		if calls[i] != exp {
			t.Errorf("call %d expected %q, got %q", i, exp, calls[i])
		}
	}
}
