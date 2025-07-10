package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var (
	force       bool
	pruneVol    bool
	profiles    []string
	pruneBuild  bool
	skipPrune   bool
	resetDaemon bool
	verbose     bool
)

func run(cmd *cobra.Command, args []string) error {
	base, _ := filepath.Abs(".")
	composeFile := filepath.Join(base, "deploy/compose/docker-compose.yml")
	composeArgs := []string{"compose", "-f", composeFile}
	for _, p := range profiles {
		composeArgs = append(composeArgs, "--profile", p)
	}
	composeArgs = append(composeArgs, "down")
	c := exec.Command("docker", composeArgs...)
	if verbose {
		fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
	}
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("docker compose down: %w", err)
	}

	if !skipPrune {
		pruneArgs := []string{"system", "prune"}
		if pruneVol {
			pruneArgs = append(pruneArgs, "--volumes")
		}
		if force {
			pruneArgs = append(pruneArgs, "-f")
		}
		c = exec.Command("docker", pruneArgs...)
		if verbose {
			fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
		}
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("docker system prune: %w", err)
		}
	}

	if pruneBuild {
		args := []string{"builder", "prune", "-a"}
		if force {
			args = append(args, "-f")
		}
		c = exec.Command("docker", args...)
		if verbose {
			fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
		}
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("docker builder prune: %w", err)
		}
	}

	if resetDaemon {
		c := exec.Command("sudo", "systemctl", "stop", "docker")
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
			rm := exec.Command("sudo", "rm", "-rf", p)
			rm.Stdout = os.Stdout
			rm.Stderr = os.Stderr
			if err := rm.Run(); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
		}
		c = exec.Command("sudo", "systemctl", "start", "docker")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("start docker: %w", err)
		}
	}
	return nil
}

func RunE() error {
	root := &cobra.Command{Use: "cleanup_env", Short: "Clean up Docker resources", RunE: run}
	root.Flags().BoolVarP(&force, "force", "f", false, "skip confirmation prompts")
	root.Flags().BoolVar(&pruneVol, "prune-volumes", false, "remove unused volumes")
	root.Flags().StringSliceVar(&profiles, "profile", nil, "docker compose profile to clean")
	root.Flags().BoolVar(&pruneBuild, "prune-builder", false, "remove BuildKit cache")
	root.Flags().BoolVar(&skipPrune, "skip-prune", false, "skip docker system prune")
	root.Flags().BoolVar(&resetDaemon, "reset-daemon", false, "wipe Docker data dir and restart")
	root.Flags().BoolVarP(&verbose, "verbose", "v", false, "print docker commands")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
