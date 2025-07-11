package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCleanupDefault(t *testing.T) {
	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return exec.Command("true")
	}
	lookPath = func(file string) (string, error) { return "/usr/bin/" + file, nil }
	defer func() { execCommand = exec.Command; lookPath = exec.LookPath }()

	cleanForce = false
	cleanPruneVol = false
	cleanProfiles = nil
	cleanPruneBuild = false
	cleanSkipPrune = false
	cleanResetDaemon = false
	cleanVerbose = false

	if err := runCleanup(nil, nil); err != nil {
		t.Fatalf("runCleanup: %v", err)
	}

	base, _ := filepath.Abs(".")
	composeFile := filepath.Join(base, "deploy/compose/docker-compose.yml")
	expected := []string{
		"docker compose -f " + composeFile + " down",
		"docker system prune",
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

func TestRunCleanupAllFlags(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("HOME", dir)
	extra := filepath.Join(dir, ".local/share/docker")
	os.MkdirAll(extra, 0o755)

	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return exec.Command("true")
	}
	lookPath = func(file string) (string, error) { return "/usr/bin/" + file, nil }
	defer func() { execCommand = exec.Command; lookPath = exec.LookPath }()

	cleanForce = true
	cleanPruneVol = true
	cleanProfiles = []string{"worker_small", "retriever"}
	cleanPruneBuild = true
	cleanSkipPrune = false
	cleanResetDaemon = true
	cleanVerbose = false

	if err := runCleanup(nil, nil); err != nil {
		t.Fatalf("runCleanup: %v", err)
	}

	base, _ := filepath.Abs(".")
	composeFile := filepath.Join(base, "deploy/compose/docker-compose.yml")
	expected := []string{
		"docker compose -f " + composeFile + " --profile worker_small --profile retriever down",
		"docker system prune --volumes -f",
		"docker builder prune -a -f",
		"sudo systemctl stop docker",
		"sudo rm -rf /var/lib/docker",
		"sudo rm -rf /var/lib/containerd",
		"sudo rm -rf " + extra,
		"sudo systemctl start docker",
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
