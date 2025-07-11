package main

import (
	"os"

	"github.com/spf13/cobra"
)

func runBuild(builder, platform string, registry bool, verbose bool) error {
	args := []string{"scripts/build_everything.sh"}
	if builder != "" {
		args = append(args, "-b", builder)
	}
	if !registry {
		args = append(args, "-r")
	}
	if platform != "" {
		args = append(args, "-p", platform)
	}
	if verbose {
		args = append(args, "-v")
	}
	cmd := execCommand("bash", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	env := append(os.Environ(), "FLUXIBRI_BUILD_INTERNAL=1")
	cmd.Env = env
	return cmd.Run()
}

func buildCmd() *cobra.Command {
	var builder string
	var platform string
	var noRegistry bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Build container images",
		RunE: func(c *cobra.Command, args []string) error {
			return runBuild(builder, platform, !noRegistry, verbose)
		},
	}
	cmd.Flags().StringVar(&builder, "builder", "llmbuilder", "buildx builder name")
	cmd.Flags().StringVar(&platform, "platform", "linux/amd64", "target platform")
	cmd.Flags().BoolVar(&noRegistry, "no-registry", false, "skip starting local registry")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	return cmd
}
