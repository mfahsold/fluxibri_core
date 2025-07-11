package build

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mfahsold/llm_local/pkg/config"
)

var ExecCommand = exec.Command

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
	if err := config.LoadAll(); err != nil {
		return err
	}

	if builder == "" {
		builder = "llmbuilder"
	}
	if platform == "" {
		platform = "linux/amd64"
	}

	if _, err := os.Stat("third_party/llama.cpp"); os.IsNotExist(err) {
		c := ExecCommand("bash", "scripts/fetch_llama_cpp.sh")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	}

	if registry && !registryRunning() {
		c := ExecCommand("docker", "compose", "-f", "docker-compose.registry.yml", "up", "-d")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	}

	builderArgs := []string{"scripts/setup_buildx_builder.sh", "--builder", builder}
	if verbose {
		builderArgs = append(builderArgs, "--verbose")
	}
	c := ExecCommand("bash", builderArgs...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return err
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

	bakeArgs := []string{"buildx", "bake", "--builder", builder, "--push", "--file", "docker-bake.hcl", "--set", fmt.Sprintf("*.platform=%s", platform)}
	c = ExecCommand("docker", bakeArgs...)
	c.Env = env
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return err
	}
	return nil
}
