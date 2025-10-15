// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// ExecRunner provides the signature used for executing external commands.
type ExecRunner func(name string, args ...string) *exec.Cmd

// NewVersionCommand returns a cobra.Command printing the Fluxibri CLI version.
func NewVersionCommand(execFn ExecRunner) *cobra.Command {
	if execFn == nil {
		execFn = exec.Command
	}
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print CLI version",
		RunE: func(cmd *cobra.Command, args []string) error {
			sha := "dev"
			if c := execFn("git", "rev-parse", "--short", "HEAD"); c != nil {
				if out, err := c.Output(); err == nil {
					if s := strings.TrimSpace(string(out)); s != "" {
						sha = s
					}
				}
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "fluxibri %s\n", sha)
			return err
		},
	}
	return cmd
}
