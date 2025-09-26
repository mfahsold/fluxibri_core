// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	builderpkg "github.com/mfahsold/fluxibri_core/pkg/builder"
	"github.com/spf13/cobra"
)

func builderSetupCmd() *cobra.Command {
	var builderName string
	var nodesFile string
	var dryRun bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Configure Buildx builder",
		RunE: func(c *cobra.Command, args []string) error {
			opts := builderpkg.SetupOptions{Builder: builderName, NodesFile: nodesFile, DryRun: dryRun, Verbose: verbose}
			return builderpkg.Setup(opts)
		},
	}
	cmd.Flags().StringVar(&builderName, "builder", "llmbuilder", "builder name")
	cmd.Flags().StringVar(&nodesFile, "nodes", "infra/nodes.yaml", "node list file")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print commands only")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	return cmd
}

func builderCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "builder", Short: "Manage Buildx builder"}
	cmd.AddCommand(builderSetupCmd())
	return cmd
}
