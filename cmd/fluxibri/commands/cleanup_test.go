// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanupDefault(t *testing.T) {
	var calls []string
	deps := CleanupDeps{
		ExecCommand: func(name string, args ...string) *exec.Cmd {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return exec.Command("true")
		},
		LookPath: exec.LookPath,
	}

	cmd := NewCleanupCommand(deps)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	require.NoError(t, cmd.Execute())

	base, _ := filepath.Abs(".")
	composeFile := filepath.Join(base, "deploy/compose/docker-compose.yml")
	expected := []string{
		"docker compose -f " + composeFile + " down",
		"docker system prune",
	}
	require.Equal(t, expected, calls)
}

func TestCleanupAllFlags(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific test")
	}

	dir := t.TempDir()
	require.NoError(t, os.Setenv("HOME", dir))
	extra := filepath.Join(dir, ".local/share/docker")
	require.NoError(t, os.MkdirAll(extra, 0o755))

	var calls []string
	deps := CleanupDeps{
		ExecCommand: func(name string, args ...string) *exec.Cmd {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return exec.Command("true")
		},
		LookPath: func(binary string) (string, error) {
			return "/usr/bin/" + binary, nil
		},
	}

	cmd := NewCleanupCommand(deps)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{
		"--force",
		"--prune-volumes",
		"--profile", "worker_small",
		"--profile", "retriever",
		"--prune-builder",
		"--reset-daemon",
	})

	require.NoError(t, cmd.Execute())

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
	require.Equal(t, expected, calls)
}

func TestCleanupSystemctlMissing(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific test")
	}

	var calls []string
	deps := CleanupDeps{
		ExecCommand: func(name string, args ...string) *exec.Cmd {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return exec.Command("true")
		},
		LookPath: func(binary string) (string, error) {
			if binary == "systemctl" {
				return "", exec.ErrNotFound
			}
			return "/usr/bin/" + binary, nil
		},
	}

	cmd := NewCleanupCommand(deps)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--reset-daemon"})

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "systemctl not found")

	base, _ := filepath.Abs(".")
	composeFile := filepath.Join(base, "deploy/compose/docker-compose.yml")
	expected := []string{
		"docker compose -f " + composeFile + " down",
		"docker system prune",
	}
	require.Equal(t, expected, calls)
}
