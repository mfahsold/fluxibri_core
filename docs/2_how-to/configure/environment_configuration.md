---
title: "Environment Configuration Guide"
summary: Complete guide to Fluxibri environment configuration using Viper and .env files
updated: 2025-11-26
---

# Environment Configuration Guide

## Overview

Fluxibri uses **Viper** for centralized configuration management with a strict hierarchy of configuration sources. This guide covers how to properly configure environment variables, manage .env files, and follow best practices.

---

## Core Principles

### 1. Always Use Viper (MANDATORY)

**Never use `os.Getenv()` for application configuration**. Use Viper exclusively for type-safe, hierarchical config access.

```go
// ✅ CORRECT
import "github.com/spf13/viper"

func main() {
    config.LoadAll()  // Initialize once at startup
    timeout := viper.GetInt("TIMEOUT")
    endpoint := viper.GetString("API_ENDPOINT")
}

// ❌ WRONG
import "os"

func main() {
    timeout := os.Getenv("TIMEOUT")  // NO! Use Viper instead
}
```

**Exception**: Only use `os.Getenv()` for system variables like `HOME`, `PATH`, `USER`.

---

## Configuration Hierarchy

Viper loads configuration in this order (lowest to highest priority):

1. **Built-in defaults** - `viper.SetDefault()` in `pkg/config/config.go`
2. **`.env`** - Repository root (production defaults, tracked in Git)
3. **`.env.local`** - Repository root (developer overrides, gitignored)
4. **Process env vars** - Runtime environment (CI/CD, Docker)
5. **`config.toml`** - Optional structured config
6. **`viper.AutomaticEnv()`** - Final pass for ENV vars

**Higher priority sources override lower ones.**

---

## File Structure

### .env Files (Single Source of Truth)

Use **EXACTLY 2 .env files** (+ 1 template):

```
/
├── .env              # Production defaults (tracked in Git)
├── .env.local        # Local overrides ONLY (gitignored)
└── .env.example      # Template for onboarding (tracked in Git)
```

#### .env (Production Defaults)
- Contains sensible defaults for all deployments
- Tracked in Git for team consistency
- Should work out-of-the-box for most developers
- Example:
  ```bash
  # API Configuration
  API_PORT=8100
  ORCHESTRATOR_ADDR=localhost:9000

  # Model Configuration
  LLMD_MICRO_MODEL=qwen2.5:0.5b
  LLMD_SMALL_MODEL=qwen2.5:7b
  LLMD_BIG_MODEL=qwen2.5:14b
  ```

#### .env.local (Local Overrides)
- Gitignored (never commit!)
- Machine-specific settings (GPU configs, local paths, API keys)
- Overrides `.env` values
- Example:
  ```bash
  # Local GPU configuration
  LLMD_BIG_MODEL=llama-3.1-70b-instruct  # Override for powerful GPU

  # Local development
  API_PORT=8888  # Use different port locally

  # Secrets (NEVER commit these!)
  OPENAI_API_KEY=sk-xxx...
  HF_TOKEN=hf_xxx...
  ```

#### .env.example (Template)
- Tracked in Git
- Documents all available variables with comments
- No secrets or sensitive data
- Copy to `.env.local` for customization

---

## Initialization

### In Go Code

Call `config.LoadAll()` **once** at program start in `main()`:

```go
import "github.com/mfahsold/fluxibri_core/pkg/config"

func main() {
    // Load all configuration (MUST be first)
    if err := config.LoadAll(); err != nil {
        log.Fatalf("Failed to load config: %v", err)
    }

    // Now access config safely
    port := viper.GetInt("API_PORT")
    endpoint := viper.GetString("ORCHESTRATOR_ADDR")
}
```

### Access Patterns

Use type-safe Viper methods:

```go
// Basic access
stringVal := viper.GetString("KEY")
intVal := viper.GetInt("KEY")
boolVal := viper.GetBool("KEY")
durationVal := viper.GetDuration("KEY")

// With fallbacks
val := config.GetStringWithFallback("KEY", "default_value")

// Required config (panics if missing)
val := config.MustGetString("REQUIRED_KEY")
```

