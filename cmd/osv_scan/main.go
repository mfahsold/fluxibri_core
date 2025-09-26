// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	json "github.com/goccy/go-json"

	"github.com/mfahsold/fluxibri_core/pkg/logging"

	"github.com/spf13/cobra"
)

var (
	cfgFile string
	outFile string
)

func run(cmd *cobra.Command, args []string) error {
	osv, err := exec.LookPath("osv-scanner")
	if err != nil {
		return fmt.Errorf("osv-scanner not found in PATH")
	}
	base, _ := filepath.Abs(".")
	cfg := filepath.Join(base, cfgFile)
	outPath := filepath.Join(base, outFile)
	c := exec.Command(osv, "--format=json", "--config="+cfg, "--recursive", base)
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	c.Stdout = f
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return err
	}

	// quick summary
	var report struct {
		Results []struct {
			Packages []struct {
				Vulns []any `json:"vulns"`
			} `json:"packages"`
		} `json:"results"`
	}
	if data, err := os.ReadFile(outPath); err == nil {
		if err := json.Unmarshal(data, &report); err == nil {
			count := 0
			for _, r := range report.Results {
				for _, p := range r.Packages {
					count += len(p.Vulns)
				}
			}
			fmt.Println("vulnerabilities found:", count)
		}
	}
	fmt.Println("\u2713 osv-scanner report written to", outPath)
	return nil
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "osv_scan", Short: "Run osv-scanner", RunE: run}
	root.Flags().StringVar(&cfgFile, "config", ".osv-scanner.toml", "config file")
	root.Flags().StringVar(&outFile, "out", "osv-report.json", "output path")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
