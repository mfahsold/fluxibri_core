// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// NewDeployCommand returns a cobra command for building and deploying services.
func NewDeployCommand() *cobra.Command {
	var buildOnly bool
	var applyOnly bool
	var variant string
	var registryAddr string

	cmd := &cobra.Command{
		Use:   "deploy [service]",
		Short: "Build, push, and deploy services to the cluster",
		Long: `Unified deployment command that handles building multi-arch images,
pushing to the cluster registry, and applying Kustomize manifests.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service := ""
			if len(args) > 0 {
				service = args[0]
			}

			// 1. Registry Detection
			if registryAddr == "" {
				var err error
				registryAddr, err = detectRegistry()
				if err != nil {
					return fmt.Errorf("registry detection: %w", err)
				}
				fmt.Printf("🎯 Detected registry: %s\n", registryAddr)
			}

			if service == "" {
				fmt.Println("No service specified. Available services:")
				imagesDir := "images"
				entries, err := os.ReadDir(imagesDir)
				if err == nil {
					for _, entry := range entries {
						if entry.IsDir() {
							fmt.Printf("  - %s\n", entry.Name())
						}
					}
				}
				fmt.Println("\nUsage: fluxibri deploy <service> [options]")
				return nil
			}

			// 2. Build & Push
			if !applyOnly {
				if err := ensureBuilder(); err != nil {
					return fmt.Errorf("ensure builder: %w", err)
				}
				if err := runBuildAndPush(service, variant, registryAddr); err != nil {
					return err
				}
			}

			// 3. Apply Manifests
			if !buildOnly {
				if err := runApplyManifests(service); err != nil {
					return err
				}
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&buildOnly, "build", false, "only build and push, do not apply manifests")
	cmd.Flags().BoolVar(&applyOnly, "apply", false, "only apply manifests, do not build")
	cmd.Flags().StringVar(&variant, "variant", "", "service variant (e.g., cpu, gpu)")
	cmd.Flags().StringVar(&registryAddr, "registry", "", "registry address (auto-detected if empty)")

	return cmd
}

// detectRegistry replicates the logic from deploy.sh to find the cluster registry.
func detectRegistry() (string, error) {
	// Try to get registry IP from K3s nodes
	cmd := exec.Command("kubectl", "get", "nodes", "-o", "jsonpath={.items[*].status.addresses[?(@.type==\"InternalIP\")].address}")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get nodes: %w", err)
	}

	ips := strings.Fields(string(out))
	port := viper.GetString("registry.nodeport")
	if port == "" {
		port = "30500" // Fallback for compatibility
	}

	for _, ip := range ips {
		addr := fmt.Sprintf("%s:%s", ip, port)
		// Quick check if registry is reachable
		checkCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		dialer := net.Dialer{}
		conn, err := dialer.DialContext(checkCtx, "tcp", addr)
		cancel()
		if err == nil {
			conn.Close()
			return addr, nil
		}
	}

	return "", fmt.Errorf("no reachable registry found on nodes: %v", ips)
}

func ensureBuilder() error {
	builderName := "fluxibri"

	// Check if builder exists
	cmd := exec.Command("docker", "buildx", "inspect", builderName)
	if err := cmd.Run(); err == nil {
		exec.Command("docker", "buildx", "use", builderName).Run()
		return nil
	}

	fmt.Printf("🚀 Creating buildx builder: %s\n", builderName)

	args := []string{
		"buildx", "create",
		"--name", builderName,
		"--driver", "docker-container",
		"--driver-opt", "network=host",
		"--use",
	}

	configPath := "buildkitd.toml"
	if _, err := os.Stat("buildkitd.concrete.toml"); err == nil {
		configPath = "buildkitd.concrete.toml"
	}

	if _, err := os.Stat(configPath); err == nil {
		args = append(args, "--config", configPath)
	}

	createCmd := exec.Command("docker", args...)
	createCmd.Stdout = os.Stdout
	createCmd.Stderr = os.Stderr
	if err := createCmd.Run(); err != nil {
		return fmt.Errorf("failed to create builder: %w", err)
	}

	return exec.Command("docker", "buildx", "inspect", builderName, "--bootstrap").Run()
}

func runBuildAndPush(service, variant, registry string) error {
	fmt.Printf("🏗️  Building service: %s (variant: %s)\n", service, variant)

	dockerfile := "Dockerfile"
	if variant != "" {
		dockerfile = fmt.Sprintf("Dockerfile.%s", variant)
	}

	imageName := fmt.Sprintf("%s/%s:latest", registry, service)

	// Check if Dockerfile exists in images/<service>/
	contextPath := filepath.Join("images", service)
	dockerfilePath := filepath.Join(contextPath, dockerfile)

	if _, err := os.Stat(dockerfilePath); os.IsNotExist(err) {
		// Try root Dockerfile as fallback if service matches project name
		if service == "fluxibri" {
			contextPath = "."
			dockerfilePath = dockerfile
		} else {
			return fmt.Errorf("Dockerfile not found: %s", dockerfilePath)
		}
	}

	buildCmd := exec.Command("docker", "buildx", "build",
		"--platform", "linux/amd64,linux/arm64",
		"-t", imageName,
		"-f", dockerfilePath,
		"--push",
		contextPath)

	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr

	fmt.Printf("🚀 Executing: %s\n", buildCmd.String())
	return buildCmd.Run()
}

func runApplyManifests(service string) error {
	manifestPath := ""
	paths := []string{
		filepath.Join("deploy", "k3s", service),
		filepath.Join("deploy", "k3s", "apps", service),
		filepath.Join("deploy", "k3s", "llama-box"), // special case
	}

	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(p, "kustomization.yaml")); err == nil {
			manifestPath = p
			break
		}
	}

	if manifestPath == "" {
		fmt.Printf("⚠️  No K8s manifests found for service: %s (skipping apply)\n", service)
		return nil
	}

	fmt.Printf("☸️  Applying manifests: %s\n", manifestPath)

	if err := validateManifests(manifestPath); err != nil {
		return fmt.Errorf("manifest validation failed: %w", err)
	}

	applyCmd := exec.Command("kubectl", "apply", "-k", manifestPath)
	applyCmd.Stdout = os.Stdout
	applyCmd.Stderr = os.Stderr

	return applyCmd.Run()
}

func validateManifests(manifestPath string) error {
	fmt.Printf("🔍 Validating manifests in: %s\n", manifestPath)

	cmd := exec.Command("kubectl", "kustomize", manifestPath)
	out, err := cmd.Output()
	if err != nil {
		// If kustomize fails, kubectl apply -k will likely fail too, but let's allow it to try specific error handling
		fmt.Printf("⚠️  Validation warning: kustomize failed to render (error: %v)\n", err)
		return nil
	}

	manifestContent := string(out)
	hasIssues := false

	// Check for hardcoded hostname selection (Issue #3339)
	if strings.Contains(manifestContent, "kubernetes.io/hostname:") {
		fmt.Println("\n⚠️  SECURITY/ARCH WARNING: Detected hardcoded 'kubernetes.io/hostname' node selector.")
		fmt.Println("   This violates the Cluster-Agnostic Architecture guidelines (Issue #3339).")
		fmt.Println("   Please use 'nodeAffinity' with capabilities/tier labels instead.")
		hasIssues = true
	}

	if hasIssues {
		fmt.Println("\n   ... pausing for 5 seconds to review warnings (Press Ctrl+C to abort) ...")
		time.Sleep(5 * time.Second)
	}

	return nil
}
