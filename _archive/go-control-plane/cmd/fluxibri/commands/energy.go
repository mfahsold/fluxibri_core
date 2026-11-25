// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"fmt"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/spf13/cobra"
)

// NewEnergyCommand returns a cobra command for managing cluster energy modes.
func NewEnergyCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "energy",
		Short: "Manage cluster energy modes",
	}

	var addr string
	cmd.PersistentFlags().StringVar(&addr, "addr", "", "orchestrator gRPC address (defaults to env configuration)")

	var dryRun bool
	setCmd := &cobra.Command{
		Use:   "set [eco|performance]",
		Short: "Set the cluster-wide energy mode",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mode := args[0]
			if mode != "eco" && mode != "performance" {
				return fmt.Errorf("invalid mode: %s (must be eco or performance)", mode)
			}

			if dryRun {
				fmt.Printf(" [DRY-RUN] Would set energy mode to: %s\n", mode)
				return nil
			}

			if addr == "" {
				addr = ResolveOrchestratorAddr()
			}

			conn, err := DialOrchestrator(addr)
			if err != nil {
				return fmt.Errorf("dial orchestrator: %w", err)
			}
			defer conn.Close()

			client := pb.NewOrchestratorClient(conn)
			ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
			defer cancel()

			_, err = client.SetEnergyMode(ctx, &pb.SetEnergyModeRequest{
				Mode: mode,
			})
			if err != nil {
				return fmt.Errorf("set energy mode: %w", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Successfully set energy mode to: %s\n", mode)
			return nil
		},
	}

	setCmd.Flags().BoolVarP(&dryRun, "dry-run", "d", false, "dry run mode")

	cmd.AddCommand(setCmd)
	return cmd
}
