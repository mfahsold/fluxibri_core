package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	composeFile := filepath.Join(base, "deploy/compose/docker-compose.yml")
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
		c := execCommand("sudo", "systemctl", "stop", "docker")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("stop docker: %w", err)
		}
		paths := []string{"/var/lib/docker", "/var/lib/containerd"}
		home := filepath.Join(os.Getenv("HOME"), ".local/share/docker")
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

func newCleanupCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "Clean up Docker resources",
		RunE:  runCleanup,
	}
	cmd.Flags().BoolVarP(&cleanForce, "force", "f", false, "skip confirmation prompts")
	cmd.Flags().BoolVar(&cleanPruneVol, "prune-volumes", false, "remove unused volumes")
	cmd.Flags().StringSliceVar(&cleanProfiles, "profile", nil, "docker compose profile to clean")
	cmd.Flags().BoolVar(&cleanPruneBuild, "prune-builder", false, "remove BuildKit cache")
	cmd.Flags().BoolVar(&cleanSkipPrune, "skip-prune", false, "skip docker system prune")
	cmd.Flags().BoolVar(&cleanResetDaemon, "reset-daemon", false, "wipe Docker data dir and restart")
	cmd.Flags().BoolVarP(&cleanVerbose, "verbose", "v", false, "print docker commands")
	return cmd
}