---

## Configuration Reload Workflow

### After Editing .env or .env.local

```bash
# 1. Edit configuration
vim .env.local  # or .env for global defaults

# 2. Reload services (SINGLE COMMAND)
./scripts/reload_config.sh [service...]
# Defaults to: orchestrator api_server retriever

# 3. Verify configuration loaded
docker inspect fluxibri-orchestrator-1 \
  --format='{{range .Config.Env}}{{println .}}{{end}}' | grep YOUR_VAR
```

**CRITICAL**: `--force-recreate` is REQUIRED because docker-compose does NOT detect `env_file` changes! The reload script handles this automatically.

---

## Common Pitfalls

### ❌ DON'T

1. **NEVER** use `docker compose restart` after `.env` changes
   - Containers keep old environment variables
   - Use `./scripts/reload_config.sh` or `--force-recreate`

2. **NEVER** use `docker exec <container> env | grep VAR`
   - Shell env doesn't show all `Config.Env` vars
   - Use `docker inspect <container> --format='{{range .Config.Env}}...'`

3. **NEVER** hardcode values in docker-compose.yml that should come from `.env`
   - Violates DRY principle
   - Makes config management fragile

4. **NEVER** create duplicate `.env` files in subdirectories
   - Single source of truth: root `.env` and `.env.local` ONLY

5. **NEVER** use shell variable substitution in docker-compose.yml `environment:`
   - Example: `${VAR:-default}` - This is anti-pattern
   - Use `.env` for defaults instead

### ✅ DO

1. **ALWAYS** use `docker inspect` to verify env vars
   ```bash
   docker inspect <container> \
     --format='{{range .Config.Env}}{{println .}}{{end}}' | grep VAR
   ```

2. **ALWAYS** use `./scripts/reload_config.sh` after editing `.env`
   - Handles `--force-recreate` automatically
   - Restarts only affected services

3. **ALWAYS** use Viper for config access in Go code
   ```go
   viper.GetString("KEY")  // ✅ Type-safe
   os.Getenv("KEY")        // ❌ Error-prone
   ```

4. **ALWAYS** document new config variables in `.env.example`

---

## Docker Compose Integration

### Correct Pattern

Use `env_file` directive with service defaults anchor:

```yaml
x-service-defaults: &fluxibri-service
  env_file:
    - ../../.env        # Production defaults
    - ../../.env.local  # Local overrides (optional)

services:
  orchestrator:
    <<: *fluxibri-service
    environment:
      # ONLY put container-specific overrides here
      # Docker Compose env_file: directive loads ALL variables automatically
      # NO need to duplicate timeout/config values here!
      REDIS_URL: "redis://redis:6379/0"  # Override for container networking
```

### Precedence in Docker Compose

Docker Compose environment resolution (highest to lowest priority):

1. `environment:` section in docker-compose.yml
2. `env_file:` directive (last file wins)
3. Shell environment variables
4. Dockerfile `ENV` directives

**Use Case**: Override `.env` defaults for container-specific networking:
- **Host context** (CLI): `REDIS_URL=redis://localhost:6379/0` (in `.env`)
- **Container context**: `REDIS_URL=redis://redis:6379/0` (in `environment:`)

---

## Configuration Change Decision Tree

