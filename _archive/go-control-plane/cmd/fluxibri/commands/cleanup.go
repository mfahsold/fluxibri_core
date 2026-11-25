// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
)

// CleanupDeps bundles external interactions for the cleanup command.
type CleanupDeps struct {
	ExecCommand func(name string, args ...string) *exec.Cmd
	LookPath    func(string) (string, error)
}

type cleanupOptions struct {
	Force        bool
	PruneVolumes bool
	Profiles     []string
	PruneBuilder bool
	SkipPrune    bool
	ResetDaemon  bool
	Verbose      bool
}

// NewCleanupCommand returns the cleanup Cobra command with injectable dependencies.
func NewCleanupCommand(deps CleanupDeps) *cobra.Command {
	if deps.ExecCommand == nil {
		deps.ExecCommand = exec.Command
	}
	if deps.LookPath == nil {
		deps.LookPath = exec.LookPath
	}

	opts := cleanupOptions{}
	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "Clean up Docker resources",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCleanup(cmd, args, opts, deps)
		},
	}

	cmd.Flags().BoolVarP(&opts.Force, "force", "f", false, "skip confirmation prompts")
	cmd.Flags().BoolVar(&opts.PruneVolumes, "prune-volumes", false, "remove unused volumes")
	cmd.Flags().StringSliceVar(&opts.Profiles, "profile", nil, "docker compose profile to clean")
	cmd.Flags().BoolVar(&opts.PruneBuilder, "prune-builder", false, "remove BuildKit cache")
	cmd.Flags().BoolVar(&opts.SkipPrune, "skip-prune", false, "skip docker system prune")
	cmd.Flags().BoolVar(&opts.ResetDaemon, "reset-daemon", false, "wipe Docker data dir and restart")
	cmd.Flags().BoolVarP(&opts.Verbose, "verbose", "v", false, "print docker commands")

	return cmd
}

func runCleanup(cmd *cobra.Command, _ []string, opts cleanupOptions, deps CleanupDeps) error {
	out := cmd.OutOrStdout()
	errOut := cmd.ErrOrStderr()

	base, _ := filepath.Abs(".")
	composeDir := filepath.Join(base, "deploy", "compose")
	simpleFile := filepath.Join(composeDir, "simple-compose.yml")
	defaultFile := filepath.Join(composeDir, "docker-compose.yml")
	composeFile := defaultFile
	if _, err := os.Stat(simpleFile); err == nil {
		composeFile = simpleFile
	}

	composeArgs := []string{"compose", "-f", composeFile}
	for _, p := range opts.Profiles {
		composeArgs = append(composeArgs, "--profile", p)
	}
	composeArgs = append(composeArgs, "down")
	if err := runCommand(deps.ExecCommand, out, errOut, opts.Verbose, "docker", composeArgs...); err != nil {
		return fmt.Errorf("docker compose down: %w", err)
	}

	if !opts.SkipPrune {
		pruneArgs := []string{"system", "prune"}
		if opts.PruneVolumes {
			pruneArgs = append(pruneArgs, "--volumes")
		}
		if opts.Force {
			pruneArgs = append(pruneArgs, "-f")
		}
		if err := runCommand(deps.ExecCommand, out, errOut, opts.Verbose, "docker", pruneArgs...); err != nil {
			return fmt.Errorf("docker system prune: %w", err)
		}
	}

	if opts.PruneBuilder {
		builderArgs := []string{"builder", "prune", "-a"}
		if opts.Force {
			builderArgs = append(builderArgs, "-f")
		}
		if err := runCommand(deps.ExecCommand, out, errOut, opts.Verbose, "docker", builderArgs...); err != nil {
			return fmt.Errorf("docker builder prune: %w", err)
		}
	}

	if opts.ResetDaemon {
		if runtime.GOOS != "linux" {
			return errors.New("docker daemon reset only supported on Linux")
		}
		if _, err := deps.LookPath("systemctl"); err != nil {
			return errors.New("systemctl not found: cannot reset docker daemon")
		}
		if err := runCommand(deps.ExecCommand, out, errOut, opts.Verbose, "sudo", "systemctl", "stop", "docker"); err != nil {
			return fmt.Errorf("stop docker: %w", err)
		}
		paths := []string{"/var/lib/docker", "/var/lib/containerd"}
		if home := config.GetEnvDirect("HOME"); home != "" {
			if extra := filepath.Join(home, ".local/share/docker"); pathExists(extra) {
				paths = append(paths, extra)
			}
		}
		for _, p := range paths {
			if err := runCommand(deps.ExecCommand, out, errOut, opts.Verbose, "sudo", "rm", "-rf", p); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
		}
		if err := runCommand(deps.ExecCommand, out, errOut, opts.Verbose, "sudo", "systemctl", "start", "docker"); err != nil {
			return fmt.Errorf("start docker: %w", err)
		}
	}

	return nil
}

func runCommand(execFn func(string, ...string) *exec.Cmd, out, errOut io.Writer, verbose bool, name string, args ...string) error {
	cmd := execFn(name, args...)
	if verbose {
		fmt.Fprintf(out, "+ %s %s\n", name, strings.Join(args, " "))
	}
	cmd.Stdout = out
	cmd.Stderr = errOut
	return cmd.Run()
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
