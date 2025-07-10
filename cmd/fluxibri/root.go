package main

import (
	"fmt"
	"os"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/spf13/cobra"
)

func newRootCmd() (*cobra.Command, *bool) {
	rootCmd := &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
	var debug bool
	rootCmd.AddCommand(newDevUpCmd(&debug))
	rootCmd.AddCommand(newDevStackCmd(&debug))
	rootCmd.AddCommand(newInstallCmd())
	rootCmd.AddCommand(newCheckCmd())
	rootCmd.AddCommand(newEnvInfoCmd())
	rootCmd.AddCommand(newLogsCmd())
	rootCmd.AddCommand(newCleanupCmd())
	rootCmd.AddCommand(newPromptCmd())
	rootCmd.AddCommand(newPullCmd())
	rootCmd.AddCommand(newModelCmd(&debug))
	rootCmd.AddCommand(newAPICmd(&debug))
	return rootCmd, &debug
}

func RunE() error {
	if err := config.LoadAll(); err != nil {
		return err
	}
	config.ApplyCGOEnv()

	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	file := os.Getenv("LOG_FILE")
	if file == "" {
		file = "logs/fluxi.log"
	}
	if err := logging.InitWithFile(level, file); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

	rootCmd, _ := newRootCmd()
	if err := rootCmd.Execute(); err != nil {
		return err
	}
	return nil
}
