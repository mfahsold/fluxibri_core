package main

import (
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
	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, name+" "+strings.Join(args, " "))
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

	cache := filepath.Join(dir, "cache")
	os.Setenv("MODEL_CACHE", cache)
	if err := runInstall(true, false); err != nil {
		t.Fatalf("runInstall: %v", err)
	}
	if fi, err := os.Stat(cache); err != nil || !fi.IsDir() {
		t.Fatalf("cache dir not created")
	}

	expected := []string{
		"sudo apt-get update",
		"apt-cache show redis-stack-server",
		"sudo apt-get install -y docker.io docker-buildx-plugin build-essential cmake libcurl4-openssl-dev pkg-config golang-go git git-lfs curl gh gnupg redis-stack-server netcat-openbsd file gcc-aarch64-linux-gnu python3-pip pre-commit",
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

func TestRunInstallLinux_NoSudo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific")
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
