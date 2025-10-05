// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/tests"
)

func chdirRepoRoot(t *testing.T) func() {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := os.Getenv("FLUXIBRI_REPO_ROOT")
	if repoRoot == "" {
		var err error
		repoRoot, err = filepath.Abs("../..")
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chdir(repoRoot); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWaitForRegistryTimeout(t *testing.T) {
	oldDial := dialTimeout
	dialTimeout = func(network, addr string, timeout time.Duration) (net.Conn, error) {
		return nil, errors.New("fail")
	}
	oldSleep := registryPollSleep
	registryPollSleep = 5 * time.Millisecond
	defer func() {
		dialTimeout = oldDial
		registryPollSleep = oldSleep
	}()
	start := time.Now()
	deadline := 30 * time.Millisecond
	if err := waitForRegistry("127.0.0.1", "1", deadline); err == nil {
		t.Fatal("expected error")
	}
	if time.Since(start) < deadline {
		t.Fatalf("waitForRegistry returned too soon: %v", time.Since(start))
	}
}

func TestBuildFailsWhenRegistryUnreachable(t *testing.T) {
	tests.RequireLlamaEnv(t)
	oldCmd := ExecCommand
	oldDial := dialTimeout
	oldLoad := loadConfig
	oldSleep := registryPollSleep
	defer func() {
		ExecCommand = oldCmd
		dialTimeout = oldDial
		loadConfig = oldLoad
		registryPollSleep = oldSleep
	}()

	var called []string
	composeCalled := false
	// Mock all commands to avoid side effects and record invocations.
	ExecCommand = func(name string, args ...string) *exec.Cmd {
		called = append(called, name+" "+strings.Join(args, " "))
		if name == "docker" && len(args) > 0 {
			if args[0] == "compose" {
				composeCalled = true
			}
			if len(args) >= 2 && args[0] == "buildx" && args[1] == "version" {
				return exec.Command("bash", "-c", "echo buildx 0.11.0")
			}
		}
		return exec.Command("true")
	}
	dialTimeout = func(network, addr string, timeout time.Duration) (net.Conn, error) {
		return nil, errors.New("fail")
	}
	registryPollSleep = 5 * time.Millisecond
	loadConfig = func() error { return nil }
	cleanup := chdirRepoRoot(t)
	t.Cleanup(cleanup)
	if _, err := os.Stat("third_party/llama.cpp"); err != nil {
		t.Skipf("skipping: llama.cpp submodule missing (%v)", err)
	}
	tmp, err := os.MkdirTemp("", "cache")
	if err != nil {
		t.Fatal(err)
	}
	os.Setenv("CACHE_DIR", tmp)
	os.Setenv("REGISTRY_HOST", "127.0.0.1")
	os.Setenv("REGISTRY_PORT", "1")
	defer os.RemoveAll(tmp)

	err = Build("test", "linux/amd64", true, false)
	if err == nil {
		t.Fatal("expected error")
	}
	if !composeCalled {
		t.Fatalf("compose not called: %v", called)
	}
	expected := "docker compose -f docker-compose.registry.yml up -d"
	found := false
	for _, c := range called {
		if c == expected {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("unexpected docker compose args: %v", called)
	}
}

func TestBuildRunsSubmoduleUpdate(t *testing.T) {
	tests.RequireLlamaEnv(t)
	cleanup := chdirRepoRoot(t)
	t.Cleanup(cleanup)
	oldCmd := ExecCommand
	oldLoad := loadConfig
	defer func() { ExecCommand = oldCmd; loadConfig = oldLoad }()

	if _, err := os.Stat("third_party/llama.cpp"); err != nil {
		t.Skipf("skipping: llama.cpp submodule missing (%v)", err)
	}

	var called []string
	ExecCommand = func(name string, args ...string) *exec.Cmd {
		called = append(called, name+" "+strings.Join(args, " "))
		if name == "docker" && len(args) >= 2 && args[0] == "buildx" && args[1] == "version" {
			return exec.Command("bash", "-c", "echo buildx 0.11.0")
		}
		return exec.Command("true")
	}
	loadConfig = func() error { return nil }

	if err := Build("test", "linux/amd64", false, false); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	expected := "git submodule update --init third_party/llama.cpp"
	found := false
	for _, c := range called {
		if c == expected {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("submodule update not called: %v", called)
	}
}

func TestBuildFailsWhenSubmoduleMissing(t *testing.T) {
	oldCmd := ExecCommand
	oldLoad := loadConfig
	defer func() { ExecCommand = oldCmd; loadConfig = oldLoad }()

	var called []string
	ExecCommand = func(name string, args ...string) *exec.Cmd {
		called = append(called, name+" "+strings.Join(args, " "))
		if name == "docker" && len(args) >= 2 && args[0] == "buildx" && args[1] == "version" {
			return exec.Command("bash", "-c", "echo buildx 0.11.0")
		}
		return exec.Command("true")
	}
	loadConfig = func() error { return nil }

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "third_party", "llama.cpp"), 0o755); err != nil {
		t.Fatal(err)
	}

	cwd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
	})

	err := Build("test", "linux/amd64", false, false)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "git submodule update --init third_party/llama.cpp") {
		t.Fatalf("unexpected error: %v", err)
	}
}
