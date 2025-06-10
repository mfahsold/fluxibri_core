package main

import (
	"log"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

var pythonBin string

func defaultPythonBin() string {
	if env := os.Getenv("PYTHON_BIN"); env != "" {
		return env
	}
	if _, err := exec.LookPath("python3"); err == nil {
		return "python3"
	}
	return "python"
}

func runCommand(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		log.Fatalf("%s: %v", name, err)
	}
}

func main() {
	var rootCmd = &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
	rootCmd.PersistentFlags().StringVar(&pythonBin, "python-bin", defaultPythonBin(), "Python interpreter to use")

	var skipTests bool
	var devUpCmd = &cobra.Command{
		Use:   "dev-up",
		Short: "Start Redis and worker processes",
		Run: func(cmd *cobra.Command, args []string) {
			execArgs := []string{"-m", "fluxibri", "dev-up"}
			if skipTests {
				execArgs = append(execArgs, "--skip-tests")
			}
			runCommand(pythonBin, execArgs...)
		},
	}
	devUpCmd.Flags().BoolVar(&skipTests, "skip-tests", false, "skip running pytest on startup")

	var (
		force       bool
		pruneVolume bool
		profiles    []string
	)
	var cleanupCmd = &cobra.Command{
		Use:   "cleanup",
		Short: "Remove containers and prune Docker resources",
		Run: func(cmd *cobra.Command, args []string) {
			execArgs := []string{"scripts/cleanup_env.py"}
			if force {
				execArgs = append(execArgs, "--force")
			}
			if pruneVolume {
				execArgs = append(execArgs, "--prune-volumes")
			}
			for _, p := range profiles {
				execArgs = append(execArgs, "--profile", p)
			}
			runCommand(pythonBin, execArgs...)
		},
	}
	cleanupCmd.Flags().BoolVarP(&force, "force", "f", false, "skip confirmation prompts")
	cleanupCmd.Flags().BoolVar(&pruneVolume, "prune-volumes", false, "also prune unused volumes")
	cleanupCmd.Flags().StringSliceVar(&profiles, "profile", nil, "docker compose profile to clean")

	var stream bool
	var workshopCmd = &cobra.Command{
		Use:   "workshop",
		Short: "Run naming workshop demo",
		Run: func(cmd *cobra.Command, args []string) {
			execArgs := []string{"-m", "fluxibri.workshop"}
			if stream {
				execArgs = append(execArgs, "--stream")
			}
			runCommand(pythonBin, execArgs...)
		},
	}
	workshopCmd.Flags().BoolVar(&stream, "stream", false, "stream token output")

	rootCmd.AddCommand(devUpCmd, cleanupCmd, workshopCmd)

	if err := rootCmd.Execute(); err != nil {
		log.Fatal(err)
	}
}
