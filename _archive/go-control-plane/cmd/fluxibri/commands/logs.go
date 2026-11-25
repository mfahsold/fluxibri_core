// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"errors"

	"github.com/spf13/cobra"
)

// LogsViewer launches the interactive logs TUI.
type LogsViewer func(filter string) error

// LogsFollower streams logs to stdout.
type LogsFollower func(ctx context.Context, filter string) error

// LogsDeps encapsulates dependencies for the logs command.
type LogsDeps struct {
	Viewer   LogsViewer
	Follower LogsFollower
}

// NewLogsCommand returns the logs Cobra command.
func NewLogsCommand(deps LogsDeps) *cobra.Command {
	if deps.Viewer == nil {
		deps.Viewer = func(string) error { return errors.New("logs viewer not configured") }
	}
	if deps.Follower == nil {
		deps.Follower = func(context.Context, string) error { return errors.New("logs follower not configured") }
	}

	var plain bool
	var filter string

	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Stream orchestrator, worker and retriever logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			filterValue := filter
			if plain {
				err := deps.Follower(cmd.Context(), filterValue)
				if errors.Is(err, context.Canceled) {
					return nil
				}
				return err
			}
			return deps.Viewer(filterValue)
		},
	}

	cmd.Flags().BoolVar(&plain, "plain", false, "stream logs to stdout instead of opening the TUI")
	cmd.Flags().StringVar(&filter, "filter", "all", "restrict output to a service (all|orchestrator|retriever|worker)")

	return cmd
}
