package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

var (
	buildImages    bool
	dryRun         bool
	rebuildBinding bool
)

func run(cmd *cobra.Command, args []string) error {
	base, _ := filepath.Abs(".")
	script := filepath.Join(base, "scripts", "dev_stack.sh")
	if _, err := os.Stat(script); err != nil {
		return fmt.Errorf("%s not found", script)
	}
	cmdArgs := []string{script}
	if buildImages {
		cmdArgs = append(cmdArgs, "--build-images")
	}
	if dryRun {
		cmdArgs = append(cmdArgs, "--dry-run")
	}
	if rebuildBinding {
		cmdArgs = append(cmdArgs, "--rebuild-binding")
	}
	cmdArgs = append(cmdArgs, args...)
	c := exec.Command("bash", cmdArgs...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	c.Env = os.Environ()
	return c.Run()
}

func main() {
	root := &cobra.Command{Use: "devstack [fluxi args]", Short: "Start development stack", RunE: run}
	root.Flags().BoolVar(&buildImages, "build-images", false, "build images before startup")
	root.Flags().BoolVar(&buildImages, "build", false, "build images before startup")
	root.Flags().BoolVar(&dryRun, "dry-run", false, "verify without starting")
	root.Flags().BoolVar(&rebuildBinding, "rebuild-binding", false, "force rebuild of libllama.a")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
