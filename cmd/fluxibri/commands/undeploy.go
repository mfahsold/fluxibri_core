// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

// NewUndeployCommand returns a cobra command for removing services.
func NewUndeployCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "undeploy [service]",
		Short: "Remove a service from the cluster",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service := args[0]
			return runUndeploy(service)
		},
	}

	return cmd
}

func runUndeploy(service string) error {
	manifestPath := ""
	paths := []string{
		filepath.Join("deploy", "k3s", service),
		filepath.Join("deploy", "k3s", "apps", service),
		filepath.Join("deploy", "k3s", "llama-box"),
	}

	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(p, "kustomization.yaml")); err == nil {
			manifestPath = p
			break
		}
	}

	if manifestPath == "" {
		return fmt.Errorf("no K8s manifests found for service: %s", service)
	}

	fmt.Printf("🗑️  Undeploying service: %s (from %s)\n", service, manifestPath)
	deleteCmd := exec.Command("kubectl", "delete", "-k", manifestPath, "--ignore-not-found=true")
	deleteCmd.Stdout = os.Stdout
	deleteCmd.Stderr = os.Stderr

	return deleteCmd.Run()
}
