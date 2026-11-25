// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"
)

// NewHardwareCommand returns a unified hardware resource and usage command.
func NewHardwareCommand(monitorFunc func() error) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hardware",
		Short: "Manage hardware resources and usage",
	}

	// 1. Monitor (TUI)
	cmd.AddCommand(NewMonitorCommand(monitorFunc))

	// 2. Nodes (Inventory)
	cmd.AddCommand(NewNodesCommand(NodesDeps{}))

	// 3. Energy
	cmd.AddCommand(NewEnergyCommand())

	// 4. Resource Quotas (Address Issue 3338)
	cmd.AddCommand(&cobra.Command{
		Use:   "quotas",
		Short: "Show hardware resource quotas and limits (prevent OOM)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("▶ Inspecting cluster-wide resource quotas...")
			out, err := exec.Command("kubectl", "get", "resourcequotas", "-A").CombinedOutput()
			if err != nil {
				return fmt.Errorf("kubectl error: %w\n%s", err, string(out))
			}
			fmt.Println(string(out))

			fmt.Println("▶ Inspecting priority classes (Interactive vs Batch)...")
			out, err = exec.Command("kubectl", "get", "priorityclasses").CombinedOutput()
			if err != nil {
				return fmt.Errorf("kubectl error: %w\n%s", err, string(out))
			}
			fmt.Println(string(out))
			return nil
		},
	})

	// 5. Autoscaling Status (Address Issue 3338)
	cmd.AddCommand(&cobra.Command{
		Use:   "autoscale",
		Short: "Show status of autoscaling workloads (KEDA/HPA)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("▶ KEDA ScaledObjects:")
			out, err := exec.Command("kubectl", "get", "scaledobjects", "-A").CombinedOutput()
			if err != nil {
				// Fallback if KEDA CRDs are missing
				fmt.Println("  KEDA not found or no ScaledObjects defined.")
			} else {
				fmt.Println(string(out))
			}

			fmt.Println("▶ HorizontalPodAutoscalers:")
			out, err = exec.Command("kubectl", "get", "hpa", "-A").CombinedOutput()
			if err != nil {
				return fmt.Errorf("kubectl error: %w\n%s", err, string(out))
			}
			fmt.Println(string(out))
			return nil
		},
	})

	return cmd
}
