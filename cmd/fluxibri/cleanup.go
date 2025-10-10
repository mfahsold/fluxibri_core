// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
)

var (
	cleanForce       bool
	cleanPruneVol    bool
	cleanProfiles    []string
	cleanPruneBuild  bool
	cleanSkipPrune   bool
	cleanResetDaemon bool
	cleanVerbose     bool
)

func runCleanup(cmd *cobra.Command, args []string) error {
	base, _ := filepath.Abs(".")
	// Prefer simple-compose.yml if present for consistency, else fallback to docker-compose.yml
	composeDir := filepath.Join(base, "deploy", "compose")
	simpleFile := filepath.Join(composeDir, "simple-compose.yml")
	defaultFile := filepath.Join(composeDir, "docker-compose.yml")
	composeFile := defaultFile
	if _, err := os.Stat(simpleFile); err == nil {
		composeFile = simpleFile
	}
	composeArgs := []string{"compose", "-f", composeFile}
	for _, p := range cleanProfiles {
		composeArgs = append(composeArgs, "--profile", p)
	}
	composeArgs = append(composeArgs, "down")
	c := execCommand("docker", composeArgs...)
	if cleanVerbose {
		fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
	}
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("docker compose down: %w", err)
	}

	if !cleanSkipPrune {
		pruneArgs := []string{"system", "prune"}
		if cleanPruneVol {
			pruneArgs = append(pruneArgs, "--volumes")
		}
		if cleanForce {
			pruneArgs = append(pruneArgs, "-f")
		}
		c = execCommand("docker", pruneArgs...)
		if cleanVerbose {
			fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
		}
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("docker system prune: %w", err)
		}
	}

	if cleanPruneBuild {
		args := []string{"builder", "prune", "-a"}
		if cleanForce {
			args = append(args, "-f")
		}
		c = execCommand("docker", args...)
		if cleanVerbose {
			fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
		}
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("docker builder prune: %w", err)
		}
	}

	if cleanResetDaemon {
		if runtime.GOOS != "linux" {
			return errors.New("docker daemon reset only supported on Linux")
		}
		if _, err := lookPath("systemctl"); err != nil {
			return errors.New("systemctl not found: cannot reset docker daemon")
		}
		c := execCommand("sudo", "systemctl", "stop", "docker")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("stop docker: %w", err)
		}
		paths := []string{"/var/lib/docker", "/var/lib/containerd"}
		home := filepath.Join(config.GetEnvDirect("HOME"), ".local/share/docker")
		if _, err := os.Stat(home); err == nil {
			paths = append(paths, home)
		}
		for _, p := range paths {
			rm := execCommand("sudo", "rm", "-rf", p)
			rm.Stdout = os.Stdout
			rm.Stderr = os.Stderr
			if err := rm.Run(); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
		}
		c = execCommand("sudo", "systemctl", "start", "docker")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("start docker: %w", err)
		}
	}
	return nil
}
