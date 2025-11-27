---
title: "Configuration Management Guide"
summary: How to properly reload environment variables in Fluxibri stack
updated: 2025-10-30
---

## Overview

Fluxibri uses a **hierarchical configuration system** powered by Viper. Understanding the precedence order and reload workflow is critical for proper operation.

## Configuration Hierarchy (Highest to Lowest Priority)

1. **Process environment variables** (e.g., `export OLLAMA_MODEL=...`)
2. **`.env.local`** (developer-specific overrides, gitignored)
3. **`config.toml`** (optional structured config)
4. **`.env`** (repository defaults, tracked in git)
5. **Code defaults** (`viper.SetDefault()` in `pkg/config/config.go`)

## Quick Reference: Configuration Reload Workflow

### ✅ CORRECT: Using the Reload Script

```bash
# 1. Edit configuration (choose ONE)
vim .env         # For global/team defaults (tracked in git)
vim .env.local   # For machine-specific overrides (gitignored)

# 2. Reload services (SINGLE COMMAND)
./scripts/reload_config.sh

# Or reload specific services only:
./scripts/reload_config.sh orchestrator api_server

# 3. Verify configuration loaded
docker inspect fluxibri-orchestrator-1 \
  --format='{{range .Config.Env}}{{println .}}{{end}}' | \
  grep OLLAMA_CODING_MODEL

# Expected output:
# OLLAMA_CODING_MODEL=qwen2.5-coder-cline
```

### ❌ WRONG: Common Mistakes

```bash
# ❌ DON'T: restart without --force-recreate
docker compose restart orchestrator
# Problem: Container keeps OLD environment variables from creation time

# ❌ DON'T: Check env vars with docker exec
docker exec fluxibri-orchestrator-1 env | grep OLLAMA
# Problem: Shell environment doesn't show all Config.Env variables

# ❌ DON'T: Hardcode values in docker-compose.yml
environment:
  OLLAMA_CODING_MODEL: "qwen2.5-coder:7b"  # Violates DRY principle!
# Problem: Creates duplicate sources of truth, .env changes ignored
```

## Why `--force-recreate` is Required

Docker Compose does **NOT** detect changes to `env_file` content. Environment variables are baked into the container config at creation time. The `reload_config.sh` script uses `--force-recreate` to:

1. Stop the old container
2. Create a NEW container with updated env vars from `.env` and `.env.local`
3. Start the new container

**Without `--force-recreate`**, your changes to `.env` or `.env.local` will NOT be loaded!

## Configuration Examples

### Example 1: Change Ollama Model

```bash
# Edit .env.local (machine-specific override)
echo 'OLLAMA_CODING_MODEL=qwen2.5-coder-cline  # 128k context for Cline' >> .env.local
echo 'OLLAMA_CODING_TIMEOUT=300s  # 5 minutes for large prompts' >> .env.local

# Reload orchestrator and API server
./scripts/reload_config.sh orchestrator api_server

# Verify (should show qwen2.5-coder-cline)
docker inspect fluxibri-orchestrator-1 \
  --format='{{range .Config.Env}}{{println .}}{{end}}' | \
  grep OLLAMA_CODING
```

### Example 2: Enable Web Research

```bash
# Edit .env (global default for all developers)
vim .env
# Add:
# WEB_RESEARCH_ENABLED=1
# SEARXNG_ENDPOINT=https://searx.be/search

# Reload all services
./scripts/reload_config.sh

# Test
./fluxibri ask "What is the latest news about AI?"
```

### Example 3: Configure Custom Backend

```bash
# Edit .env.local (your custom backend setup)
cat >> .env.local <<EOF
OLLAMA_URL=http://my-ollama-server:11434
OLLAMA_CODING_MODEL=custom-model:latest
OLLAMA_CODING_TIMEOUT=600s
EOF

# Reload
./scripts/reload_config.sh orchestrator

# Verify
docker logs fluxibri-orchestrator-1 | grep "Ollama client initialized"
# Should show: url=http://ollama:11434 (container override)
# Note: Docker Compose overrides OLLAMA_URL to use service name "ollama"
```

## Troubleshooting

### Problem: Changes to `.env` Not Taking Effect

**Diagnosis**:

```bash
# Check what container actually has
docker inspect fluxibri-orchestrator-1 \
  --format='{{range .Config.Env}}{{println .}}{{end}}' | \
  grep YOUR_VAR

# Check what .env has
grep YOUR_VAR .env .env.local
```

**Solution**:

```bash
# Force recreate to reload env vars
./scripts/reload_config.sh
```

### Problem: `.env.local` Overriding `.env` Unexpectedly

**Diagnosis**:

```bash
# Show all definitions of a variable
grep -r "^OLLAMA_CODING_MODEL=" .env .env.local

# Check precedence (highest wins)
# Output: .env.local value > .env value
```

**Solution**:

```bash
# Remove override from .env.local to use .env default
sed -i '/^OLLAMA_CODING_MODEL=/d' .env.local

# Or update .env.local to desired value
vim .env.local

# Reload
./scripts/reload_config.sh
```

### Problem: Docker Compose Says "Variable Not Set"

**Symptom**:

```text
WARN[0000] The "REGISTRY" variable is not set. Defaulting to a blank string.
```

**Solution**:

```bash
# Regenerate .env.compose (used by docker-compose for image tags)
./scripts/quickstart.sh --prepare-only

# Verify
cat deploy/compose/.env.compose
# Should have: REGISTRY=localhost:5000, TAG=latest, FLUXIBRI_BACKEND=ollama
```

## Best Practices

1. **Use `.env` for team defaults** (tracked in git, safe for all developers)
2. **Use `.env.local` for local overrides** (gitignored, machine-specific settings)
3. **Always use `./scripts/reload_config.sh`** after editing config files
4. **Verify with `docker inspect`**, not `docker exec env`
5. **Never hardcode** values in `docker-compose.yml` that should come from `.env`
6. **Document changes** in `.env.example` for other developers

## Advanced: Manual Reload (Script Not Available)

If `./scripts/reload_config.sh` is unavailable:

```bash
# Load .env.compose for REGISTRY/TAG
export $(grep -v '^#' deploy/compose/.env.compose | xargs)

# Force recreate specific services
docker compose -f deploy/compose/docker-compose.yml \
  up -d --force-recreate --no-deps \
  orchestrator api_server

# Wait for initialization
sleep 10

# Verify
docker logs fluxibri-orchestrator-1 --tail=20
```

## See Also

- [Config Pattern Comparison](../technical/guides/Config_Pattern_Comparison.md) - Viper vs. os.Getenv() examples
- [Docker Service Networking](../how-to/deploy/Docker_Service_Networking.md) - Container-specific env var overrides
- [AGENTS.md](../../AGENTS.md) - AI assistant guidelines for configuration management
