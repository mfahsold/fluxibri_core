// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"

	"github.com/mfahsold/fluxibri_core/pkg/modelpull"
)

var registry string
var checkHeader bool

func pull(cmd *cobra.Command, args []string) error {
	src := args[0]
	dest := filepath.Base(src)
	if len(args) > 1 {
		dest = args[1]
	}
	want, _ := cmd.Flags().GetString("sha256")
	digest, err := modelpull.Pull(src, dest, registry, want, checkHeader, nil)
	if err != nil {
		return err
	}
	fmt.Println("saved to", dest)
	fmt.Println("sha256", digest)
	return nil
}

func RunE() error {
	if err := cfgpkg.LoadAll(); err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "model_fetcher"}
	pullCmd := &cobra.Command{
		Use:   "pull <source> [dest]",
		Short: "Download a GGUF model via HTTP",
		Args:  cobra.RangeArgs(1, 2),
		RunE:  pull,
	}
	pullCmd.Flags().String("sha256", "", "expected SHA256 of the file")
	pullCmd.Flags().StringVar(&registry, "registry", cfgpkg.GetStringWithFallback("MODEL_REGISTRY", ""), "model registry base URL")
	pullCmd.Flags().BoolVar(&checkHeader, "verify-header", false, "validate GGUF header")
	root.AddCommand(pullCmd)
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
