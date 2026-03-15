// SPDX-FileCopyrightText: 2026 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// NewWebUICommand provides Open WebUI integration and identity bootstrap helpers.
func NewWebUICommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "webui",
		Short: "Open WebUI automation and identity helpers",
	}

	cmd.AddCommand(newWebUIStatusCommand())
	cmd.AddCommand(newWebUISetupCommand())
	cmd.AddCommand(newWebUIBootstrapOrgCommand())

	return cmd
}

func newWebUIStatusCommand() *cobra.Command {
	var namespace string
	var deployment string

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show Open WebUI deployment and service status",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runAndStream("kubectl", "get", "deployment", deployment, "-n", namespace, "-o", "wide"); err != nil {
				return err
			}
			if err := runAndStream("kubectl", "get", "svc", "open-webui", "-n", namespace, "-o", "wide"); err != nil {
				return err
			}
			if err := runAndStream("kubectl", "get", "ingress", "-n", namespace); err != nil {
				return err
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&namespace, "namespace", "n", "default", "Open WebUI namespace")
	cmd.Flags().StringVar(&deployment, "deployment", "open-webui", "Open WebUI deployment name")

	return cmd
}

func newWebUISetupCommand() *cobra.Command {
	var namespace string
	var deployment string
	var podLabel string
	var scriptPath string
	var pythonBin string

	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Run canonical Open WebUI REST setup inside the Open WebUI pod",
		Long:  "Copies scripts/ops/automate-open-webui-setup.py into the Open WebUI pod and executes it in-cluster.",
		RunE: func(cmd *cobra.Command, args []string) error {
			absScript, err := filepath.Abs(scriptPath)
			if err != nil {
				return fmt.Errorf("resolve script path: %w", err)
			}
			if _, err := os.Stat(absScript); err != nil {
				return fmt.Errorf("setup script missing at %s: %w", absScript, err)
			}

			podName, err := kubectlOutput("get", "pods", "-n", namespace, "-l", podLabel, "-o", "jsonpath={.items[0].metadata.name}")
			if err != nil {
				return fmt.Errorf("resolve open-webui pod by label %s: %w", podLabel, err)
			}
			podName = strings.TrimSpace(podName)
			if podName == "" {
				return fmt.Errorf("no open-webui pod found in namespace %s with label %s", namespace, podLabel)
			}

			target := fmt.Sprintf("%s:/tmp/automate-open-webui-setup.py", podName)
			if err := runAndStream("kubectl", "cp", absScript, target, "-n", namespace); err != nil {
				return fmt.Errorf("copy setup script to pod: %w", err)
			}

			if err := runAndStream("kubectl", "exec", "-n", namespace, podName, "--", pythonBin, "/tmp/automate-open-webui-setup.py"); err != nil {
				return fmt.Errorf("execute setup script in pod: %w", err)
			}

			fmt.Printf("Open WebUI setup applied via pod %s (deployment %s)\n", podName, deployment)
			return nil
		},
	}

	cmd.Flags().StringVarP(&namespace, "namespace", "n", "default", "Open WebUI namespace")
	cmd.Flags().StringVar(&deployment, "deployment", "open-webui", "Open WebUI deployment name (informational)")
	cmd.Flags().StringVar(&podLabel, "pod-label", "app=open-webui", "label selector for Open WebUI pod")
	cmd.Flags().StringVar(&scriptPath, "script", "scripts/ops/automate-open-webui-setup.py", "path to the Open WebUI setup script")
	cmd.Flags().StringVar(&pythonBin, "python", "python", "python binary inside Open WebUI container")

	return cmd
}

func newWebUIBootstrapOrgCommand() *cobra.Command {
	var scriptPath string
	var pythonBin string
	var baseURL string
	var adminEmail string
	var adminPassword string
	var adminName string
	var specPath string
	var skipSignupToggle bool

	cmd := &cobra.Command{
		Use:   "bootstrap-org",
		Short: "Bootstrap Open WebUI users/groups/roles from a declarative spec",
		Long:  "Runs scripts/api/bootstrap_org.py with optional spec/admin flags to provision identity, roles, and groups.",
		RunE: func(cmd *cobra.Command, args []string) error {
			absScript, err := filepath.Abs(scriptPath)
			if err != nil {
				return fmt.Errorf("resolve bootstrap script path: %w", err)
			}
			if _, err := os.Stat(absScript); err != nil {
				return fmt.Errorf("bootstrap script missing at %s: %w", absScript, err)
			}

			cliArgs := []string{absScript}
			if strings.TrimSpace(baseURL) != "" {
				cliArgs = append(cliArgs, "--base-url", strings.TrimSpace(baseURL))
			}
			if strings.TrimSpace(adminEmail) != "" {
				cliArgs = append(cliArgs, "--admin-email", strings.TrimSpace(adminEmail))
			}
			if strings.TrimSpace(adminPassword) != "" {
				cliArgs = append(cliArgs, "--admin-password", strings.TrimSpace(adminPassword))
			}
			if strings.TrimSpace(adminName) != "" {
				cliArgs = append(cliArgs, "--admin-name", strings.TrimSpace(adminName))
			}
			if strings.TrimSpace(specPath) != "" {
				cliArgs = append(cliArgs, "--spec", strings.TrimSpace(specPath))
			}
			if skipSignupToggle {
				cliArgs = append(cliArgs, "--skip-signup-toggle")
			}

			if err := runAndStream(pythonBin, cliArgs...); err != nil {
				return fmt.Errorf("run bootstrap script: %w", err)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&scriptPath, "script", "scripts/api/bootstrap_org.py", "path to the Open WebUI org bootstrap script")
	cmd.Flags().StringVar(&pythonBin, "python", "python3", "local python interpreter")
	cmd.Flags().StringVar(&baseURL, "base-url", "", "Open WebUI base API URL (e.g. https://openwebui.fluxibri.lan/api/v1)")
	cmd.Flags().StringVar(&adminEmail, "admin-email", "", "admin email")
	cmd.Flags().StringVar(&adminPassword, "admin-password", "", "admin password")
	cmd.Flags().StringVar(&adminName, "admin-name", "", "admin display name")
	cmd.Flags().StringVar(&specPath, "spec", "", "JSON file with users/groups identity spec")
	cmd.Flags().BoolVar(&skipSignupToggle, "skip-signup-toggle", false, "do not toggle enable_signup via kubectl")

	return cmd
}

func kubectlOutput(args ...string) (string, error) {
	cmd := exec.Command("kubectl", args...)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("kubectl %s failed: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out.String(), nil
}

func runAndStream(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}
