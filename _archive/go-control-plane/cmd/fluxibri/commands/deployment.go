package commands

import (
	"github.com/spf13/cobra"
)

// NewDeploymentCommand returns a unified deployment command group.
func NewDeploymentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deployment",
		Short: "Manage cluster deployments (KEDA, HPA, K3s)",
	}

	cmd.AddCommand(NewDeployCommand())
	cmd.AddCommand(NewUndeployCommand())

	return cmd
}
