// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/spf13/viper"
)

var ExecCommand = exec.Command
var dialTimeout = net.DialTimeout
var loadConfig = config.LoadAll
var registryPollSleep = time.Second

func waitForRegistry(host, port string, timeout time.Duration) error {
	addr := net.JoinHostPort(host, port)
	deadline := time.Now().Add(timeout)
	poll := registryPollSleep
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	for time.Now().Before(deadline) {
		conn, err := dialTimeout("tcp", addr, 2*time.Second)
		if err == nil {
			conn.Close()
			return nil
		}
		time.Sleep(poll)
	}
	return fmt.Errorf("registry %s not reachable after %s", addr, timeout)
}

// validateRegistryImages checks that core service images were pushed to registry with correct tag.
// Returns error if any core service image is missing from registry.
func validateRegistryImages(tag string, verbose bool) error {
	registry := viper.GetString("REGISTRY")
	if registry == "" {
		registry = "localhost:5000"
	}

	// Core services that must be present
	coreServices := []string{"fluxibri-worker_big", "fluxibri-worker_small", "fluxibri-orchestrator", "fluxibri-embed_server"}

	client := &http.Client{Timeout: 5 * time.Second}
	var missing []string

	for _, svc := range coreServices {
		url := fmt.Sprintf("http://%s/v2/%s/tags/list", registry, svc)
		resp, err := client.Get(url)
		if err != nil {
			return fmt.Errorf("registry unreachable at %s: %w", registry, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			missing = append(missing, svc)
			continue
		}

		var tagList struct {
			Tags []string `json:"tags"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&tagList); err != nil {
			return fmt.Errorf("failed to parse tags for %s: %w", svc, err)
		}

		found := false
		for _, t := range tagList.Tags {
			if t == tag {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, fmt.Sprintf("%s:%s", svc, tag))
		}
	}

	if len(missing) > 0 {
		return fmt.Errorf("images not in registry: %s", strings.Join(missing, ", "))
	}

	return nil
}

// ensureDir returns nil if the directory exists.
func ensureDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

// resetIndex removes placeholder index.json files so Buildx can initialise
// fresh caches without referencing non-existent digests (which manifest as
// "failed to configure local cache importer" warnings).
func resetIndex(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	s := strings.TrimSpace(string(b))
	if s == "" || strings.Contains(s, "0000000000000000000000000000000000000000000000000000000000000000") {
		return os.Remove(path)
	}
	return nil
}

// ensureCacheLayout prepares per-target local cache directories and prunes
// stale indexes so Buildx can populate them without import errors.
func ensureCacheLayout(root string) error {
	if err := ensureDir(root); err != nil {
		return err
	}
	if err := resetIndex(filepath.Join(root, "index.json")); err != nil {
		return err
	}
	_ = ensureDir(filepath.Join(root, "ingest"))

	targets := []string{
		"base",
		"llama-build",
		"orchestrator",
		"api_server",
		"retriever",
		"worker_small",
		"worker_micro",
		"worker_big",
		"embed_server",
		"context_builder",
		"energy_manager",
	}
	for _, t := range targets {
		dir := filepath.Join(root, t)
		if err := ensureDir(dir); err != nil {
			return err
		}
		if err := resetIndex(filepath.Join(dir, "index.json")); err != nil {
			return err
		}
		_ = ensureDir(filepath.Join(dir, "ingest"))
	}
	return nil
}

func filterEnv(env []string, key string) []string {
	prefix := key + "="
	var out []string
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func cacheExportError(output string) bool {
	patterns := []string{
		"error writing layer blob",
		"context canceled",
		"grpc: the client connection is closing",
		"rpc error: code = Canceled",
	}
	for _, p := range patterns {
		if strings.Contains(output, p) {
			return true
		}
	}
	return false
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
	platform = NormalizePlatforms(platform)

	{
		c := ExecCommand("git", "submodule", "update", "--init", "third_party/llama.cpp")
		c.Stdout = Stdout
		c.Stderr = Stderr
		_ = c.Run()
		entries, err := os.ReadDir("third_party/llama.cpp")
		if err != nil || len(entries) == 0 {
			return fmt.Errorf("llama.cpp submodule missing \u2013 run 'git submodule update --init third_party/llama.cpp'")
		}
	}

	started := false
	if registry && !registryRunning() {
		// Resolve a free port for the local registry (defaults to 5000, falls back to 5050)
		host := viper.GetString("REGISTRY_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		port := viper.GetString("REGISTRY_PORT")
		if port == "" {
			port = "5000"
		}
		if ln, err := net.Listen("tcp", net.JoinHostPort(host, port)); err == nil {
			_ = ln.Close()
		} else {
			// try 5050 if 5000 is taken
			if ln2, err2 := net.Listen("tcp", net.JoinHostPort(host, "5050")); err2 == nil {
				_ = ln2.Close()
				port = "5050"
			}
		}
		env := os.Environ()
		env = append(env, "REGISTRY_PORT="+port)
		// If REGISTRY not explicitly set, mirror host:port for downstream tags
		if viper.GetString("REGISTRY") == "" {
			env = append(env, "REGISTRY="+net.JoinHostPort(host, port))
		}
		// Remove stale container to ensure port mapping changes are applied
		_ = ExecCommand("docker", "rm", "-f", "flux-registry").Run()
		c := ExecCommand("docker", "compose", "-f", "docker-compose.registry.yml", "up", "-d")
		c.Stdout = Stdout
		c.Stderr = Stderr
		c.Env = env
		if err := c.Run(); err != nil {
			return err
		}
		started = true
	}

	if err := Setup(SetupOptions{Builder: builder, Verbose: verbose}); err != nil {
		return err
	}

	if registry && started {
		host := viper.GetString("REGISTRY_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		port := viper.GetString("REGISTRY_PORT")
		if port == "" {
			port = "5000"
		}
		if err := waitForRegistry(host, port, 60*time.Second); err != nil {
			return err
		}
	}

	runTests := viper.GetString("RUN_TESTS") == "1"
	if runTests {
		cmds := [][]string{
			{"go", "vet", "./..."},
			{"staticcheck", "./..."},
			{"go", "test", "./..."},
		}
		for _, args := range cmds {
			c := ExecCommand(args[0], args[1:]...)
			c.Stdout = Stdout
			c.Stderr = Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("%s failed: %w", args[0], err)
			}
		}
	} else if verbose {
		fmt.Fprintln(Stdout, "\u25B6 skipping Go tests")
	}

	cacheDir := viper.GetString("CACHE_DIR")
	if cacheDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "/tmp"
		}
		cacheDir = filepath.Join(home, ".cache", "fluxibri", "buildx")
	}
	if err := ensureCacheLayout(cacheDir); err != nil {
		return err
	}

	envBase := filterEnv(os.Environ(), "CACHE_LOCAL")
	envBase = append(envBase, "CACHE_DIR="+cacheDir)
	// Respect a pre-set TAG (e.g., computed once by the installer) to keep
	// build and compose in lockstep. Derive from git when missing or "auto"/"latest".
	// This ensures dev builds always get unique git-hash tags for versioning.
	tagValue := strings.TrimSpace(viper.GetString("TAG"))
	if tagValue == "" || tagValue == "auto" || tagValue == "latest" {
		tagValue = gitShort()
		if verbose {
			fmt.Fprintf(Stdout, "ℹ️  Using git-hash tag: %s\n", tagValue)
		}
	}
	envBase = append(envBase, fmt.Sprintf("TAG=%s", tagValue))
	// Normalise REGISTRY for local builds: ensure host:port is used when pushing
	// to a local registry so BuildKit doesn't try port 80. Respect remote
	// registries like ghcr.io (no port) and keep paths such as ghcr.io/user.
	{
		reg := viper.GetString("REGISTRY")
		host := viper.GetString("REGISTRY_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		port := viper.GetString("REGISTRY_PORT")
		if port == "" {
			port = "5000"
		}
		// Only rewrite when REGISTRY is empty or clearly refers to the local host
		// without an explicit port.
		needsPort := false
		if reg == "" {
			needsPort = true
		} else if !strings.Contains(reg, "/") && !strings.Contains(reg, ":") {
			// Bare host without path and port
			if reg == "localhost" || reg == "127.0.0.1" || (host != "" && reg == host) {
				needsPort = true
			}
		}
		if needsPort {
			reg = net.JoinHostPort(host, port)
		}
		envBase = append(envBase, "REGISTRY="+reg)
	}
	// Ensure HOME is set for docker/buildx environment variable expansion.
	home := config.GetEnvDirect("HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			home = h
		} else {
			home = filepath.Join(os.TempDir(), "fluxibri-home")
			_ = os.MkdirAll(home, 0o755)
		}
	}
	if home != "" {
		envBase = append(envBase, "HOME="+home)
	}
	// Only enable registry cache when explicitly requested.
	// Previously, we mirrored REGISTRY into CACHE_REGISTRY by default which
	// caused large cache pushes/reads and flaky builds when the registry
	// was slow or unavailable. Gate this behind ENABLE_CACHE_REGISTRY=1 or
	// an explicit CACHE_REGISTRY value in the environment.
	if viper.GetString("CACHE_REGISTRY") == "" {
		if viper.GetString("ENABLE_CACHE_REGISTRY") == "1" {
			if reg := viper.GetString("REGISTRY"); reg != "" {
				envBase = append(envBase, "CACHE_REGISTRY="+reg)
			}
		}
	}
	if viper.GetString("CACHE_TAG") == "" {
		envBase = append(envBase, "CACHE_TAG=cache")
	}
	if viper.GetString("BUILDX_BAKE_ENTITLEMENTS_FS") == "" {
		envBase = append(envBase, "BUILDX_BAKE_ENTITLEMENTS_FS=0")
	}

	baseBakeArgs := []string{"buildx", "bake", "--builder", builder, "--push", "--file", "docker-bake.hcl", "--set", fmt.Sprintf("*.platform=%s", platform), "--progress", "plain"}
	readDirs := []string{
		filepath.Join(cacheDir, "base"),
		filepath.Join(cacheDir, "llama-build"),
		filepath.Join(cacheDir, "orchestrator"),
		filepath.Join(cacheDir, "api_server"),
		filepath.Join(cacheDir, "retriever"),
		filepath.Join(cacheDir, "worker_small"),
		filepath.Join(cacheDir, "worker_micro"),
		filepath.Join(cacheDir, "worker_big"),
		filepath.Join(cacheDir, "context_builder"),
		filepath.Join(cacheDir, "energy_manager"),
	}

	cacheLocalValue, _ := os.LookupEnv("CACHE_LOCAL")
	start := time.Now()
	var lastErr error
	fallbackUsed := false
	attemptCacheLocal := cacheLocalValue

	for attempt := 1; attempt <= 2; attempt++ {
		env := append([]string{}, envBase...)
		if attemptCacheLocal != "" {
			env = append(env, "CACHE_LOCAL="+attemptCacheLocal)
		}

		cacheLocalEnabled := attemptCacheLocal == "1" || strings.EqualFold(attemptCacheLocal, "true")
		bakeArgs := append([]string{}, baseBakeArgs...)
		seen := map[string]bool{}
		for _, d := range readDirs {
			if d == "" {
				continue
			}
			if !seen["r:"+d] {
				bakeArgs = append(bakeArgs, "--allow=fs.read="+d)
				seen["r:"+d] = true
			}
		}
		if cacheLocalEnabled {
			writeDirs := []string{filepath.Join(cacheDir, "worker_big")}
			writeDirs = append(writeDirs, readDirs...)
			for _, d := range writeDirs {
				if d == "" {
					continue
				}
				if !seen["w:"+d] {
					bakeArgs = append(bakeArgs, "--allow=fs.write="+d)
					seen["w:"+d] = true
				}
			}
		}

		cmd := ExecCommand("docker", bakeArgs...)
		var output bytes.Buffer
		cmd.Stdout = io.MultiWriter(Stdout, &output)
		cmd.Stderr = io.MultiWriter(Stderr, &output)
		cmd.Env = env
		err := cmd.Run()
		if err == nil {
			metrics.BuildDuration.WithLabelValues(builder).Observe(time.Since(start).Seconds())
			metrics.BuildJobs.WithLabelValues("succeeded").Inc()
			if fallbackUsed {
				fmt.Fprintln(Stdout, "ℹ️  Build succeeded after disabling local cache exports (CACHE_LOCAL=0).")
			}

			// POST-BUILD VALIDATION: Verify images were pushed to registry with correct tags
			if verbose {
				if err := validateRegistryImages(tagValue, verbose); err != nil {
					fmt.Fprintf(Stderr, "⚠️  Build succeeded but image validation failed: %v\n", err)
					fmt.Fprintln(Stderr, "    Images may be in BuildKit cache but not in registry.")
					fmt.Fprintln(Stderr, "    This is non-fatal but may cause issues with docker-compose.")
				} else {
					fmt.Fprintln(Stdout, "✅ Registry validation passed - all images tagged correctly")
				}
			}

			return nil
		}

		lastErr = err
		if attempt == 1 && cacheLocalEnabled && cacheExportError(output.String()) {
			fmt.Fprintln(Stdout, "⚠️  Buildx cache export failed; retrying with CACHE_LOCAL=0. Set CACHE_LOCAL=0 to skip local cache exports by default.")
			attemptCacheLocal = "0"
			fallbackUsed = true
			continue
		}

		break
	}

	metrics.BuildDuration.WithLabelValues(builder).Observe(time.Since(start).Seconds())
	metrics.BuildJobs.WithLabelValues("failed").Inc()
	if fallbackUsed {
		fmt.Fprintln(Stderr, "⚠️  Build failed after retrying without local cache exports.")
	}
	return lastErr
}
