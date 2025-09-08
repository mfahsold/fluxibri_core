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

func dockerComposeUp(compose string, verbose bool, role, controller string) error {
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
	// Select role-specific profiles for distributed mode
	r := strings.ToLower(strings.TrimSpace(role))
	switch r {
	case "controller":
		env = append(env, "COMPOSE_PROFILES=controller")
	case "workers", "worker":
		env = append(env, "COMPOSE_PROFILES=workers")
		// Workers need to point to the controller's Redis/Llama endpoints
		host := controller
		if host == "" {
			// fall back to ORCHESTRATOR_HOST or NODE_IP
			host = os.Getenv("ORCHESTRATOR_HOST")
			if host == "" {
				host = os.Getenv("NODE_IP")
			}
		}
		if host != "" {
			if os.Getenv("REDIS_URL") == "" {
				env = append(env, "REDIS_URL=redis://"+host+":6379/0")
			}
			if os.Getenv("LLAMA_SERVER_ENDPOINT") == "" {
				env = append(env, "LLAMA_SERVER_ENDPOINT=http://"+host+":8080")
			}
		}
		// Auto-scale workers based on memory: disable worker_big on low-memory nodes
		if memTotalGB() < 12 {
			args = append(args, "--scale", "worker_big=0")
		}
	case "single", "":
		env = append(env, "COMPOSE_PROFILES=single")
	default:
		env = append(env, "COMPOSE_PROFILES=single")
	}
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
	// Keep TAG stable: only compute if not set by caller (runInstallStack)
	if os.Getenv("TAG") == "" {
		if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			tag := strings.TrimSpace(string(out))
			if tag == "" {
				tag = "latest"
			}
			env = append(env, "TAG="+tag)
		}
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

// memTotalGB returns a rough total memory (GB) by parsing /proc/meminfo (Linux). Returns 0 on failure.
func memTotalGB() int {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	lines := strings.Split(string(b), "\n")
	for _, ln := range lines {
		if !strings.HasPrefix(ln, "MemTotal:") {
			continue
		}
		fields := strings.Fields(ln)
		if len(fields) < 2 {
			continue
		}
		// fields[1] is numeric kB value
		var v int64
		for _, ch := range fields[1] {
			if ch < '0' || ch > '9' {
				break
			}
			v = v*10 + int64(ch-'0')
		}
		gb := int(v / (1024 * 1024))
		if gb < 0 {
			gb = 0
		}
		return gb
	}
	return 0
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

func runInstallStack(mode string, doBuild, doPush, doCompose, doK3s, verbose bool, role, controller, platforms string) error {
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

	// Compute a single TAG once for this run so build and compose match.
	if os.Getenv("TAG") == "" {
		if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			tag := strings.TrimSpace(string(out))
			if tag == "" {
				tag = "latest"
			}
			_ = os.Setenv("TAG", tag)
		}
	}

	switch mode {
	case "docker":
		// Optional build/push via builder package
		if doBuild {
			if platforms == "" {
				platforms = "linux/amd64"
			}
			if err := builderpkg.Build("llmbuilder", platforms, true, verbose); err != nil {
				return err
			}
		}
		if doCompose {
			if err := dockerComposeUp("", verbose, role, controller); err != nil {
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
	var role string
	var controller string
	var platforms string
	cmd := &cobra.Command{
		Use:   "stack",
		Short: "Consolidated build + runtime installer (docker|k3s)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInstallStack(mode, build, push, compose, k3s, verbose, role, controller, platforms)
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "docker", "target environment: docker|k3s")
	cmd.Flags().BoolVar(&build, "build", true, "build images")
	cmd.Flags().BoolVar(&push, "push", true, "push images (k3s mode)")
	cmd.Flags().BoolVar(&compose, "compose", true, "bring up docker-compose stack (docker mode)")
	cmd.Flags().BoolVar(&k3s, "apply", true, "apply k3s manifests (k3s mode)")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	cmd.Flags().StringVar(&role, "role", "single", "node role: single|controller|workers")
	cmd.Flags().StringVar(&controller, "controller", "", "controller host or Tailscale IP (workers role)")
	cmd.Flags().StringVar(&platforms, "platform", "linux/amd64", "build platforms, comma-separated (e.g., linux/amd64,linux/arm64)")
	return cmd
}
