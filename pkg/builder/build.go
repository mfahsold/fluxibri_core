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
	"github.com/mfahsold/llm_local/pkg/metrics"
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

// ensureIndex writes a minimal OCI index.json stub when the file is missing or
// appears empty. This prevents buildx local cache race conditions on first use.
func ensureIndex(path string) error {
	const stub = `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","size":2,"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","annotations":{"org.opencontainers.image.ref.name":"latest"}}]}`
	b, err := os.ReadFile(path)
	if err == nil {
		s := strings.TrimSpace(string(b))
		if s != "" && strings.Contains(s, "ref.name") {
			return nil
		}
	}
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(stub), 0o644)
}

// ensureCacheLayout prepares per-target local cache directories and a stub
// index.json so buildx can reuse caches without initialization races.
func ensureCacheLayout(root string) error {
	if err := ensureDir(root); err != nil {
		return err
	}
	// root index + ingest
	if err := ensureIndex(filepath.Join(root, "index.json")); err != nil {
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
        "context_builder",
        "energy_manager",
	}
	for _, t := range targets {
		dir := filepath.Join(root, t)
		if err := ensureDir(dir); err != nil {
			return err
		}
		if err := ensureIndex(filepath.Join(dir, "index.json")); err != nil {
			return err
		}
		_ = ensureDir(filepath.Join(dir, "ingest"))
	}
	return nil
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
		c := ExecCommand("git", "submodule", "update", "--init", "third_party/llama.cpp")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		_ = c.Run()
		entries, err := os.ReadDir("third_party/llama.cpp")
		if err != nil || len(entries) == 0 {
			return fmt.Errorf("llama.cpp submodule missing \u2013 run 'git submodule update --init third_party/llama.cpp'")
		}
	}

	started := false
	if registry && !registryRunning() {
		// Resolve a free port for the local registry (defaults to 5000, falls back to 5050)
		host := os.Getenv("REGISTRY_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		port := os.Getenv("REGISTRY_PORT")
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
		if os.Getenv("REGISTRY") == "" {
			env = append(env, "REGISTRY="+net.JoinHostPort(host, port))
		}
		// Remove stale container to ensure port mapping changes are applied
		_ = ExecCommand("docker", "rm", "-f", "flux-registry").Run()
		c := ExecCommand("docker", "compose", "-f", "docker-compose.registry.yml", "up", "-d")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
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
	if err := ensureCacheLayout(cacheDir); err != nil {
		return err
	}

    env := os.Environ()
    env = append(env, "CACHE_DIR="+cacheDir)
    // Respect a pre-set TAG (e.g., computed once by the installer) to keep
    // build and compose in lockstep. Only derive from git when missing.
    if os.Getenv("TAG") == "" {
        env = append(env, fmt.Sprintf("TAG=%s", gitShort()))
    }
	// Normalise REGISTRY for local builds: ensure host:port is used when pushing
	// to a local registry so BuildKit doesn't try port 80. Respect remote
	// registries like ghcr.io (no port) and keep paths such as ghcr.io/user.
	{
		reg := os.Getenv("REGISTRY")
		host := os.Getenv("REGISTRY_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		port := os.Getenv("REGISTRY_PORT")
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
		env = append(env, "REGISTRY="+reg)
	}
	// Ensure HOME is set for docker/buildx environment variable expansion.
	if os.Getenv("HOME") == "" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			env = append(env, "HOME="+h)
		}
	}
	// Only enable registry cache when explicitly requested.
	// Previously, we mirrored REGISTRY into CACHE_REGISTRY by default which
	// caused large cache pushes/reads and flaky builds when the registry
	// was slow or unavailable. Gate this behind ENABLE_CACHE_REGISTRY=1 or
	// an explicit CACHE_REGISTRY value in the environment.
	if os.Getenv("CACHE_REGISTRY") == "" {
		if os.Getenv("ENABLE_CACHE_REGISTRY") == "1" {
			if reg := os.Getenv("REGISTRY"); reg != "" {
				env = append(env, "CACHE_REGISTRY="+reg)
			}
		}
	}
	if os.Getenv("CACHE_TAG") == "" {
		env = append(env, "CACHE_TAG=cache")
	}
	if os.Getenv("BUILDX_BAKE_ENTITLEMENTS_FS") == "" {
		env = append(env, "BUILDX_BAKE_ENTITLEMENTS_FS=0")
	}

	bakeArgs := []string{"buildx", "bake", "--builder", builder, "--push", "--file", "docker-bake.hcl", "--set", fmt.Sprintf("*.platform=%s", platform)}

	// Grant BuildKit the explicit file access entitlements it requests for
	// local cache usage. This fixes the warning that suggests passing
	// --allow=fs.read=... (and write where applicable) instead of ignoring it.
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
	writeDirs := []string{}
	// docker-bake.hcl always writes a local cache for worker_big
	writeDirs = append(writeDirs, filepath.Join(cacheDir, "worker_big"))
	// when CACHE_LOCAL=1, more targets write local caches
	if os.Getenv("CACHE_LOCAL") == "1" {
		for _, d := range readDirs { // readDirs mirrors per-target paths
			writeDirs = append(writeDirs, d)
		}
	}
	// de-duplicate and append flags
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
	for _, d := range writeDirs {
		if d == "" {
			continue
		}
		if !seen["w:"+d] {
			bakeArgs = append(bakeArgs, "--allow=fs.write="+d)
			seen["w:"+d] = true
		}
	}
	c := ExecCommand("docker", bakeArgs...)
	c.Env = env
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	start := time.Now()
	err := c.Run()
	metrics.BuildDuration.WithLabelValues(builder).Observe(time.Since(start).Seconds())
	if err != nil {
		metrics.BuildJobs.WithLabelValues("failed").Inc()
		return err
	}
	metrics.BuildJobs.WithLabelValues("succeeded").Inc()
	return nil
}