```
┌─ Need to configure something? ────────────────────────────────────┐
│                                                                    │
├─ Adding NEW feature flag/setting?                                 │
│  1. Add default: pkg/config/config.go (viper.SetDefault)          │
│  2. Document: .env.example (commented example)                    │
│  3. Use in code: viper.GetBool("FEATURE_FLAG")                    │
│  4. Rebuild: ./scripts/quickstart.sh                              │
│                                                                    │
├─ Machine-specific override (GPU, timeouts, local paths)?          │
│  1. Edit: .env.local (gitignored)                                 │
│  2. Example: .env.local.example (for other developers)            │
│  3. Rebuild: ./scripts/quickstart.sh                              │
│                                                                    │
├─ Container networking override (service addresses)?               │
│  1. Edit: deploy/compose/docker-compose.yml (environment: section)│
│  2. Pattern: Use Docker service names (redis:6379, not localhost) │
│  3. Document: Add comment why override needed                     │
│  4. Rebuild: ./scripts/quickstart.sh                              │
│                                                                    │
├─ Production secret (API key, password, token)?                    │
│  1. Set: Environment variable in deployment (CI/CD, K8s secret)   │
│  2. Fallback: .env.local for local dev ONLY                       │
│  3. NEVER: .env (tracked in git - security risk!)                 │
│                                                                    │
├─ Changing DEFAULT for all developers?                             │
│  1. Edit: .env (tracked, public defaults)                         │
│  2. Update: .env.example (keep in sync)                           │
│  3. Commit: Both files together                                   │
│  4. Document: CHANGELOG.md with rationale                         │
│  5. Rebuild: ./scripts/quickstart.sh                              │
│                                                                    │
└─ When in doubt: Use .env.local (safe, gitignored, won't break CI)│
   Then run ./scripts/quickstart.sh to rebuild affected components │
```

---

## Testing

### In Tests

Use `viper.Reset()` and `t.Setenv()` for isolation:

```go
func TestMyFunction(t *testing.T) {
    // Reset Viper state for clean test
    viper.Reset()

    // Set test-specific env vars
    t.Setenv("API_PORT", "9999")
    t.Setenv("DEBUG", "true")

    // Load config
    config.LoadAll()

    // Test your code
    assert.Equal(t, 9999, viper.GetInt("API_PORT"))
}
```

**NEVER** use `NO_DOTENV` workaround. Use `viper.Reset()` instead.

---

## Validation

### Verify Config Files Exist

```bash
# Should show EXACTLY 3 files (.env, .env.local, .env.example)
find . -name ".env*" -type f ! -path "./node_modules/*" | wc -l
```

### Verify Container Has Config

```bash
# Check specific variable
docker inspect <container> \
  --format='{{range .Config.Env}}{{println .}}{{end}}' | grep YOUR_VAR

# Expected output: YOUR_VAR=value
```

---

## Troubleshooting

### Config Changes Not Applied

**Symptom**: Changed `.env` or `.env.local`, but services use old values

**Solution**:
```bash
# Force rebuild and recreate
./scripts/quickstart.sh --force-build
./scripts/reload_config.sh
```

### Viper Ignores Environment Variables

**Symptom**: Viper doesn't pick up specific ENV vars

**Solution**: Add explicit `BindEnv()` in `pkg/config/config.go`:
```go
func LoadAll() error {
    viper.AutomaticEnv()

    // Explicitly bind critical variables
    viper.BindEnv("REDIS_URL")
    viper.BindEnv("ORCHESTRATOR_ADDR")
    viper.BindEnv("API_PORT")

    // ... rest of config loading
}
```

### Config Inconsistencies Between Host and Container

**Symptom**: CLI works, but containers can't connect to services

**Cause**: Using `localhost` instead of Docker service names

**Solution**: Override networking in docker-compose.yml:
```yaml
services:
  api_server:
    environment:
      ORCHESTRATOR_ADDR: "orchestrator:9000"  # Container name, not localhost
      REDIS_URL: "redis://redis:6379/0"       # Service name
```

---

## Reference

- **Config package**: `pkg/config/config.go`
- **Pattern comparison**: `docs/technical/guides/Config_Pattern_Comparison.md`
- **Build config**: `docs/3_reference/config/build_configuration.md`
- **Docker networking**: `docs/2_how-to/configure/docker_networking.md`

---

## Feedback

Was this page helpful? [Yes](https://github.com/mfahsold/fluxibri_core/issues/new?title=Docs:%20Environment%20Configuration%20-%20Helpful) / [No](https://github.com/mfahsold/fluxibri_core/issues/new?title=Docs:%20Environment%20Configuration%20-%20Not%20Helpful)

Found an error? [Open an issue](https://github.com/mfahsold/fluxibri_core/issues/new?title=Docs:%20Environment%20Configuration%20-%20Error)
