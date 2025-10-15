// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bytes"
	"io"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewVersionCommandPrintsGitSha(t *testing.T) {
	cmd := NewVersionCommand(func(name string, args ...string) *exec.Cmd {
		return exec.Command("echo", "abc123")
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(io.Discard)

	require.NoError(t, cmd.Execute())
	require.Equal(t, "fluxibri abc123\n", buf.String())
}

func TestNewVersionCommandFallsBackToDev(t *testing.T) {
	cmd := NewVersionCommand(func(name string, args ...string) *exec.Cmd {
		return nil
	})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(io.Discard)

	require.NoError(t, cmd.Execute())
	require.Equal(t, "fluxibri dev\n", buf.String())
}
