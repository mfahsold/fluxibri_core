// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func parseEnvInfo(out string) map[string]string {
	info := make(map[string]string)
	s := bufio.NewScanner(strings.NewReader(out))
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		switch {
		case strings.HasPrefix(line, "go version:"):
			info["go"] = strings.TrimSpace(line[len("go version:"):])
		case strings.HasPrefix(line, "os release:"):
			info["os"] = strings.TrimSpace(line[len("os release:"):])
		case strings.HasPrefix(line, "cpu:"):
			info["cpu"] = strings.TrimSpace(line[len("cpu:"):])
		case strings.HasPrefix(line, "docker:"):
			info["docker"] = strings.TrimSpace(line[len("docker:"):])
		default:
			if kv := strings.SplitN(line, "=", 2); len(kv) == 2 {
				info[kv[0]] = kv[1]
			}
		}
	}
	return info
}

func TestEnvInfoCommand(t *testing.T) {
	requireTool(t, "go")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer r.Close()
	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })
	defer w.Close()

	tmp := t.TempDir()
	os.Setenv("LOG_FILE", filepath.Join(tmp, "fluxi.log"))
	t.Cleanup(func() { os.Unsetenv("LOG_FILE") })

	origArgs := os.Args
	os.Args = []string{"fluxibri", "env-info"}
	t.Cleanup(func() { os.Args = origArgs })

	if err := RunE(); err != nil {
		t.Fatalf("RunE failed: %v", err)
	}

	w.Close()
	outBytes, _ := io.ReadAll(r)
	info := parseEnvInfo(string(outBytes))
	if info["go"] == "" {
		t.Fatalf("missing go info: %v", info)
	}
	if info["os"] == "" {
		t.Fatalf("missing os info: %v", info)
	}
}

func TestEnvInfoCommandNoDocker(t *testing.T) {
	requireTool(t, "go")
	tmpDir := t.TempDir()
	goPath, err := exec.LookPath(config.GoBinary())
	if err != nil {
		t.Skipf("go not found: %v", err)
	}
	if err := os.Symlink(goPath, filepath.Join(tmpDir, "go")); err != nil {
		t.Fatalf("symlink go: %v", err)
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmpDir)
	t.Cleanup(func() { os.Setenv("PATH", oldPath) })

	os.Setenv("LOG_FILE", filepath.Join(tmpDir, "fluxi.log"))
	t.Cleanup(func() { os.Unsetenv("LOG_FILE") })

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer r.Close()
	old := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = old })
	defer w.Close()

	origArgs := os.Args
	os.Args = []string{"fluxibri", "env-info"}
	t.Cleanup(func() { os.Args = origArgs })

	if err := RunE(); err != nil {
		t.Fatalf("RunE failed: %v", err)
	}

	w.Close()
	outBytes, _ := io.ReadAll(r)
	info := parseEnvInfo(string(outBytes))
	if d, ok := info["docker"]; !ok || !strings.Contains(d, "not found") {
		t.Fatalf("expected docker not found, got %q", d)
	}
}

func TestEnvInfoCommandNoPkgConfig(t *testing.T) {
	if _, err := exec.LookPath(config.GoBinary()); err != nil {
		t.Skipf("go not available: %v", err)
	}
	tmpDir := t.TempDir()
	goPath, err := exec.LookPath(config.GoBinary())
	if err != nil {
		t.Skipf("go not found: %v", err)
	}
	if err := os.Symlink(goPath, filepath.Join(tmpDir, "go")); err != nil {
		t.Fatalf("symlink go: %v", err)
	}
	oldPath := os.Getenv("PATH")
	os.Setenv("PATH", tmpDir)
	t.Cleanup(func() { os.Setenv("PATH", oldPath) })

	if _, err := exec.LookPath(config.PkgConfigBin()); err == nil {
		t.Fatalf("pkg-config unexpectedly in PATH")
	}

	os.Setenv("LOG_FILE", filepath.Join(tmpDir, "fluxi.log"))
	t.Cleanup(func() { os.Unsetenv("LOG_FILE") })

	origArgs := os.Args
	os.Args = []string{"fluxibri", "env-info"}
	t.Cleanup(func() { os.Args = origArgs })

	if err := RunE(); err != nil {
		t.Fatalf("RunE failed: %v", err)
	}
}
