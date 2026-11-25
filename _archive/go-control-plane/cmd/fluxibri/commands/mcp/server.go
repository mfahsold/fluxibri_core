package mcp

import (
	"github.com/mfahsold/fluxibri_core/pkg/mcp/memory"
	"github.com/mfahsold/fluxibri_core/pkg/mcp/searxng"
	"github.com/spf13/cobra"
)

func NewServerCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run an MCP server",
	}

	cmd.AddCommand(newSearXNGCommand())
	cmd.AddCommand(newMemoryCommand())

	return cmd
}

func newSearXNGCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "searxng",
		Short: "Run the SearXNG MCP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			s := searxng.NewSearXNGServer()
			return s.ServeStdio()
		},
	}
}

func newMemoryCommand() *cobra.Command {
	var sseMode bool
	var port string

	cmd := &cobra.Command{
		Use:   "memory",
		Short: "Run the Eternal Memory MCP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			s := memory.NewMemoryServer()
			if sseMode {
				return s.ServeSSE(port)
			}
			return s.ServeStdio()
		},
	}

	cmd.Flags().BoolVar(&sseMode, "sse", false, "Enable SSE mode (HTTP server)")
	cmd.Flags().StringVar(&port, "port", "8000", "Port to listen on in SSE mode")

	return cmd
}
