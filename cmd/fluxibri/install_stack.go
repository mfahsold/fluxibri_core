package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	builderpkg "github.com/mfahsold/llm_local/pkg/builder"
	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/modelupdate"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func waitTCP(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("%s not reachable after %s", addr, timeout)
}

func dockerComposeUp(compose string, verbose bool) error {
	if compose == "" {
		compose = filepath.Join("deploy", "compose", "docker-compose.yml")
	}
	if _, err := os.Stat(compose); err != nil {
		return fmt.Errorf("compose file not found: %s", compose)
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("docker not found in PATH")
	}
	args := []string{"compose", "-f", compose, "up", "-d"}
	c := execCommand("docker", args...)
	// Prefer Bake delegation for compose builds when present
	env := os.Environ()
	env = append(env, "COMPOSE_BAKE=true")
	env = append(env, "COMPOSE_DOCKER_CLI_BUILD=1")
	// If a local registry compose is part of COMPOSE_FILE, avoid port clashes
	// by falling back from 5000 to 5050 when 5000 is already in use.
	regPort := os.Getenv("REGISTRY_PORT")
	if regPort == "" {
		regPort = "5000"
	}
	// quick check: if preferred port is busy, try 5050
	if ln, err := net.Listen("tcp", ":"+regPort); err == nil {
		_ = ln.Close()
	} else {
		// 5000 busy; try 5050, and if that also fails, leave as-is
		if ln2, err2 := net.Listen("tcp", ":5050"); err2 == nil {
			_ = ln2.Close()
			regPort = "5050"
		}
		env = append(env, "REGISTRY_PORT="+regPort)
		// If no explicit REGISTRY is set, mirror the chosen port for image tags
		if os.Getenv("REGISTRY") == "" {
			env = append(env, "REGISTRY=127.0.0.1:"+regPort)
		}
	}
    // Ensure HOME is set for docker/buildx environment variable expansion.
    if os.Getenv("HOME") == "" {
        if h, err := os.UserHomeDir(); err == nil && h != "" {
            env = append(env, "HOME="+h)
        }
    }
    // Ensure TAG aligns with images built by builder (git short hash)
	if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		tag := strings.TrimSpace(string(out))
		if tag == "" {
			tag = "latest"
		}
		env = append(env, "TAG="+tag)
	}
	c.Env = env
	if verbose {
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
	} else {
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
	}
	return c.Run()
}

func kubectlApplyManifests(files []string, verbose bool) error {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return fmt.Errorf("kubectl not found in PATH")
	}
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("manifest not found: %s", f)
		}
		c := execCommand("kubectl", "apply", "-f", f)
		if verbose {
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
		}
		if err := c.Run(); err != nil {
			return fmt.Errorf("kubectl apply %s: %w", f, err)
		}
	}
	return nil
}

func rolloutWait(kindName string, timeout time.Duration) error {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return nil // skip silently when kubectl is unavailable
	}
	_ = context.Background() // no-op to satisfy import when rollout is skipped
	c := execCommand("kubectl", "rollout", "status", kindName, "--timeout", timeout.String())
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

func runInstallStack(mode string, doBuild, doPush, doCompose, doK3s, verbose bool) error {
	if err := config.LoadAll(); err != nil {
		return err
	}

	// Ensure configured models exist locally before bringing up services.
	if models, err := modelupdate.Load(); err == nil {
		if len(models) > 0 {
			verifyHeader := viper.GetBool("VERIFY_MODEL_HEADER")
			reg := viper.GetString("MODEL_REGISTRY")
			sts := modelupdate.EnsureAll(models, reg, verifyHeader)
			var failed []string
			for path, st := range sts {
				if st.Error != "" {
					failed = append(failed, fmt.Sprintf("%s: %s", path, st.Error))
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("model ensure failed:\n%s", strings.Join(failed, "\n"))
			}
		}
	}

	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "docker"
	}

	switch mode {
	case "docker":
		// Optional build/push via builder package
		if doBuild {
			if err := builderpkg.Build("llmbuilder", "linux/amd64", true, verbose); err != nil {
				return err
			}
		}
		if doCompose {
			if err := dockerComposeUp("", verbose); err != nil {
				return err
			}
			// Wait for orchestrator on host:9000
			if err := waitTCP(fmt.Sprintf("localhost:%d", config.OrchestratorPortInt()), 90*time.Second); err != nil {
				return err
			}
		}
		return nil

	case "k3s", "k8s", "kubernetes":
		// Build and push images to REGISTRY for the cluster
		if doBuild && doPush {
			if _, err := exec.LookPath("bash"); err != nil {
				return errors.New("bash not found for docker_build_and_push_all.sh")
			}
			c := execCommand("bash", "scripts/docker_build_and_push_all.sh")
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				return err
			}
		}
		if doK3s {
			// Apply minimal manifests (redis, orchestrator, worker-small)
			files := []string{
				filepath.Join("deploy", "k3s", "redis.yaml"),
				filepath.Join("deploy", "k3s", "orchestrator.yaml"),
				filepath.Join("deploy", "k3s", "worker-small.yaml"),
			}
			if err := kubectlApplyManifests(files, verbose); err != nil {
				return err
			}
			_ = rolloutWait("deployment/flux-orchestrator", 120*time.Second)
		}
		return nil
	default:
		return fmt.Errorf("unknown mode: %s (use docker|k3s)", mode)
	}
}

func newInstallStackCmd() *cobra.Command {
	var mode string
	var build bool
	var push bool
	var compose bool
	var k3s bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "stack",
		Short: "Consolidated build + runtime installer (docker|k3s)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInstallStack(mode, build, push, compose, k3s, verbose)
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "docker", "target environment: docker|k3s")
	cmd.Flags().BoolVar(&build, "build", true, "build images")
	cmd.Flags().BoolVar(&push, "push", true, "push images (k3s mode)")
	cmd.Flags().BoolVar(&compose, "compose", true, "bring up docker-compose stack (docker mode)")
	cmd.Flags().BoolVar(&k3s, "apply", true, "apply k3s manifests (k3s mode)")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	return cmd
}
