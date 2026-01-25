// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRunBootstrapWorkerSudo(t *testing.T) {
	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return exec.Command("true")
	}
	getEuid = func() int { return 1000 }
	defer func() { execCommand = exec.Command; getEuid = os.Geteuid }()

	if err := runBootstrapWorker(true, true, false, "", "", ""); err != nil {
		t.Fatalf("runBootstrapWorker: %v", err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "sudo ") {
		t.Fatalf("expected sudo call, got %v", calls)
	}
}

func TestRunBootstrapWorkerInvalidRepoURL(t *testing.T) {
	execCommand = func(name string, args ...string) *exec.Cmd {
		return exec.Command("true")
	}
	getEuid = func() int { return 0 }
	if err := os.Setenv("REPO_URL", "https://example.com/repo.git && rm -rf /"); err != nil {
		t.Fatalf("Setenv: %v", err)
	}
	defer func() {
		execCommand = exec.Command
		getEuid = os.Geteuid
		if err := os.Unsetenv("REPO_URL"); err != nil {
			t.Fatalf("Unsetenv: %v", err)
		}
	}()

	if err := runBootstrapWorker(true, true, false, "", "", ""); err == nil {
		t.Fatalf("expected error for invalid repo URL")
	}
}
