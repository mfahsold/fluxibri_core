---
title: "Quickstart Workflow Guide"
summary: DRY workflow for building and launching Fluxibri stack
updated: 2025-10-20
---

# Quickstart Workflow Guide

## Simple Workflow (Recommended)

**Goal:** User edits `.env`, runs quickstart, launches stack - everything works.

### 1. Configure Your Environment

Edit `.env` to set your desired image tag:

```bash
# .env (repository root)
REGISTRY=localhost:5000
TAG=local  # or TAG=auto for git hash
```

**Options for TAG:**
- `TAG=local` - Use a static tag for local development (simple, fast)
- `TAG=auto` - Quickstart expands to git commit hash (reproducible)
- `TAG=v1.2.3` - Use a specific version tag (releases)

### 2. Build Everything

```bash
./scripts/bootstrap/quickstart.sh
```

**What this does:**
- Reads `TAG` from `.env` (via Viper configuration)
- If `TAG=auto`, expands it to git commit hash (e.g., `520b1fbc2`)
- Builds all services with the configured TAG
- Pushes images to `REGISTRY` (default: `localhost:5000`)

### 3. Launch the Stack

```bash
./fluxibri up --quick
```

**What this does:**
- Reads `.env` and `.env.local` (Viper configuration hierarchy)
- Creates `.env.runtime` with all resolved variables
- Calls `docker compose --env-file deploy/compose/.env.runtime up -d`
- Services start with matching TAG from step 2

## Advanced: Using Git Hash Tags

For reproducible builds tied to specific commits:

```bash
# .env
TAG=auto
```

```bash
# Quickstart automatically expands TAG=auto to git hash
export QUICKSTART_ALLOW_DIRTY=1  # Allow uncommitted changes (adds -dirty suffix)
./scripts/bootstrap/quickstart.sh
```

Result: Images tagged as `localhost:5000/fluxibri-orchestrator:520b1fbc2-dirty`

## Troubleshooting

### Problem: Services restart with "Image not found"

**Cause:** TAG mismatch between build and runtime

**Solution:**
```bash
# Check what TAG is in .env
grep "^TAG=" .env

# Verify images exist with that tag
docker images localhost:5000/fluxibri-orchestrator

# If mismatch, rebuild with correct TAG
./scripts/bootstrap/quickstart.sh
```

### Problem: Docker Compose doesn't see TAG variable

**Cause:** Docker Compose only reads `.env` from the same directory as docker-compose.yml, or via `--env-file` flag

**Solution:** The `./fluxibri up` CLI handles this automatically by creating `.env.runtime` and passing `--env-file`. Don't call `docker compose` directly.

## Architecture Notes

### Configuration Hierarchy (Viper)

1. Process environment variables (highest priority)
2. `.env.local` (gitignored, user overrides)
3. `.env` (committed, team defaults)
4. `config.toml` (optional structured config)
5. Built-in defaults in `pkg/config/config.go` (lowest priority)

### TAG Expansion Flow

```
.env (TAG=auto)
    ↓
scripts/quickstart/prepare.sh (expands to git hash)
    ↓
.env (TAG=520b1fbc2-dirty)
    ↓
docker buildx bake (builds images with :520b1fbc2-dirty)
    ↓
./fluxibri up (reads TAG from .env via Viper)
    ↓
.env.runtime (TAG=520b1fbc2-dirty)
    ↓
docker compose --env-file .env.runtime up -d
```

### Docker Compose Integration

The `./fluxibri up` command:
1. Loads `.env` and `.env.local` into Viper
2. Resolves all variables (paths, ports, TLS certs)
3. Writes `.env.runtime` with container-specific overrides
4. Calls: `docker compose --env-file deploy/compose/.env.runtime -f deploy/compose/docker-compose.yml up -d`

**Never call docker compose directly** - use `./fluxibri up` which handles:
- Environment variable resolution (Viper → .env.runtime)
- Path mapping (host → container volumes)
- Service name resolution (localhost → Docker network names)
- TLS certificate paths (/app/certs in containers)

## Summary

**DRY Principle Applied:**
- `.env` is the SINGLE SOURCE for TAG, REGISTRY, and other config
- Quickstart reads/writes `.env` (expands TAG=auto)
- `./fluxibri up` reads `.env`, generates `.env.runtime`, passes to docker compose
- No duplication, no manual env var exports needed

**User Workflow:**
```bash
# 1. Edit .env (one time)
echo "TAG=local" >> .env

# 2. Build (after code changes)
./scripts/bootstrap/quickstart.sh

# 3. Launch (any time)
./fluxibri up --quick

# 4. Test
./fluxibri ask "hello world"
```

Done! 🎉
