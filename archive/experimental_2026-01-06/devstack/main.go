//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	buildImages    bool
	dryRun         bool
	rebuildBinding bool
	autoDownload   bool
)

func sourceEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "export ") {
			parts := strings.SplitN(strings.TrimPrefix(line, "export "), "=", 2)
			if len(parts) == 2 {
				k := parts[0]
				v := strings.Trim(parts[1], "\"")
				os.Setenv(k, v)
			}
		}
	}
	return scanner.Err()
}

// run compiles fluxibri on demand and launches `devstack`. The environment
// variables `FLUXIBRI_DIR` and `FLUXIBRI_LOADENV_DIR` override the default
// locations of the CLI and `cmd/loadenv` helper.
func run(cmd *cobra.Command, args []string) error {
	base, _ := filepath.Abs(".")
	fluxi := filepath.Join(base, "cmd", "fluxibri")
	if os.Getenv("DEVSTACK_SKIP_PREREQS") == "1" {
		_ = os.Setenv("SKIP_CHECK_PREREQS", "1")
	}
	if dir := viper.GetString("FLUXIBRI_DIR"); dir != "" {
		fluxi = dir
	}
	if _, err := os.Stat(fluxi); err != nil {
		if _, binErr := exec.LookPath("fluxibri"); binErr != nil {
			return fmt.Errorf("fluxibri CLI not found. Build it with 'go build -o fluxibri ./cmd/fluxibri' and add it to your PATH or run ./fluxibri")
		}
		return fmt.Errorf("%s not found", fluxi)
	}

	skipPrereqs := os.Getenv("DEVSTACK_SKIP_PREREQS") == "1"
	if skipPrereqs {
		if config.GetEnvDirect("CGO_CFLAGS") == "" {
			_ = os.Setenv("CGO_CFLAGS", "-I/test")
		}
		if config.GetEnvDirect("CGO_LDFLAGS") == "" {
			_ = os.Setenv("CGO_LDFLAGS", "-L/test")
		}
	} else if config.GetEnvDirect("CGO_CFLAGS") == "" || config.GetEnvDirect("CGO_LDFLAGS") == "" {
		goBin, _ := exec.LookPath(config.GoBinary())
		loadDir := base
		module := "./cmd/loadenv"
		if d := viper.GetString("FLUXIBRI_LOADENV_DIR"); d != "" {
			if abs, err := filepath.Abs(d); err == nil {
				loadDir = abs
			} else {
				loadDir = d
			}
			module = "."
		}
		lcmd := exec.Command(goBin, "run", "-C", loadDir, module)
		lcmd.Stdout = os.Stdout
		lcmd.Stderr = os.Stderr
		if err := lcmd.Run(); err != nil {
			return err
		}
		envFile := filepath.Join(loadDir, "config/env", "llama_env.sh")
		if err := sourceEnv(envFile); err != nil {
			return err
		}
	}
	cmdArgs := []string{"run", "-C", fluxi, ".", "devstack"}
	if buildImages {
		cmdArgs = append(cmdArgs, "--build-images")
	}
	if dryRun {
		cmdArgs = append(cmdArgs, "--dry-run")
	}
	if autoDownload {
		cmdArgs = append(cmdArgs, "--auto-download")
	}
	if rebuildBinding {
		cmdArgs = append(cmdArgs, "--rebuild-binding")
	}
	// Web UI removed; TUI-only
	cmdArgs = append(cmdArgs, args...)
	goBin, _ := exec.LookPath(config.GoBinary())

	extraEnv := []string{}
	if v := config.GetEnvDirect("GOTOOLCHAIN"); v != "" {
		extraEnv = append(extraEnv, "GOTOOLCHAIN="+v)
	}

	c := exec.Command(goBin, cmdArgs...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	c.Env = append(os.Environ(), extraEnv...)

	if viper.GetString("RUN_SMOKE_TESTS") == "1" {
		if err := c.Start(); err != nil {
			return err
		}
		smoke := exec.Command(filepath.Join(base, "scripts", "run_smoke_tests.sh"), "--attach")
		smoke.Stdout = os.Stdout
		smoke.Stderr = os.Stderr
		smoke.Env = os.Environ()
		err := smoke.Run()
		_ = c.Process.Kill()
		_ = c.Wait()
		return err
	}
	if err := c.Run(); err != nil {
		return err
	}
	if skipPrereqs {
		return nil
	}
	if dryRun {
		return nil
	}
	if _, err := exec.LookPath("docker"); err == nil {
		if err := waitForContainerHealthy(2 * time.Minute); err != nil {
			return err
		}
	}
	return nil
}

func waitForContainerHealthy(timeout time.Duration) error {
	name := config.RedisContainerName()
	deadline := time.Now().Add(timeout)
	var lastStatus string
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		out, err := exec.CommandContext(ctx, "docker", "inspect", "--format", "{{.State.Health.Status}}", name).Output()
		cancel()
		if err != nil {
			if exec.Command("pgrep", "-f", "redis-server").Run() == nil {
				return nil
			}
			if exec.Command("systemctl", "is-active", "--quiet", "redis-server").Run() == nil {
				return nil
			}
			if outSys, serr := exec.Command("systemctl", "is-active", "redis-server").Output(); serr == nil && strings.TrimSpace(string(outSys)) == "active" {
				return nil
			}
			lastStatus = strings.TrimSpace(string(out))
			time.Sleep(time.Second)
			continue
		}
		status := strings.TrimSpace(string(out))
		if status == "healthy" {
			return nil
		}
		lastStatus = status
		if status == "unhealthy" || status == "exited" || status == "dead" {
			return fmt.Errorf("%s container reported %s", name, status)
		}
		time.Sleep(time.Second)
	}
	if lastStatus == "" {
		lastStatus = "unknown"
	}
	return fmt.Errorf("%s container did not become healthy (last status: %s)", name, lastStatus)
}

func main() {
	if err := config.LoadAll(); err != nil {
		fmt.Fprintln(os.Stderr, "load env:", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintln(os.Stderr, "init logger:", err)
		os.Exit(1)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "devstack [fluxi args]", Short: "Start development stack", RunE: run}
	root.Flags().BoolVar(&buildImages, "build-images", false, "build images before startup")
	root.Flags().BoolVar(&buildImages, "build", false, "build images before startup")
	root.Flags().BoolVar(&dryRun, "dry-run", false, "verify without starting")
	root.Flags().BoolVar(&autoDownload, "auto-download", false, "download missing models without prompting")
	root.Flags().BoolVar(&rebuildBinding, "rebuild-binding", false, "force rebuild of libllama.a")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
