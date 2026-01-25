// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestRunTUIPreflightRunsCommands(t *testing.T) {
	tmp := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() {
		_ = os.Chdir(oldWD)
	}()
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	fakeExe := filepath.Join(tmp, "fluxibri")
	if err := os.WriteFile(fakeExe, []byte{}, 0o755); err != nil {
		t.Fatalf("write fake exe: %v", err)
	}
	// Use runtime.GOARCH to match the actual architecture the test is running on
	archDir := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH)
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatalf("mk llama dir: %v", err)
	}
	for _, lib := range []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		if err := os.WriteFile(filepath.Join(archDir, lib), []byte{'0'}, 0o644); err != nil {
			t.Fatalf("touch %s: %v", lib, err)
		}
	}
	if err := os.MkdirAll("config/env", 0o755); err != nil {
		t.Fatalf("mk local_env: %v", err)
	}
	if err := os.WriteFile("config/env/llama_env.sh", []byte("export LLAMA=1\n"), 0o644); err != nil {
		t.Fatalf("write llama_env: %v", err)
	}
	if err := os.WriteFile(".env", []byte("CTX_STORE=warp\n"), 0o644); err != nil {
		t.Fatalf("write env: %v", err)
	}

	var commands []string
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		return exec.Command("true")
	}
	defer func() { execCommand = oldExec }()

	if err := runTUIPreflight(); err != nil {
		t.Fatalf("runTUIPreflight: %v", err)
	}

	var expected []string
	if !reflect.DeepEqual(commands, expected) {
		t.Fatalf("commands mismatch\nwant: %v\ngot:  %v", expected, commands)
	}
	matches, err := filepath.Glob(filepath.Join("logs", "tui_preflight_*.log"))
	if err != nil {
		t.Fatalf("glob logs: %v", err)
	}
	if len(matches) == 0 {
		t.Fatalf("expected log file, found none")
	}
}

func TestRunTUIPreflightMissingCLI(t *testing.T) {
	tmp := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	archDir := filepath.Join("third_party", "llama.cpp", "build", "amd64")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		t.Fatalf("mk llama dir: %v", err)
	}
	for _, lib := range []string{"libllama.a", "libggml-cpu.a", "libggml.a", "libggml-base.a"} {
		if err := os.WriteFile(filepath.Join(archDir, lib), []byte{'0'}, 0o644); err != nil {
			t.Fatalf("touch %s: %v", lib, err)
		}
	}
	if err := os.MkdirAll("config/env", 0o755); err != nil {
		t.Fatalf("mk local_env: %v", err)
	}
	if err := os.WriteFile("config/env/llama_env.sh", []byte("export LLAMA=1\n"), 0o644); err != nil {
		t.Fatalf("write llama_env: %v", err)
	}
	if err := os.WriteFile(".env", []byte("CTX_STORE=warp\n"), 0o644); err != nil {
		t.Fatalf("write env: %v", err)
	}

	if err := runTUIPreflight(); err == nil {
		t.Fatalf("expected error when CLI missing")
	} else if !strings.Contains(err.Error(), "fluxibri CLI not found") {
		t.Fatalf("unexpected error: %v", err)
	}
}
