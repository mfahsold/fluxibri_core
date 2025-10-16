// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewMonitorCommandInvokesRunner(t *testing.T) {
	var called bool
	cmd := NewMonitorCommand(func() error {
		called = true
		return nil
	})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	require.NoError(t, cmd.Execute())
	require.True(t, called)
}

func TestNewMonitorCommandDefaultsToError(t *testing.T) {
	cmd := NewMonitorCommand(nil)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "monitor runner is not configured")
}
