// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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

	var commands []string
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		return exec.Command("true")
	}
	defer func() { execCommand = oldExec }()

	oldGetExec := getExecutable
	getExecutable = func() (string, error) { return fakeExe, nil }
	defer func() { getExecutable = oldGetExec }()

	if err := runTUIPreflight(false, false, false); err != nil {
		t.Fatalf("runTUIPreflight: %v", err)
	}

	expected := []string{
		"go build -tags llama -o fluxibri ./cmd/fluxibri",
		fakeExe + " install --yes",
		fakeExe + " check --strict -v",
		fakeExe + " install stack --mode docker --build --compose=false --push=false -v",
	}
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

func TestRunTUIPreflightSkipOptions(t *testing.T) {
	tmp := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	fakeExe := filepath.Join(tmp, "fluxibri")
	if err := os.WriteFile(fakeExe, []byte{}, 0o755); err != nil {
		t.Fatalf("write fake exe: %v", err)
	}

	var commands []string
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		return exec.Command("true")
	}
	defer func() { execCommand = oldExec }()

	oldGetExec := getExecutable
	getExecutable = func() (string, error) { return fakeExe, nil }
	defer func() { getExecutable = oldGetExec }()

	if err := runTUIPreflight(true, true, true); err != nil {
		t.Fatalf("runTUIPreflight skip: %v", err)
	}

	expected := []string{
		fakeExe + " install --yes",
	}
	if !reflect.DeepEqual(commands, expected) {
		t.Fatalf("commands mismatch\nwant: %v\ngot:  %v", expected, commands)
	}
}
