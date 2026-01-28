package mcp

import "github.com/spf13/cobra"

func NewMCPCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Manage and run MCP servers",
		Long:  "Tools for interaction with the Model Context Protocol (MCP)",
	}

	cmd.AddCommand(NewServerCommand())

	return cmd
}
