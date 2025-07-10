package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

func newLogsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logs",
		Short: "Stream orchestrator, worker and retriever logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := exec.LookPath("docker"); err == nil {
				c := execCommand("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "logs", "-f", "orchestrator", "worker_small", "retriever")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				return c.Run()
			}
			if _, err := exec.LookPath("journalctl"); err == nil {
				c := execCommand("journalctl", "-f", "-u", "orchestrator.service", "-u", "worker_small.service", "-u", "retriever.service")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				return c.Run()
			}
			return fmt.Errorf("neither docker compose nor systemd available")
		},
	}
}
