package build

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
)

var ExecCommand = exec.Command
var dialTimeout = net.DialTimeout
var loadConfig = config.LoadAll

func waitForRegistry(host, port string, timeout time.Duration) error {
	addr := net.JoinHostPort(host, port)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := dialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			return nil
		}
		time.Sleep(1 * time.Second)
	}
	return fmt.Errorf("registry %s not reachable after %s", addr, timeout)
}

// ensureDir returns nil if the directory exists.
func ensureDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

func registryRunning() bool {
	cmd := ExecCommand("docker", "ps", "-q", "-f", "name=flux-registry")
	b, err := cmd.Output()
	return err == nil && len(bytes.TrimSpace(b)) > 0
}

func gitShort() string {
	cmd := ExecCommand("git", "rev-parse", "--short", "HEAD")
	b, err := cmd.Output()
	if err != nil {
		return "latest"
	}
	return strings.TrimSpace(string(b))
}

func Build(builder, platform string, registry, verbose bool) error {
	if err := loadConfig(); err != nil {
		return err
	}

	if builder == "" {
		builder = defaultBuilder
	}
	if platform == "" {
		platform = "linux/amd64"
	}

	{
		if _, err := os.Stat("third_party/llama.cpp/.git"); os.IsNotExist(err) {
			c := ExecCommand("git", "submodule", "update", "--init", "third_party/llama.cpp")
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("git submodule update failed: %w", err)
			}
		} else if err != nil {
			return err
		}
		if _, err := os.Stat("third_party/llama.cpp"); os.IsNotExist(err) {
			return fmt.Errorf("llama.cpp submodule missing \u2013 run 'git submodule update --init third_party/llama.cpp'")
		}
	}

	started := false
	if registry && !registryRunning() {
		c := ExecCommand("docker", "compose", "-f", "docker-compose.registry.yml", "up", "-d")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
		started = true
	}

	if err := Setup(SetupOptions{Builder: builder, Verbose: verbose}); err != nil {
		return err
	}

	if registry && started {
		host := os.Getenv("REGISTRY_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		port := os.Getenv("REGISTRY_PORT")
		if port == "" {
			port = "5000"
		}
		if err := waitForRegistry(host, port, 60*time.Second); err != nil {
			return err
		}
	}

	runTests := os.Getenv("RUN_TESTS") == "1"
	if runTests {
		cmds := [][]string{
			{"go", "vet", "./..."},
			{"staticcheck", "./..."},
			{"go", "test", "./..."},
		}
		for _, args := range cmds {
			c := ExecCommand(args[0], args[1:]...)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("%s failed: %w", args[0], err)
			}
		}
	} else if verbose {
		fmt.Println("\u25B6 skipping Go tests")
	}

	cacheDir := os.Getenv("CACHE_DIR")
	if cacheDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "/tmp"
		}
		cacheDir = filepath.Join(home, ".cache", "fluxibri", "buildx")
	}
	if err := ensureDir(cacheDir); err != nil {
		return err
	}

	env := os.Environ()
	env = append(env, "CACHE_DIR="+cacheDir)
	env = append(env, fmt.Sprintf("TAG=%s", gitShort()))
	if os.Getenv("BUILDX_BAKE_ENTITLEMENTS_FS") == "" {
		env = append(env, "BUILDX_BAKE_ENTITLEMENTS_FS=0")
	}

	bakeArgs := []string{"buildx", "bake", "--builder", builder, "--push", "--file", "docker-bake.hcl", "--set", fmt.Sprintf("*.platform=%s", platform)}
	c := ExecCommand("docker", bakeArgs...)
	c.Env = env
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return err
	}
	return nil
}
