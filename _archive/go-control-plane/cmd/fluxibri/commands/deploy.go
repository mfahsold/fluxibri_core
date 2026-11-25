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
	"regexp"
	"strings"
	"time"

	cfg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// NewDeployCommand returns a cobra command for building and deploying services.
func NewDeployCommand() *cobra.Command {
	var buildOnly bool
	var applyOnly bool
	var variant string
	var registryAddr string
	var clusterRegistry string
	var sourceDir string
	var imageTag string

	cmd := &cobra.Command{
		Use:   "deploy [service]",
		Short: "Build, push, and deploy services to the cluster",
		Long: `Unified deployment command that handles building multi-arch images,
pushing to the cluster registry, and applying Kustomize manifests.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = cfg.LoadAll()

			service := ""
			if len(args) > 0 {
				service = args[0]
			}

			pushRegistry := strings.TrimSpace(registryAddr)
			if pushRegistry == "" {
				var err error
				pushRegistry, err = detectPushRegistry()
				if err != nil {
					return fmt.Errorf("registry detection: %w", err)
				}
				fmt.Printf("🎯 Detected push registry: %s\n", pushRegistry)
			}

			clusterRegistryRef := strings.TrimSpace(clusterRegistry)
			if clusterRegistryRef == "" {
				clusterRegistryRef = resolveClusterRegistry(pushRegistry)
			}
			fmt.Printf("🎯 Cluster image registry: %s\n", clusterRegistryRef)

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

			resolvedTag := resolveImageTag(imageTag)
			fmt.Printf("🏷️  Using image tag: %s\n", resolvedTag)

			// 2. Build & Push
			if !applyOnly {
				if err := ensureBuilder(); err != nil {
					return fmt.Errorf("ensure builder: %w", err)
				}
				if err := runBuildAndPush(service, variant, pushRegistry, sourceDir, resolvedTag); err != nil {
					return err
				}
			}

			// 3. Apply Manifests
			if !buildOnly {
				if err := runApplyManifests(service, clusterRegistryRef, resolvedTag); err != nil {
					return err
				}
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&buildOnly, "build", false, "only build and push, do not apply manifests")
	cmd.Flags().BoolVar(&applyOnly, "apply", false, "only apply manifests, do not build")
	cmd.Flags().StringVar(&variant, "variant", "", "service variant (e.g., cpu, gpu)")
	cmd.Flags().StringVar(&registryAddr, "registry", "", "external push registry address (auto-detected if empty)")
	cmd.Flags().StringVar(&clusterRegistry, "cluster-registry", "", "cluster-internal registry prefix used in manifests")
	cmd.Flags().StringVar(&sourceDir, "source", "", "optional source directory for external project builds")
	cmd.Flags().StringVar(&imageTag, "tag", "", "immutable image tag to deploy (defaults to IMAGE_TAG, git SHA, or timestamp)")

	return cmd
}

// detectPushRegistry resolves the externally reachable registry endpoint used for buildx push.
func detectPushRegistry() (string, error) {
	if explicit := strings.TrimSpace(os.Getenv("REGISTRY_URL")); explicit != "" {
		return explicit, nil
	}

	for _, candidate := range []string{
		joinHostPort(viper.GetString("registry.externalIP"), viper.GetString("registry.externalPort")),
		joinHostPort(viper.GetString("registry.host"), viper.GetString("registry.port")),
	} {
		if candidate == "" {
			continue
		}
		if registryReachable(candidate) {
			return candidate, nil
		}
	}

	// Try to get registry IP from K3s nodes
	cmd := exec.Command("kubectl", "get", "nodes", "-o", "jsonpath={.items[*].status.addresses[?(@.type==\"InternalIP\")].address}")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get nodes: %w", err)
	}

	ips := strings.Fields(string(out))
	port := strings.TrimSpace(viper.GetString("registry.externalPort"))
	if port == "" {
		port = strings.TrimSpace(viper.GetString("registry.port"))
	}
	if port == "" {
		port = "30500"
	}

	for _, ip := range ips {
		addr := joinHostPort(ip, port)
		if registryReachable(addr) {
			return addr, nil
		}
	}

	return "", fmt.Errorf("no reachable registry found on nodes: %v", ips)
}

func resolveClusterRegistry(pushRegistry string) string {
	for _, candidate := range []string{
		strings.TrimSpace(os.Getenv("CLUSTER_REGISTRY")),
		strings.TrimSpace(viper.GetString("registry.url")),
		pushRegistry,
	} {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}

func registryReachable(addr string) bool {
	checkCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(checkCtx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func joinHostPort(host, port string) string {
	host = strings.TrimSpace(host)
	port = strings.TrimSpace(port)
	if host == "" || port == "" {
		return ""
	}
	return net.JoinHostPort(host, port)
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

func runBuildAndPush(service, variant, registry, sourceDir, imageTag string) error {
	fmt.Printf("🏗️  Building service: %s (variant: %s)\n", service, variant)

	dockerfile := "Dockerfile"
	if variant != "" {
		dockerfile = fmt.Sprintf("Dockerfile.%s", variant)
	}

	contextPath, dockerfilePath, err := resolveBuildContext(service, sourceDir, dockerfile)
	if err != nil {
		return err
	}

	imageName := fmt.Sprintf("%s/%s:%s", registry, service, imageTag)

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

func resolveBuildContext(service, sourceDir, dockerfile string) (string, string, error) {
	var candidates []string
	if sourceDir != "" {
		candidates = append(candidates, sourceDir)
	}
	candidates = append(candidates, filepath.Join("images", service))
	if service == "fluxibri" {
		candidates = append(candidates, ".")
	}

	for _, contextPath := range candidates {
		dockerfilePath := filepath.Join(contextPath, dockerfile)
		if _, err := os.Stat(dockerfilePath); err == nil {
			return contextPath, dockerfilePath, nil
		}
	}

	return "", "", fmt.Errorf("Dockerfile not found for %s (searched source=%q and canonical image paths)", service, sourceDir)
}

func runApplyManifests(service, clusterRegistry, imageTag string) error {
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

	if imageTag != "" && clusterRegistry != "" {
		overlayPath, err := createImageOverrideOverlay(manifestPath, service, clusterRegistry, imageTag)
		if err != nil {
			return fmt.Errorf("create image override overlay: %w", err)
		}
		defer os.RemoveAll(overlayPath)
		manifestPath = overlayPath
	}

	if err := validateManifests(manifestPath); err != nil {
		return fmt.Errorf("manifest validation failed: %w", err)
	}

	applyCmd := exec.Command("kubectl", "apply", "-k", manifestPath)
	applyCmd.Stdout = os.Stdout
	applyCmd.Stderr = os.Stderr

	return applyCmd.Run()
}

func createImageOverrideOverlay(manifestPath, service, clusterRegistry, imageTag string) (string, error) {
	absManifestPath, err := filepath.Abs(manifestPath)
	if err != nil {
		return "", err
	}

	tmpDir, err := os.MkdirTemp("", "fluxibri-deploy-*")
	if err != nil {
		return "", err
	}

	kustomization := fmt.Sprintf(`apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - %s
images:
  - name: %s
    newName: %s/%s
    newTag: %s
`, absManifestPath, service, strings.TrimSuffix(clusterRegistry, "/"), service, imageTag)

	if err := os.WriteFile(filepath.Join(tmpDir, "kustomization.yaml"), []byte(kustomization), 0o644); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", err
	}

	return tmpDir, nil
}

func resolveImageTag(explicit string) string {
	for _, candidate := range []string{
		strings.TrimSpace(explicit),
		strings.TrimSpace(os.Getenv("IMAGE_TAG")),
		defaultGitTag(),
		fmt.Sprintf("dev-%s", time.Now().UTC().Format("20060102-150405")),
	} {
		if candidate != "" {
			return sanitizeTag(candidate)
		}
	}
	return "dev-unknown"
}

func defaultGitTag() string {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	sha := strings.TrimSpace(string(out))
	if sha == "" {
		return ""
	}
	return fmt.Sprintf("git-%s", sha)
}

var tagSanitizer = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func sanitizeTag(tag string) string {
	tag = strings.TrimSpace(strings.ToLower(tag))
	tag = tagSanitizer.ReplaceAllString(tag, "-")
	tag = strings.Trim(tag, "-.")
	if tag == "" {
		return "dev-unknown"
	}
	return tag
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
