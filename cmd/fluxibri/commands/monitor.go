// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"errors"

	"github.com/spf13/cobra"
)

// MonitorRunner represents the function used to launch the monitor TUI.
type MonitorRunner func() error

// NewMonitorCommand returns a cobra command that launches the monitor UI.
func NewMonitorCommand(run MonitorRunner) *cobra.Command {
	if run == nil {
		run = func() error { return errors.New("monitor runner is not configured") }
	}
	cmd := &cobra.Command{
		Use:   "monitor",
		Short: "Monitor service health and status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return run()
		},
	}
	return cmd
}
