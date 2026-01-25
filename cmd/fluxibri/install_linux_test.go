// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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

func TestRunInstallLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific")
	}
	if os.Getenv("CI") != "" {
		t.Skip("skip install on CI")
	}
	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, filepath.Base(name)+" "+strings.Join(args, " "))
		if filepath.Base(name) == "go" && len(args) == 1 && args[0] == "version" {
			return exec.Command("bash", "-c", "echo 'go version go1.23 linux/amd64'")
		}
		return exec.Command("true")
	}
	getEuid = func() int { return 1000 }
	defer func() { execCommand = exec.Command; getEuid = os.Geteuid }()

	dir := t.TempDir()
	stub := filepath.Join(dir, "apt-get")
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0"), 0755)
	stubCache := filepath.Join(dir, "apt-cache")
	os.WriteFile(stubCache, []byte("#!/bin/sh\nexit 0"), 0755)
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)

	os.Setenv("REQUIRED_GO", "1.25")
	defer os.Unsetenv("REQUIRED_GO")

	os.Setenv("MODEL_CACHE", filepath.Join(dir, "cache"))
	t.Cleanup(func() { os.Unsetenv("MODEL_CACHE") })

	libDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	os.MkdirAll(libDir, 0o755)
	os.WriteFile(filepath.Join(libDir, "libllama.a"), []byte("x"), 0o644)
	t.Cleanup(func() { os.RemoveAll(filepath.Join("third_party", "llama.cpp", "build")) })

	if err := runInstall(true, false); err != nil {
		t.Fatalf("runInstall: %v", err)
	}

	expected := []string{
		"sudo -v",
		"sudo apt-get update",
		"apt-cache show redis-stack-server",

		"sudo apt-get install -y docker.io docker-buildx-plugin build-essential cmake libcurl4-openssl-dev pkg-config golang-go git git-lfs curl gh gnupg redis-stack-server netcat-openbsd file gcc-aarch64-linux-gnu python3-pip pre-commit ffmpeg binutils libopus0 libopus-dev libqrencode-dev libzbar-dev docker-compose-plugin",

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

func TestRunInstallLinux_NoSudo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific")
	}
	if os.Getenv("CI") != "" {
		t.Skip("skip install on CI")
	}
	getEuid = func() int { return 1000 }
	lookPath = func(file string) (string, error) {
		if file == "sudo" {
			return "", exec.ErrNotFound
		}
		return exec.LookPath(file)
	}
	defer func() { getEuid = os.Geteuid; lookPath = exec.LookPath }()

	dir := t.TempDir()
	stub := filepath.Join(dir, "apt-get")
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0"), 0755)
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", dir+":"+oldPath)
	defer os.Setenv("PATH", oldPath)
	os.Setenv("MODEL_CACHE", filepath.Join(dir, "cache"))

	err := runInstall(true, false)
	if err == nil || !strings.Contains(err.Error(), "sudo not found") {
		t.Fatalf("expected sudo error, got %v", err)
	}
}
