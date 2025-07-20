package main

import (
	builderpkg "github.com/mfahsold/llm_local/pkg/builder"
	"github.com/spf13/cobra"
)

func runBuild(builderName, platform string, registry bool, verbose bool) error {
	return builderpkg.Build(builderName, platform, registry, verbose)
}

func buildCmd() *cobra.Command {
	var builderName string
	var platform string
	var noRegistry bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Build container images",
		RunE: func(c *cobra.Command, args []string) error {
			return runBuild(builderName, platform, !noRegistry, verbose)
		},
	}
	cmd.Flags().StringVar(&builderName, "builder", "llmbuilder", "buildx builder name")
	cmd.Flags().StringVarP(&platform, "platform", "p", "linux/amd64", "target platform")
	cmd.Flags().BoolVar(&noRegistry, "no-registry", false, "skip starting local registry")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	return cmd
}
