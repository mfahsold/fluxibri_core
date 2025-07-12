//go:build darwin

package main

import (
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
		calls = append(calls, name+" "+strings.Join(args, " "))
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

	if err := runInstall(true, false); err != nil {
		t.Fatalf("runInstall: %v", err)
	}

	expected := []string{
		"brew update",
		"brew install git git-lfs go cmake pkg-config redis curl pre-commit",
		"bash scripts/setup_redisearch.sh",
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
