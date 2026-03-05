// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	urlpkg "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	builderpkg "github.com/mfahsold/fluxibri_core/pkg/builder"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/envcompose"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/mfahsold/fluxibri_core/pkg/workspace"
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

func buildRedisURL(host string, port int, password string) string {
	u := &urlpkg.URL{
		Scheme: "redis",
		Host:   fmt.Sprintf("%s:%d", host, port),
		Path:   "/0",
	}
	if password != "" {
		u.User = urlpkg.UserPassword("", password)
	}
	return u.String()
}

func automationProfileStatus(runtimeEnv map[string]string) (bool, []string) {
	required := []string{
		"N8N_DB_PASSWORD",
		"N8N_BASIC_AUTH_PASSWORD",
		"N8N_ENCRYPTION_KEY",
	}
	var missing []string
	for _, key := range required {
		if strings.TrimSpace(runtimeEnv[key]) == "" {
			if v := strings.TrimSpace(viper.GetString(key)); v != "" {
				runtimeEnv[key] = v
			} else {
				missing = append(missing, key)
			}
		}
	}
	return len(missing) == 0, missing
}

// appendSuggestedEnvLines appends example lines for missing keys to .env so users
// can opt-in to an automatic fix. It preserves existing .env contents when present.
func appendSuggestedEnvLines(missing []string) error {
	f, err := os.OpenFile(".env", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, k := range missing {
		switch k {
		case "STREAM_STOP_SEQUENCES":
			fmt.Fprintln(w, "# Stop tokens used by streaming workers (model-specific)")
			fmt.Fprintln(w, "STREAM_STOP_SEQUENCES=\"<end_of_turn>\"")
			fmt.Fprintln(w)
		case "NODE_REGISTRY_BACKEND":
			fmt.Fprintln(w, "# Registry backend: 'file' (single-host) or 'redis' (multi-node)")
			fmt.Fprintln(w, "NODE_REGISTRY_BACKEND=file")
			fmt.Fprintln(w)
		default:
			fmt.Fprintf(w, "%s=REPLACE_ME\n\n", k)
		}
	}
	return w.Flush()
}

// createEnvFromExample copies .env.example to .env when .env is missing.
func createEnvFromExample() error {
	if _, err := os.Stat(".env.example"); err != nil {
		return fmt.Errorf(".env.example not found: %w", err)
	}
	if _, err := os.Stat(".env"); err == nil {
		// .env already exists - nothing to do
		return nil
	}
	src, err := os.Open(".env.example")
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(".env")
	if err != nil {
		return err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	return nil
}

func dockerComposeUp(compose string, verbose bool, role, controller string, skipBuild bool, stdout, stderr io.Writer, writeOnly bool) error {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	if compose == "" {
		// Prefer the new simple-compose.yml if available, else fallback to docker-compose.yml
		simple := filepath.Join("deploy", "compose", "simple-compose.yml")
		if _, err := os.Stat(simple); err == nil {
			compose = simple
		} else {
			compose = filepath.Join("deploy", "compose", "docker-compose.yml")
		}
	}
	if _, err := os.Stat(compose); err != nil {
		return fmt.Errorf("compose file not found: %s", compose)
	}
	if !writeOnly {
		if _, err := exec.LookPath("docker"); err != nil {
			return fmt.Errorf("docker not found in PATH")
		}
	}
	// Remove stale redis container so compose can reuse the canonical name.
	if !writeOnly {
		if name := config.RedisContainerName(); name != "" {
			_ = execCommand("docker", "rm", "-f", name).Run()
		}
	}
	// Prepare a runtime env-file for compose with resolved paths and ports
	runtimeEnv := map[string]string{}
	// Resolve HOME
	home, _ := os.UserHomeDir()
	if home == "" {
		home = config.GetEnvDirect("HOME")
	}
	if home != "" {
		runtimeEnv["HOME"] = home
	}
	// Resolve MODEL_CACHE
	mcV := viper.GetString("MODEL_CACHE")
	if mcV != "" {
		mcExp := mcV
		if home != "" {
			mcExp = strings.ReplaceAll(mcExp, "${HOME}", home)
			mcExp = strings.ReplaceAll(mcExp, "$HOME", home)
		}
		if strings.HasPrefix(mcExp, "~") && home != "" {
			mcExp = strings.Replace(mcExp, "~", home, 1)
		}
		if st, err := os.Stat(mcExp); err == nil && st.IsDir() {
			runtimeEnv["MODEL_CACHE"] = mcExp
		}
	}
	// Resolve LLAMA_SERVER_MODEL under MODEL_CACHE when possible
	desired := viper.GetString("LLAMA_SERVER_MODEL")
	toHost := func(p string) string {
		if runtimeEnv["MODEL_CACHE"] != "" && strings.HasPrefix(p, "/models/") {
			return filepath.Join(runtimeEnv["MODEL_CACHE"], strings.TrimPrefix(p, "/models/"))
		}
		return p
	}
	needFallback := true
	if desired != "" {
		if st, err := os.Stat(toHost(desired)); err == nil && !st.IsDir() {
			runtimeEnv["LLAMA_SERVER_MODEL"] = desired
			needFallback = false
		}
	}
	if needFallback && runtimeEnv["MODEL_CACHE"] != "" {
		mistral := filepath.Join(runtimeEnv["MODEL_CACHE"], "mistral-7b-instruct-v0.2", "mistral-7b-instruct-v0.2.Q4_K_M.gguf")
		if st, err := os.Stat(mistral); err == nil && !st.IsDir() {
			runtimeEnv["LLAMA_SERVER_MODEL"] = "/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf"
		}
	}
	// Propagate chosen llama port from logic below (set later)

	// Load .env file manually since we're calling docker compose directly
	if envData, err := os.ReadFile(".env"); err == nil {
		for _, line := range strings.Split(string(envData), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if idx := strings.Index(line, "="); idx > 0 {
				key := strings.TrimSpace(line[:idx])
				val := strings.TrimSpace(line[idx+1:])
				// Remove quotes if present
				val = strings.Trim(val, `"'`)
				if key != "" && config.GetEnvDirect(key) == "" {
					os.Setenv(key, val)
				}
			}
		}
	}

	// Propagate ALL environment variables from .env to runtime env
	// This ensures docker-compose gets the same config as the Go application
	// Read .env file and copy all non-comment, non-empty lines
	// Do multiple passes to handle variable references (e.g., ${MODEL_CACHE})
	if envData, err := os.ReadFile(".env"); err == nil {
		// First pass: collect all raw values
		rawEnv := make(map[string]string)
		for _, line := range strings.Split(string(envData), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			// Strip inline comments (e.g., "VAR=value # comment" → "VAR=value")
			if commentIdx := strings.Index(line, "#"); commentIdx > 0 {
				line = strings.TrimSpace(line[:commentIdx])
			}
			if idx := strings.Index(line, "="); idx > 0 {
				key := strings.TrimSpace(line[:idx])
				val := strings.TrimSpace(line[idx+1:])
				// Remove quotes if present
				val = strings.Trim(val, `"'`)
				if key != "" {
					rawEnv[key] = val
				}
			}
		}

		// Second pass: expand all variables (up to 10 iterations for nested refs)
		for i := 0; i < 10; i++ {
			changed := false
			for key, val := range rawEnv {
				expanded := os.Expand(val, func(varName string) string {
					// Try runtimeEnv first (already expanded values like HOME, MODEL_CACHE)
					if v, ok := runtimeEnv[varName]; ok {
						return v
					}
					// Then try rawEnv (other .env values)
					if v, ok := rawEnv[varName]; ok {
						return v
					}
					// Finally try OS environment
					return os.Getenv(varName)
				})
				if expanded != val {
					rawEnv[key] = expanded
					changed = true
				}
			}
			if !changed {
				break // All variables fully expanded
			}
		}

		// Third pass: copy to runtimeEnv
		for key, val := range rawEnv {
			if val != "" {
				runtimeEnv[key] = val
			}
		}
	}

	// Map host model paths into the container mount (/models)
	if hostCache := strings.TrimSpace(runtimeEnv["MODEL_CACHE"]); hostCache != "" {
		hostCache = filepath.Clean(hostCache)
		toContainerPath := func(p string) (string, bool) {
			if p == "" {
				return "", false
			}
			if strings.HasPrefix(p, "/models/") || p == "/models" {
				return "", false
			}
			clean := filepath.Clean(p)
			host := hostCache
			if runtime.GOOS == "windows" {
				clean = strings.ReplaceAll(clean, "/", `\`)
				host = strings.ReplaceAll(host, "/", `\`)
			}
			if clean == host {
				return "/models", true
			}
			prefix := host + string(os.PathSeparator)
			if !strings.HasPrefix(clean, prefix) {
				return "", false
			}
			rel, err := filepath.Rel(host, clean)
			if err != nil {
				return "", false
			}
			if strings.HasPrefix(rel, "..") {
				return "", false
			}
			rel = filepath.ToSlash(rel)
			if rel == "." || rel == "" {
				return "/models", true
			}
			return "/models/" + strings.TrimPrefix(rel, "/"), true
		}
		for key, val := range runtimeEnv {
			if key == "MODEL_CACHE" || strings.TrimSpace(val) == "" {
				continue
			}
			if mapped, ok := toContainerPath(val); ok {
				if st, err := os.Stat(strings.TrimSpace(val)); err == nil && (st.Mode().IsRegular() || st.IsDir()) {
					runtimeEnv[key] = mapped
				}
			}
		}
	}

	// Set defaults for optional variables before validation
	// FLUXIBRI_BACKEND defaults to LocalAI (OpenAI-compatible REST backend)
	if runtimeEnv["FLUXIBRI_BACKEND"] == "" {
		runtimeEnv["FLUXIBRI_BACKEND"] = "localai"
	}

	// TAG: Auto-derive from git commit hash for Docker image tagging
	// Per AGENTS.md: Never hardcode TAG=latest, always use git hash for reproducibility
	// This is the SINGLE SOURCE OF TRUTH for TAG - written once, used everywhere
	if runtimeEnv["TAG"] == "" {
		if gitHash, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			tag := strings.TrimSpace(string(gitHash))
			if tag != "" {
				// Check for uncommitted changes (warn but allow with -dirty suffix)
				if statusOut, err := exec.Command("git", "status", "--porcelain").Output(); err == nil {
					if len(strings.TrimSpace(string(statusOut))) > 0 {
						tag += "-dirty"
						fmt.Fprintf(os.Stderr, "⚠️  Warning: Uncommitted changes detected, TAG=%s\n", tag)
					}
				}
				runtimeEnv["TAG"] = tag
			}
		}
		// Fallback if git not available or not a repo
		if runtimeEnv["TAG"] == "" {
			runtimeEnv["TAG"] = "unknown"
		}
	}

	// Validate required variables BEFORE writing .env.runtime
	// This ensures clear errors if critical config is missing
	requiredVars := []string{
		"MODEL_CACHE",
		"SMALL_MODEL_PATH",
		"MICRO_MODEL_PATH",
		"BIG_MODEL_PATH",
		"FLUXIBRI_BACKEND",
		"REDIS_URL",
		"REDIS_HOST",
		"ORCHESTRATOR_HOST",
		"ORCHESTRATOR_GRPC_PORT",
		"ORCHESTRATOR_ADDR",
		"STREAM_STOP_SEQUENCES",
		"NODE_REGISTRY_BACKEND",
		"PHI3_PATH",
	}
	var missing []string
	for _, key := range requiredVars {
		// Check runtimeEnv first (already set), then rawEnv (from .env file)
		val := runtimeEnv[key]
		if val == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		// Keep CLI behavior minimal for quick flows: do not auto-create or auto-fix
		// environment here. The canonical setup script `./scripts/quickstart.sh`
		// is responsible for installing dependencies, building images, and
		// preparing a valid `.env`. If required variables are missing, instruct
		// the user to run the quickstart script and avoid making assumptions.
		var sb strings.Builder
		sb.WriteString("❌ REQUIRED VARIABLES missing from .env file:\n")
		for _, k := range missing {
			sb.WriteString("  ")
			sb.WriteString(k)
			sb.WriteString("\n")
		}
		sb.WriteString("\nPlease run the quickstart script to prepare your environment and images:\n")
		sb.WriteString("  ./scripts/quickstart.sh --force-build --prebuild-all\n\n")
		sb.WriteString("If you already ran quickstart, copy the example env and edit values as needed:\n")
		sb.WriteString("  cp .env.example .env && nano .env && ./fluxibri up --quick\n")
		return errors.New(sb.String())
	}

	// Override service addresses for container networking (DNS names instead of localhost)
	// Compose services connect to Redis inside the network; embed password when set
	redisPassword := runtimeEnv["REDIS_PASSWORD"]
	if redisPassword == "" {
		redisPassword = viper.GetString("REDIS_PASSWORD")
	}
	// Store password back so it's written to .env.runtime and available to containers
	if redisPassword != "" {
		runtimeEnv["REDIS_PASSWORD"] = redisPassword
	}
	runtimeEnv["REDIS_URL"] = buildRedisURL("redis", 6379, redisPassword)

	// DRY: Consolidate container service name mappings (Docker DNS names)
	// These are Docker service names that resolve inside containers via docker-compose DNS
	serviceAddrs := map[string]string{
		"REDIS_HOST":             "redis",
		"ORCHESTRATOR_HOST":      "orchestrator",
		"ORCHESTRATOR_GRPC_PORT": "9000",
		"ORCHESTRATOR_ADDR":      "orchestrator:9000",
		"RETRIEVER_ADDR":         "retriever:9001",
		"LATENT_REASONER_ADDR":   "latentreasoner:9105",
		"LLAMA_SERVER_ENDPOINT":  "http://llama_server:8080",
		"NODE_REGISTRY_BACKEND":  "redis",
	}
	for key, value := range serviceAddrs {
		// Only set if not already configured (allow overrides via .env or viper)
		if strings.TrimSpace(runtimeEnv[key]) == "" || key == "NODE_REGISTRY_BACKEND" {
			runtimeEnv[key] = value
		}
	}

	// Prefer the bundled SearxNG container when running under docker-compose to avoid
	// public rate limits and localhost resolution issues inside other containers.
	searxPort := viper.GetString("cluster.services.searxng.api")
	if searxPort == "" {
		searxPort = "8080" // Fallback
	}
	defaultSearxEndpoint := "http://searxng:" + searxPort + "/search"
	fallbackCandidates := make([]string, 0, 8)
	if current := strings.TrimSpace(runtimeEnv["SEARXNG_ENDPOINT"]); current != "" {
		fallbackCandidates = append(fallbackCandidates, current)
	}
	if existing := strings.TrimSpace(runtimeEnv["SEARXNG_FALLBACKS"]); existing != "" {
		for _, item := range strings.Split(existing, ",") {
			fallbackCandidates = append(fallbackCandidates, item)
		}
	}
	// Provide a couple of sane public fallbacks in case the local instance fails.
	fallbackCandidates = append(fallbackCandidates,
		"https://searx.be/search",
		"https://searx.tiekoetter.com/search",
	)
	normalizedFallbacks := make([]string, 0, len(fallbackCandidates))
	seenFallbacks := make(map[string]struct{}, len(fallbackCandidates))
	for _, candidate := range fallbackCandidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		parsed, err := urlpkg.Parse(candidate)
		if err != nil {
			continue
		}
		if parsed.Scheme == "" {
			parsed.Scheme = "https"
		}
		if parsed.Path == "" || parsed.Path == "/" {
			parsed.Path = "/search"
		}
		parsed.RawQuery = ""
		host := strings.ToLower(parsed.Hostname())
		if host == "" || host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0" || strings.HasPrefix(host, "searxng") {
			continue
		}
		candidate = parsed.String()
		lower := strings.ToLower(candidate)
		if _, seen := seenFallbacks[lower]; seen {
			continue
		}
		seenFallbacks[lower] = struct{}{}
		normalizedFallbacks = append(normalizedFallbacks, candidate)
	}
	runtimeEnv["SEARXNG_ENDPOINT"] = defaultSearxEndpoint
	if len(normalizedFallbacks) > 0 {
		runtimeEnv["SEARXNG_FALLBACKS"] = strings.Join(normalizedFallbacks, ",")
	} else {
		delete(runtimeEnv, "SEARXNG_FALLBACKS")
	}
	runtimeEnv["SEARXNG_DISCOVER"] = "0"

	// Map host certificate paths to container volume paths.
	setContainerCertPath := func(envKey, fallback string) {
		val := strings.TrimSpace(viper.GetString(envKey))
		if val == "" {
			// If the value was already provided via criticalVars (e.g., from .env),
			// reuse it instead of the viper lookup.
			if existing := strings.TrimSpace(runtimeEnv[envKey]); existing != "" {
				val = existing
			}
		}
		if val == "" {
			return
		}
		base := filepath.Base(val)
		if base == "" || base == "." {
			base = fallback
		}
		runtimeEnv[envKey] = filepath.ToSlash(filepath.Join("/app/certs", base))
	}
	setContainerCertPath("GRPC_CERT_FILE", "orchestrator.crt")
	setContainerCertPath("GRPC_KEY_FILE", "orchestrator.key")
	setContainerCertPath("GRPC_CA_FILE", "ca.crt")
	setContainerCertPath("TLS_CERT", "worker.crt")
	setContainerCertPath("TLS_KEY", "worker.key")
	setContainerCertPath("CA_CERT", "ca.crt")

	// DRY: Map retriever certs to worker certs if not set (consolidate TrimSpace calls)
	mappings := [][2]string{
		{"RETRIEVER_CA", "GRPC_CA_FILE"},
		{"RETRIEVER_CERT", "TLS_CERT"},
		{"RETRIEVER_KEY", "TLS_KEY"},
	}
	for _, mapping := range mappings {
		target, source := mapping[0], mapping[1]
		targetVal := strings.TrimSpace(runtimeEnv[target])
		sourceVal := strings.TrimSpace(runtimeEnv[source])
		if targetVal == "" && sourceVal != "" {
			runtimeEnv[target] = runtimeEnv[source]
		}
	}

	setContainerCertPath("RETRIEVER_CA", "ca.crt")
	setContainerCertPath("RETRIEVER_CERT", "worker.crt")
	setContainerCertPath("RETRIEVER_KEY", "worker.key")

	certFile := strings.TrimSpace(runtimeEnv["GRPC_CERT_FILE"])
	tlsCert := strings.TrimSpace(runtimeEnv["TLS_CERT"])
	if certFile == "" && tlsCert == "" {
		runtimeEnv["WORKER_INSECURE"] = "1"
	} else {
		delete(runtimeEnv, "WORKER_INSECURE")
	}

	// DRY: Mirror WORKER_INSECURE to EMBED_INSECURE (consolidated logic)
	if runtimeEnv["WORKER_INSECURE"] == "1" {
		runtimeEnv["EMBED_INSECURE"] = "1"
	} else {
		delete(runtimeEnv, "EMBED_INSECURE")
	}

	// DRY: Consolidate EMBED_* certificate mappings
	embedMappings := [][2]string{
		{"EMBED_CA_FILE", "GRPC_CA_FILE"},
		{"EMBED_TLS_CERT", "TLS_CERT"},
		{"EMBED_TLS_KEY", "TLS_KEY"},
	}
	for _, mapping := range embedMappings {
		embedKey, sourceKey := mapping[0], mapping[1]
		if runtimeEnv[embedKey] == "" && runtimeEnv[sourceKey] != "" {
			runtimeEnv[embedKey] = runtimeEnv[sourceKey]
		}
	}

	// DRY PRINCIPLE: Ensure REGISTRY and TAG are set in runtimeEnv before writing .env.compose
	// These values must be available for docker-compose YAML interpolation
	if runtimeEnv["REGISTRY"] == "" {
		runtimeEnv["REGISTRY"] = viper.GetString("REGISTRY")
		if runtimeEnv["REGISTRY"] == "" {
			runtimeEnv["REGISTRY"] = "localhost:5000" // Default fallback
		}
	}
	if runtimeEnv["TAG"] == "" {
		runtimeEnv["TAG"] = "local"
	}
	if runtimeEnv["FLUXIBRI_BACKEND"] == "" {
		runtimeEnv["FLUXIBRI_BACKEND"] = "localai"
	}

	if strings.TrimSpace(runtimeEnv["WARP_EMBED_ENDPOINT"]) == "" {
		runtimeEnv["WARP_EMBED_ENDPOINT"] = "http://embed_server:8125"
	}

	// DRY PRINCIPLE: Use shared envcompose package (single source of truth)
	// This ensures prepare.sh and install_stack.go generate identical .env.compose files
	if err := envcompose.Generate(envcompose.Config{
		Registry:          runtimeEnv["REGISTRY"],
		Tag:               runtimeEnv["TAG"],
		FluxibriBackend:   runtimeEnv["FLUXIBRI_BACKEND"],
		WarpEmbedEndpoint: runtimeEnv["WARP_EMBED_ENDPOINT"],
	}); err != nil {
		fmt.Fprintf(stderr, "[ERROR] Failed to generate .env.compose: %v\n", err)
		return fmt.Errorf("failed to generate .env.compose: %w", err)
	}
	if verbose {
		fmt.Fprintf(stdout, "[up] ✅ Generated deploy/compose/.env.compose for docker-compose interpolation\n")
	}

	// Docker Compose reads .env and .env.local from root via docker-compose.yml env_file directive
	// We don't need a separate .env.runtime file - configuration is consolidated into:
	// - .env: version-controlled defaults
	// - .env.local: machine-specific overrides (gitignored)
	// - .env.compose: auto-generated interpolation variables (for docker-compose YAML substitution)
	// This eliminates file synchronization issues and keeps DRY principle
	if verbose {
		fmt.Fprintf(stdout, "[up] ✅ Configuration ready (%d variables, using .env + .env.local + .env.compose)\n", len(runtimeEnv))
	}

	// Optional: expose retriever host port via an override file
	override := filepath.Join("deploy", "compose", "docker-compose.override.yml")
	exposeRetriever := viper.GetString("EXPOSE_RETRIEVER") == "1" || viper.GetString("RETRIEVER_HOST_PORT") != ""
	if exposeRetriever {
		hostPort := viper.GetString("RETRIEVER_HOST_PORT")
		if hostPort == "" {
			hostPort = "9001"
		}
		content := fmt.Sprintf("services:\n  retriever:\n    ports:\n      - \"%s:9001\"\n", hostPort)
		_ = os.WriteFile(override, []byte(content), 0o644)
	} else {
		// Remove stale override to avoid accidental exposure
		_ = os.Remove(override)
	}

	if writeOnly {
		return nil
	}

	// DRY: Load .env.compose (docker-compose YAML interpolation variables) via --env-file flag
	// This is the official way to pass env vars for ${VAR} substitution in docker-compose.yml
	// .env.compose was generated earlier in this function by envcompose.Generate()
	envComposeFile := filepath.Join("deploy", "compose", ".env.compose")
	args := []string{"compose", "-f", compose, "--env-file", envComposeFile}
	if exposeRetriever {
		args = append(args, "-f", override)
	}
	// Enable monitoring and logging profiles by default for observability
	args = append(args, "--profile", "monitoring", "--profile", "logging")

	if ok, missing := automationProfileStatus(runtimeEnv); ok {
		args = append(args, "--profile", "automation")
		if verbose {
			fmt.Fprintf(stdout, "[up] Enabling automation profile (n8n + Postgres)\n")
		}
	} else if verbose && len(missing) > 0 {
		fmt.Fprintf(stdout, "[up] Skipping automation profile (missing secrets: %s)\n", strings.Join(missing, ", "))
	}

	// Determine the main profile based on role (must be set explicitly when using --profile flags)
	roleNorm := strings.ToLower(strings.TrimSpace(role))
	mainProfile := "single" // default for empty/single role
	switch roleNorm {
	case "controller":
		mainProfile = "controller"
	case "workers", "worker":
		mainProfile = "workers"
	}
	args = append(args, "--profile", mainProfile)

	upArgs := append(append([]string(nil), args...), "up", "-d")
	// Always pull latest images from registry and recreate containers to ensure we use newest builds
	upArgs = append(upArgs, "--pull", "always", "--force-recreate")
	if skipBuild {
		upArgs = append(upArgs, "--no-build")
	}
	downArgs := append(append([]string(nil), args...), "down", "--remove-orphans", "--timeout", "30")
	// Remove containers from previous runs that could conflict with Compose names.
	stale := []string{
		config.RedisContainerName(),
		"orchestrator",
		// ARCHIVED (October 2025): CGO workers replaced by Ollama/LocalAI HTTP backends
		"worker_small",
		"worker_micro",
		"worker_big",
		"retriever",
		"api_server",
		"context_builder",
		"energy_manager",
		"mcp_gateway",
		"compose-llama_server-1",
	}
	for _, name := range stale {
		if name == "" {
			continue
		}
		_ = exec.Command("docker", "rm", "-f", name).Run()
	}
	// Prepare docker command for bringing the stack up
	c := execCommand("docker", upArgs...)
	// DEBUG: Print the actual docker compose command
	fmt.Fprintf(stderr, "[DEBUG] Docker Compose Command: docker %s\n", strings.Join(upArgs, " "))
	// Prefer Bake delegation for compose builds when present unless we explicitly skip builds
	env := os.Environ()
	setEnv := func(key, value string) {
		prefix := key + "="
		replaced := false
		for i, kv := range env {
			if strings.HasPrefix(kv, prefix) {
				if value == "" {
					// remove entry while preserving order
					env = append(env[:i], env[i+1:]...)
				} else {
					env[i] = prefix + value
				}
				replaced = true
				break
			}
		}
		if !replaced && value != "" {
			env = append(env, prefix+value)
		}
	}
	for _, key := range []string{"GRPC_CERT_FILE", "GRPC_KEY_FILE", "GRPC_CA_FILE", "TLS_CERT", "TLS_KEY", "CA_CERT", "NODE_REGISTRY_BACKEND", "RETRIEVER_CA", "RETRIEVER_CERT", "RETRIEVER_KEY"} {
		setEnv(key, runtimeEnv[key])
	}
	// NOTE: Do NOT clear MODEL_CACHE - it's needed for volume mounts in docker-compose.yml
	// The .env.runtime file has the expanded path (e.g., /home/user/fluxibri-models)
	// env = append(env, "MODEL_CACHE=")  // REMOVED - was breaking volume mounts
	// Force container-friendly endpoints so compose services use in-cluster DNS instead of host overrides
	env = append(env, "REDIS_URL="+buildRedisURL("redis", 6379, redisPassword), "REDIS_HOST=redis", "REDIS_RS_HOST=redis")
	if runtimeEnv["WORKER_INSECURE"] == "1" {
		env = append(env, "WORKER_INSECURE=1")
	}
	llamaPort := viper.GetString("cluster.services.llama_box.api")
	if llamaPort == "" {
		llamaPort = "8080" // Fallback
	}
	env = append(env, "LLAMA_SERVER_ENDPOINT=http://llama_server:"+llamaPort)
	env = append(env, "ORCHESTRATOR_HOST=orchestrator")
	env = append(env, "ORCHESTRATOR_GRPC_PORT=9000")
	env = append(env, "ORCHESTRATOR_ADDR=orchestrator:9000")
	env = append(env, "RETRIEVER_ADDR=retriever:9001")
	env = append(env, "LATENT_REASONER_ADDR=latentreasoner:9105")
	// Set critical model/backend variables from runtimeEnv to override root .env
	for _, key := range []string{"FLUXIBRI_BACKEND", "SMALL_MODEL_PATH", "MICRO_MODEL_PATH", "BIG_MODEL_PATH", "PHI3_PATH", "STREAM_STOP_SEQUENCES", "NODE_REGISTRY_BACKEND"} {
		if val := runtimeEnv[key]; val != "" {
			setEnv(key, val)
		}
	}
	if skipBuild {
		env = append(env, "COMPOSE_BAKE=0", "COMPOSE_DOCKER_CLI_BUILD=0")
	} else {
		env = append(env, "COMPOSE_BAKE=true", "COMPOSE_DOCKER_CLI_BUILD=1")
	}
	// Ensure MODEL_CACHE is available for compose variable substitution
	{
		// Ensure MODEL_CACHE is expanded (no $HOME or ~ remains)
		curr := viper.GetString("MODEL_CACHE")
		home, _ := os.UserHomeDir()
		if curr != "" {
			mcExp := os.ExpandEnv(curr)
			if strings.HasPrefix(mcExp, "~") && home != "" {
				mcExp = strings.Replace(mcExp, "~", home, 1)
			}
			if mcExp != curr {
				env = append(env, "MODEL_CACHE="+mcExp)
			}
		} else if mc := viper.GetString("MODEL_CACHE"); mc != "" {
			mcExp := os.ExpandEnv(mc)
			if strings.HasPrefix(mcExp, "~") && home != "" {
				mcExp = strings.Replace(mcExp, "~", home, 1)
			}
			env = append(env, "MODEL_CACHE="+mcExp)
		}
	}
	// Ensure LLAMA_SERVER_MODEL points to an existing file in MODEL_CACHE; fallback to curated Mistral if not
	if mc := func() string {
		h, _ := os.UserHomeDir()
		v := viper.GetString("MODEL_CACHE")
		v = os.ExpandEnv(v)
		if strings.HasPrefix(v, "~") && h != "" {
			v = strings.Replace(v, "~", h, 1)
		}
		return v
	}(); mc != "" {
		desired := viper.GetString("LLAMA_SERVER_MODEL")
		// Map container path /models/... to host path under MODEL_CACHE
		toHost := func(p string) string {
			if strings.HasPrefix(p, "/models/") {
				return filepath.Join(mc, strings.TrimPrefix(p, "/models/"))
			}
			return p
		}
		needFallback := true
		if desired != "" {
			if st, err := os.Stat(toHost(desired)); err == nil && !st.IsDir() {
				needFallback = false
			}
		}
		if needFallback {
			mistral := filepath.Join(mc, "mistral-7b-instruct-v0.2", "mistral-7b-instruct-v0.2.Q4_K_M.gguf")
			if st, err := os.Stat(mistral); err == nil && !st.IsDir() {
				env = append(env, "LLAMA_SERVER_MODEL=/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf")
			}
		}
	}
	// Select role-specific profiles for distributed mode
	// Note: --profile flags are already set above (lines 234-243), so COMPOSE_PROFILES is not needed
	r := strings.ToLower(strings.TrimSpace(role))
	switch r {
	case "controller":
		// Profile already set via --profile flag
	case "workers", "worker":
		// Profile already set via --profile flag
		// Workers need to point to the controller's Redis/Llama endpoints
		host := controller
		if host == "" {
			// fall back to ORCHESTRATOR_HOST or NODE_IP
			host = viper.GetString("ORCHESTRATOR_HOST")
			if host == "" {
				host = viper.GetString("NODE_IP")
			}
		}
		if host != "" {
			if viper.GetString("REDIS_URL") == "" {
				env = append(env, "REDIS_URL="+buildRedisURL(host, 6379, redisPassword))
			}
			if viper.GetString("LLAMA_SERVER_ENDPOINT") == "" {
				llamaPort := viper.GetString("cluster.services.llama_box.api")
				if llamaPort == "" {
					llamaPort = "8080" // Fallback
				}
				env = append(env, "LLAMA_SERVER_ENDPOINT=http://"+host+":"+llamaPort)
			}
		}
		// Auto-scale workers based on memory: disable worker_big on low-memory nodes
		if memTotalGB() < 12 {
			c.Args = append(c.Args, "--scale", "worker_big=0")
		}
	case "single", "":
		// Profile already set via --profile flag
	default:
		// Profile already set via --profile flag (defaults to single)
	}
	// Bring the stack down before starting to avoid container name conflicts.
	if downCmd := execCommand("docker", downArgs...); downCmd != nil {
		downCmd.Env = env
		downCmd.Stdout = stdout
		downCmd.Stderr = stderr
		_ = downCmd.Run()
	}
	// Finally start the stack
	// If a local registry compose is part of COMPOSE_FILE, avoid port clashes
	// by falling back from 5000 to 5050 when 5000 is already in use.
	regPort := viper.GetString("REGISTRY_PORT")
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
		if viper.GetString("REGISTRY") == "" {
			env = append(env, "REGISTRY=127.0.0.1:"+regPort)
		}
	}
	// Avoid port clash for llama_server host binding (default 8081)
	hostPort := viper.GetString("LLAMA_SERVER_HOST_PORT")
	if hostPort == "" {
		hostPort = "8081"
	}
	if ln, err := net.Listen("tcp", ":"+hostPort); err == nil {
		_ = ln.Close()
	} else {
		// try a common alternative
		for _, alt := range []string{"8088", "8090", "8091"} {
			if ln2, err2 := net.Listen("tcp", ":"+alt); err2 == nil {
				_ = ln2.Close()
				hostPort = alt
				break
			}
		}
		// propagate chosen/fallback port so compose substitution works
		env = append(env, "LLAMA_SERVER_HOST_PORT="+hostPort)
		// and mirror into compose env-file
		runtimeEnv["LLAMA_SERVER_HOST_PORT"] = hostPort
	}
	// Ensure HOME is set for docker/buildx environment variable expansion.
	if config.GetEnvDirect("HOME") == "" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			env = append(env, "HOME="+h)
		}
	}
	// Keep TAG stable: only compute if not set by caller (runInstallStack)
	// Development: Default to :latest for fast iteration without git commits.
	// Production: Caller sets TAG explicitly (e.g., from CI/CD pipeline).
	if config.GetEnvDirect("TAG") == "" {
		env = append(env, "TAG=latest")
	}
	// De‑duplicate environment (ensure our overrides win)
	c.Env = dedupeEnv(env)
	if verbose {
		c.Stdout = stdout
		c.Stderr = stderr
	} else {
		c.Stdout = stdout
		c.Stderr = stderr
	}
	return c.Run()
}

// dedupeEnv ensures later entries override earlier ones and returns a unique env list
func dedupeEnv(in []string) []string {
	m := make(map[string]string, len(in))
	order := make([]string, 0, len(in))
	for _, kv := range in {
		if kv == "" {
			continue
		}
		parts := strings.SplitN(kv, "=", 2)
		key := parts[0]
		val := ""
		if len(parts) > 1 {
			val = parts[1]
		}
		if _, seen := m[key]; !seen {
			order = append(order, key)
		}
		m[key] = val
	}
	out := make([]string, 0, len(m))
	for _, k := range order {
		out = append(out, k+"="+m[k])
	}
	return out
}

// smokeTestAPI posts a tiny chat prompt to the local API and verifies a response
func smokeTestAPI(base string, timeout time.Duration) error {
	if base == "" {
		base = "http://localhost:8100"
	}
	url := strings.TrimRight(base, "/") + "/v1/chat/completions"
	body := map[string]any{
		"messages": []map[string]string{{"role": "user", "content": "hello"}},
		"stream":   false,
	}
	b, _ := json.Marshal(body)
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("api status: %s", resp.Status)
	}
	var m struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return err
	}
	if len(m.Choices) == 0 || strings.TrimSpace(m.Choices[0].Message.Content) == "" {
		return errors.New("empty API response")
	}
	return nil
}

// buildLlamaIfMissing configures and compiles llama.cpp via CMake when libllama.a is absent.
func buildLlamaIfMissing(verbose bool) error {
	arch := runtime.GOARCH
	out := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
	if _, err := os.Stat(out); err == nil {
		return nil
	}
	// Configure
	args := []string{"-S", "third_party/llama.cpp", "-B", filepath.Dir(out), "-DLLAMA_BUILD_TESTS=OFF"}
	c := execCommand("cmake", args...)
	if verbose {
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
	}
	if err := c.Run(); err != nil {
		return err
	}
	// Build
	// Parallelism: use runtime.NumCPU()
	par := fmt.Sprintf("%d", runtime.NumCPU())
	b := execCommand("cmake", "--build", filepath.Dir(out), "--config", "Release", "--parallel", par)
	if verbose {
		b.Stdout, b.Stderr = os.Stdout, os.Stderr
	}
	if err := b.Run(); err != nil {
		return err
	}
	if _, err := os.Stat(out); err != nil {
		return err
	}
	return nil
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

func kubectlApplyManifests(files []string, verbose bool, stdout, stderr io.Writer) error {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return fmt.Errorf("kubectl not found in PATH")
	}
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("manifest not found: %s", f)
		}
		c := execCommand("kubectl", "apply", "-f", f)
		if verbose {
			c.Stdout = stdout
			c.Stderr = stderr
		}
		if err := c.Run(); err != nil {
			return fmt.Errorf("kubectl apply %s: %w", f, err)
		}
	}
	return nil
}

func rolloutWait(kindName string, timeout time.Duration, stdout, stderr io.Writer) error {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return nil // skip silently when kubectl is unavailable
	}
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	_ = context.Background() // no-op to satisfy import when rollout is skipped
	c := execCommand("kubectl", "rollout", "status", kindName, "--timeout", timeout.String())
	c.Stdout = stdout
	c.Stderr = stderr
	return c.Run()
}

// tagImagesAsLatest tags all built service images with :latest alias
// so docker-compose defaults always use the newest build.
// Since buildx bake pushes directly to the registry, we need to:
// 1. Pull the image with the git-hash tag from registry
// 2. Tag it locally as :latest
// 3. Push the :latest tag back to registry
func tagImagesAsLatest(verbose bool, logger *workspace.OperationLogger) error {
	// Allow an explicit opt-out. When set, do not attempt to pull/tag/push images.
	if os.Getenv("FLUXIBRI_SKIP_IMAGE_SYNC") == "1" {
		if verbose {
			logger.Println("[up] FLUXIBRI_SKIP_IMAGE_SYNC=1 set; skipping image sync/tagging")
		}
		return nil
	}

	tag := config.GetEnvDirect("TAG")
	if tag == "" || tag == "latest" {
		// Already using latest or no tag set
		return nil
	}

	registry := viper.GetString("REGISTRY")
	if strings.TrimSpace(registry) == "" {
		// No registry configured — skip image sync to keep `up --quick` lightweight
		if verbose {
			logger.Println("[up] No REGISTRY configured; skipping image sync/tagging")
		}
		return nil
	}

	services := []string{
		"fluxibri-orchestrator",
		"fluxibri-api_server",
		"fluxibri-retriever",
		"fluxibri-latentreasoner",
		"fluxibri-embed_server",
		"fluxibri-context_builder",
		"fluxibri-energy_manager",
		"fluxibri-mcp_gateway",
		// ARCHIVED (October 2025): CGO workers replaced by Ollama/LocalAI HTTP backends
		// "fluxibri-worker_small",
		// "fluxibri-worker_micro",
		// "fluxibri-worker_big",
	}

	// Process services in parallel for faster tagging/pushing
	// Use worker pool pattern to avoid overwhelming Docker daemon
	type tagPushJob struct {
		service  string
		srcImage string
		dstImage string
	}

	jobs := make([]tagPushJob, 0, len(services))
	for _, svc := range services {
		srcImage := fmt.Sprintf("%s/%s:%s", registry, svc, tag)
		dstImage := fmt.Sprintf("%s/%s:latest", registry, svc)
		jobs = append(jobs, tagPushJob{
			service:  svc,
			srcImage: srcImage,
			dstImage: dstImage,
		})
	}

	// Worker pool: limit to 4 concurrent operations (balance speed vs Docker daemon load)
	maxWorkers := 4
	jobChan := make(chan tagPushJob, len(jobs))
	errChan := make(chan error, len(jobs))
	var wg sync.WaitGroup

	// Start workers
	for w := 0; w < maxWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobChan {
				// Step 1: Pull the git-hash tagged image from registry
				if verbose {
					logger.Printf("[up] Pulling %s:%s from registry\n", job.service, tag)
				}
				pullCmd := execCommand("docker", "pull", job.srcImage)
				pullCmd.Stdout = io.Discard
				pullCmd.Stderr = io.Discard
				if err := pullCmd.Run(); err != nil {
					// Image might not exist (e.g., optional services not built), skip
					if verbose {
						logger.Printf("[up] Skipping %s (not in registry): %v\n", job.service, err)
					}
					continue
				}

				// Step 2: Tag locally as :latest (DRY: consolidate docker command execution)
				if verbose {
					logger.Printf("[up] Tagging %s as :latest\n", job.service)
				}
				if err := runDockerCommand(job.service, execCommand("docker", "tag", job.srcImage, job.dstImage), "tag", errChan); err != nil {
					continue
				}

				// Step 3: Push :latest tag back to registry
				if verbose {
					logger.Printf("[up] Pushing %s:latest to registry\n", job.service)
				}
				pushCmd := execCommand("docker", "push", job.dstImage)
				pushCmd.Stdout = io.Discard
				pushCmd.Stderr = io.Discard
				_ = runDockerCommand(job.service, pushCmd, "push", errChan)
			}
		}()
	}

	// Enqueue jobs
	for _, job := range jobs {
		jobChan <- job
	}
	close(jobChan)

	// Wait for all workers to finish
	wg.Wait()
	close(errChan)

	// Collect any errors (non-fatal warnings)
	for err := range errChan {
		logger.Printf("[up] Warning: %v\n", err)
	}

	if verbose {
		logger.Println("[up] All images tagged and pushed as :latest")
	}
	return nil
}

func runInstallStack(mode string, doBuild, doPush, doCompose, doK3s, verbose bool, role, controller, platforms string) (err error) {
	platforms = normalizeStackPlatforms(platforms)
	logger, logErr := workspace.NewOperationLoggerWithTime("cli", "install_stack", time.Now())
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "⚠️  install stack log disabled: %v\n", logErr)
	}
	logger.WriteHeader("fluxibri install stack", versionString())
	defer func() {
		logger.LogJSON(map[string]any{
			"type":      "cli_install_stack_exit",
			"ts":        time.Now().Format(time.RFC3339Nano),
			"ok":        err == nil,
			"error":     errorString(err),
			"mode":      mode,
			"role":      role,
			"build":     doBuild,
			"push":      doPush,
			"compose":   doCompose,
			"k3s":       doK3s,
			"platforms": platforms,
		})
		_ = logger.Close()
	}()

	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "docker"
	}

	logger.LogJSON(map[string]any{
		"type":       "cli_install_stack_start",
		"ts":         logger.StartedAt().Format(time.RFC3339Nano),
		"mode":       mode,
		"build":      doBuild,
		"push":       doPush,
		"compose":    doCompose,
		"k3s":        doK3s,
		"verbose":    verbose,
		"role":       role,
		"controller": controller,
		"platforms":  platforms,
		"version":    versionString(),
	})
	if path := logger.Path(); path != "" {
		logger.Errorf("Log file: %s\n", path)
	}

	if err := config.LoadAll(); err != nil {
		return err
	}
	// Force line-oriented, non-interactive progress for child tools so TUI capture is stable.
	if config.GetEnvDirect("COMPOSE_PROGRESS") == "" {
		_ = os.Setenv("COMPOSE_PROGRESS", "plain")
	}
	if config.GetEnvDirect("BUILDKIT_PROGRESS") == "" {
		_ = os.Setenv("BUILDKIT_PROGRESS", "plain")
	}
	if config.GetEnvDirect("DOCKER_BUILDKIT") == "" {
		_ = os.Setenv("DOCKER_BUILDKIT", "1")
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
	// Development: Always use :latest for simplicity and fast iteration.
	// Production: Set TAG env var explicitly (e.g., TAG=v1.2.3) before build.
	if config.GetEnvDirect("TAG") == "" {
		_ = os.Setenv("TAG", "latest")
		if verbose {
			logger.Println("[up] Using :latest tag for development (fast iteration)")
		}
	}

	switch mode {
	case "docker":
		// Optional build/push via builder package
		if doBuild {
			if verbose {
				logger.Println("[up] Building images with docker buildx bake (plain progress)…")
			}
			// Ensure llama library exists locally (best-effort)
			_ = buildLlamaIfMissing(verbose)
			if err := withBuilderWriters(logger.Stdout(), logger.Stderr(), func() error {
				return builderpkg.Build("llmbuilder", platforms, true, verbose)
			}); err != nil {
				return err
			}
		}

		// ALWAYS tag images as :latest, even without rebuild.
		// This ensures docker-compose uses the newest built images (from quickstart.sh)
		// even when TUI Quick Up runs with --build=false.
		// Critical for worker cascade deployments: prevents stale containers from running old code.
		if err := tagImagesAsLatest(verbose, logger); err != nil {
			logger.Printf("[up] Warning: Failed to tag images as :latest: %v\n", err)
			// Don't fail the whole operation, just warn
		}
		skipComposeBuild := !doBuild || viper.GetString("FLUXIBRI_SKIP_COMPOSE_BUILD") == "1"
		if doCompose {
			// If we just tagged new images as :latest, restart containers to pick them up.
			// This ensures TUI Quick Up (--build=false) still gets fresh containers after quickstart.sh builds.
			// Check if we have a non-empty TAG (indicates new build) or if BUILD_TIMESTAMP changed.
			tag := config.GetEnvDirect("TAG")
			shouldRestart := tag != "" && tag != "latest"
			if shouldRestart {
				if verbose {
					logger.Println("[up] Restarting containers to pick up newly tagged :latest images…")
				}
				downCmd := execCommand("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "down")
				downCmd.Stdout = io.Discard
				downCmd.Stderr = logger.Stderr()
				_ = downCmd.Run() // Best-effort; ignore errors if nothing to stop

				// CRITICAL: Pull fresh :latest images from registry after tagging
				// Docker Compose aggressively caches image SHA256s, so we must
				// explicitly pull to get the newly tagged images.
				if verbose {
					logger.Println("[up] Pulling fresh :latest images from registry…")
				}
				pullCmd := execCommand("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "pull", "--ignore-pull-failures")
				pullCmd.Stdout = io.Discard
				pullCmd.Stderr = logger.Stderr()
				if err := pullCmd.Run(); err != nil {
					logger.Printf("[up] Warning: Some images failed to pull: %v\n", err)
					// Continue anyway - we'll use what's available
				}
			}

			if verbose {
				logger.Println("[up] Starting services with docker compose up (plain progress)…")
			}
			if err := dockerComposeUp("", verbose, role, controller, skipComposeBuild, logger.Stdout(), logger.Stderr(), false); err != nil {
				return err
			}
			// Add a short delay to allow docker-compose to finish its output stream
			// before the main process prints the success message and exits.
			time.Sleep(3 * time.Second)

			// Wait for orchestrator on host:9000
			if err := waitTCP(fmt.Sprintf("localhost:%d", config.OrchestratorPortInt()), 90*time.Second); err != nil {
				return err
			}

			// Clean up stale jobs from previous runs (CRITICAL: prevent endless cascades)
			// This must happen BEFORE seeding to ensure fresh state for new queries
			redisURL := viper.GetString("REDIS_URL")
			if redisURL == "" {
				redisURL = "redis://localhost:6379/0"
			}
			if err := flushRedisBeforeSeed(redisURL, verbose, logger); err != nil {
				logger.Printf("[up] ⚠️  Redis flush failed (non-fatal): %v\n", err)
				// Continue anyway - stale data won't break anything, just causes extra escalations
			}

			// Seed RAG into Redis (optional; best-effort). Pushes demo docs when available.
			if verbose {
				logger.Println("[up] Seeding retrieval index into Redis …")
			}
			seedEnv := []string{"CTX_ONESHOT=1", "CTX_INCREMENTAL=1"}
			// Check CTX_STORE once (DRY: consolidate repeated config check)
			ctxStoreIsWarp := strings.EqualFold(config.CTXStore(), "warp") || strings.EqualFold(viper.GetString("CTX_STORE"), "warp")
			if ctxStoreIsWarp {
				seedEnv = append(seedEnv, "CTX_BUILD_WARP=1")
			}
			if logPath, err := startContextBuilderAsync(seedEnv, "-redis"); err == nil {
				logger.Printf("[up] Context ingest running in background (logs: %s)\n", logPath)

				// Wait for Warp-Core index to be ready if CTX_STORE=warp
				if err := dockerComposeUp("", verbose, role, controller, true, logger.Stdout(), logger.Stderr(), true); err != nil {
					return err
				}
				if ctxStoreIsWarp {
					if verbose {
						logger.Println("[up] Waiting for Warp-Core index to be built...")
					}
					if waitErr := waitForWarpIndex(logPath, 120*time.Second); waitErr != nil {
						logger.Printf("[up] ⚠️  Warp index build timeout: %v\n", waitErr)
						logger.Println("[up] Continuing anyway - retriever will fall back to RedisSearch")
					} else {
						if verbose {
							logger.Println("[up] ✅ Warp-Core index ready")
						}
					}
				}
			} else if errors.Is(err, errContextIngestRunning) {
				logger.Println("[up] Context ingest already in progress; skipping")
			} else {
				logger.Printf("[up] Context ingest start failed: %v\n", err)
			}

			// Basic API smoke test (DRY: extract API port once)
			if verbose {
				logger.Println("[up] Running API smoke test …")
			}
			apiPort := strings.TrimSpace(viper.GetString("API_PORT"))
			if apiPort == "" {
				apiPort = "8100"
			}
			if err := smokeTestAPI("http://localhost:"+apiPort, 15*time.Second); err == nil {
				logger.Println("[up] API smoke test OK")
			}
			// Optional retrieval smoke if retriever is exposed
			if viper.GetString("EXPOSE_RETRIEVER") == "1" || viper.GetString("RETRIEVER_HOST_PORT") != "" {
				hostPort := viper.GetString("RETRIEVER_HOST_PORT")
				if hostPort == "" {
					hostPort = "9001"
				}
				os.Setenv("RETRIEVER_ADDR", "localhost:"+hostPort)
				// Reuse self-check to validate Redis, Retriever health and Orchestrator ping
				if verbose {
					logger.Println("[up] Skipping legacy self-check")
				}
				// _ = runSelfCheck()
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
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return err
			}
		}
		if doK3s {
			// Apply minimal manifests (redis, orchestrator, worker-small, voice-service)
			files := []string{
				filepath.Join("deploy", "k3s", "redis.yaml"),
				filepath.Join("deploy", "k3s", "orchestrator.yaml"),
				filepath.Join("deploy", "k3s", "worker-small.yaml"),
				filepath.Join("deploy", "k3s", "voice-service.yaml"),
			}
			if err := kubectlApplyManifests(files, verbose, logger.Stdout(), logger.Stderr()); err != nil {
				return err
			}
			_ = rolloutWait("deployment/fluxibri-orchestrator", 120*time.Second, logger.Stdout(), logger.Stderr())
		}
		return nil
	default:
		return fmt.Errorf("unknown mode: %s (use docker|k3s)", mode)
	}
}

// runDockerCommand consolidates docker command execution error handling (DRY pattern)
// Returns error if command fails, sends to errChan for async goroutines
func runDockerCommand(service string, cmd *exec.Cmd, operation string, errChan chan<- error) error {
	if err := cmd.Run(); err != nil {
		errChan <- fmt.Errorf("%s %s: %w", operation, service, err)
		return err
	}
	return nil
}

// flushRedisBeforeSeed clears all stale jobs and state from Redis before seeding new data.
// This prevents old jobs from being re-processed during cascade escalation.
// Non-fatal: if Redis is not ready, we continue anyway (seeding will add new data on top of old).
func flushRedisBeforeSeed(_ string, verbose bool, logger *workspace.OperationLogger) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Use docker exec for simplicity (avoids Redis client dependency)
	cmd := exec.CommandContext(ctx, "docker", "exec", "compose-redis-1", "redis-cli", "FLUSHALL")
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Non-fatal: log and continue
		if verbose {
			logger.Printf("[up] Redis FLUSHALL output: %s (err: %v)\n", string(output), err)
		}
		return fmt.Errorf("redis flush: %w", err)
	}
	if verbose {
		logger.Println("[up] ✅ Redis flushed (stale jobs cleared)")
	}
	return nil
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
			platforms = normalizeStackPlatforms(platforms)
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
	cmd.Flags().StringVar(&platforms, "platform", hostStackPlatform(), "build platforms, comma-separated (host platform is always included)")
	return cmd
}
