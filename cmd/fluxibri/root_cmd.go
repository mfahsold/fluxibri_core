package main

import "github.com/spf13/cobra"

// newRootCmd assembles the main CLI command with all subcommands. It only
// defines command hierarchy for testing purposes.
func newRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
	rootCmd.AddCommand(&cobra.Command{Use: "dev-up"})
	rootCmd.AddCommand(&cobra.Command{Use: "devstack"})
	rootCmd.AddCommand(&cobra.Command{Use: "install"})
	rootCmd.AddCommand(&cobra.Command{Use: "check"})
	rootCmd.AddCommand(&cobra.Command{Use: "env-info"})
	rootCmd.AddCommand(&cobra.Command{Use: "logs"})
	rootCmd.AddCommand(&cobra.Command{Use: "cleanup"})
	rootCmd.AddCommand(&cobra.Command{Use: "prompt"})
	rootCmd.AddCommand(&cobra.Command{Use: "pull"})
	rootCmd.AddCommand(&cobra.Command{Use: "model"})
	rootCmd.AddCommand(&cobra.Command{Use: "api"})
	return rootCmd
}
