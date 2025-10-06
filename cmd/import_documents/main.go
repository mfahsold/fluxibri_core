// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"
)

var targetDir string

func run(cmd *cobra.Command, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("source directory required")
	}
	src := args[0]
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("source directory '%s' not found", src)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".txt" {
			continue
		}
		srcPath := filepath.Join(src, e.Name())
		dstPath := filepath.Join(targetDir, e.Name())
		in, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		out, err := os.Create(dstPath)
		if err != nil {
			in.Close()
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			in.Close()
			out.Close()
			return err
		}
		in.Close()
		out.Close()
		fmt.Printf("Copied %s -> %s\n", srcPath, dstPath)
	}
	fmt.Println("Documents copied to", targetDir)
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

	def := cfgpkg.GetStringWithFallback("CTX_DOC_DIR", filepath.Join("context_builder", "documents"))
	root := &cobra.Command{Use: "import_documents <src_dir>", Short: "Copy .txt files", RunE: run}
	root.Flags().StringVar(&targetDir, "target", def, "destination directory")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
