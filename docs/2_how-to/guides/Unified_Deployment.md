---
title: "Unified Deployment System"
updated: 2026-01-09
---

# Unified Deployment System

# # Overview

Fluxibri's deployment logic has been consolidated into a single unified
module (`scripts/quickstart/deploy.sh`) that eliminates duplication
between quickstart, manual deployment, and TUI workflows.

# # Design Principles

# ## DRY (Don't Repeat Yourself)

-   **Single source of truth** for TAG resolution (git hash)
-   **Reusable verification functions** for registry and container
    checks
-   **Shared error handling** and logging patterns
-   **Centralized compose orchestration** logic

# ## KISS (Keep It Simple, Stupid)

-   **Clear separation of concerns**: build vs deploy vs verify
-   **Simple CLI interface** with three commands: `stack`, `service`,
    `verify`
-   **Minimal dependencies**: bash, docker, curl, jq
-   **No hidden state**: TAG always from git or env, never persisted

# # Architecture

    scripts/
    ├── quickstart/
    │   ├── deploy.sh          ← Unified deployment module (NEW)
    │   ├── build.sh           ← Build phase (uses deploy.sh for verification)
    │   └── common.sh          ← Shared utilities
    ├── deploy_service.sh      ← Backward-compatible wrapper
    └── bootstrap/quickstart.sh ← Main orchestrator (uses deploy.sh)

    cmd/fluxibri/
    └── tui_quickup.go         ← TUI (uses deploy.sh via shell)

# # Service Discovery Integration

-   Redis-backed registry (`pkg/discovery`) now publishes orchestrator
    instances with `services:orchestrator:<id>` keys and TTL-based
    pruning.
-   `cmd/orchestrator` registers on startup using
    `ORCHESTRATOR_ADVERTISE_ADDR` (defaults to
    `<ORCHESTRATOR_HOST>:<ORCHESTRATOR_GRPC_PORT>`) and refreshes TTL
    via heartbeat.
-   `cmd/api_server` resolves the orchestrator endpoint through the
    registry first; falls back to `ORCHESTRATOR_ADDR` when discovery is
    disabled or empty.
-   Configuration knobs (all Viper-backed):
    - `SERVICE_REGISTRY_ENABLED` (default `true`)
    - `SERVICE_REGISTRY_TTL` / `SERVICE_REGISTRY_TTL_SEC`
    - `SERVICE_REGISTRY_HEARTBEAT_INTERVAL`
    - `SERVICE_REGISTRY_DISCOVER_TIMEOUT`
    - `SERVICE_INSTANCE_ID` (per-process suffix) and
        `ORCHESTRATOR_ADVERTISE_ADDR`
-   Set `SERVICE_REGISTRY_ENABLED=0` to revert to direct env-based
    resolution for air-gapped or single-node setups.

# # Core Functions

# ## `deploy_get_tag()`

Single source of truth for TAG resolution: 1. Check `TAG` environment
variable (explicit override) 2. Derive from `git rev-parse --short HEAD`
3. Fallback to "unknown" (should never happen)

**Critical**: Never writes TAG to `.env.local` - this would pin the tag
and break dynamic git hash tracking.

# ## `deploy_verify_registry(service, tag)`

Verifies image exists in registry before deployment: - Queries
`http://REGISTRY/v2/fluxibri-SERVICE/tags/list` - Checks for exact tag
match - Shows available tags on failure

# ## `deploy_verify_container(service, tag)`

Verifies container is running with correct image: - Checks container is
running via `docker ps` - Verifies image tag matches expected - Shows
container logs on failure

# ## `deploy_show_info(service)`

Displays deployment success information: - Container name, image tag,
creation time - Health status (if health check configured) - Helpful
commands (logs, health check)

# # Usage

# ## Deploy Entire Stack

``` bash
# Use defaults (simple-compose.yml)
./scripts/quickstart/deploy.sh stack

# Custom compose file
./scripts/quickstart/deploy.sh stack deploy/compose/docker-compose.yml

# With environment overrides
TAG=v1.2.3 COMPOSE_UP_FLAGS="--detach --remove-orphans" \
  ./scripts/quickstart/deploy.sh stack
```

# ## Deploy Single Service

``` bash
# Deploy with cache invalidation (rebuild)
./scripts/quickstart/deploy.sh service orchestrator

# Custom compose file
./scripts/quickstart/deploy.sh service api_server deploy/compose/docker-compose.yml

# Force specific tag
TAG=187ba939 ./scripts/quickstart/deploy.sh service retriever
```

**What happens**: 1. Resolves TAG from git (or env) 2. Rebuilds image
with `--no-cache` 3. Pushes to registry 4. Verifies image in registry 5.
Pulls image to Docker daemon 6. Restarts container with
`--force-recreate` 7. Verifies container started 8. Shows success info

# ## Verify Deployment

``` bash
# Verify against current git hash
./scripts/quickstart/deploy.sh verify orchestrator

# Verify against specific tag
./scripts/quickstart/deploy.sh verify orchestrator 187ba939
```

**What happens**: 1. Checks image exists in registry 2. Checks container
is running 3. Verifies image tag matches expected 4. Shows success or
detailed error

# # Integration Points

# ## Quickstart

`scripts/bootstrap/quickstart.sh` uses the unified module for: - Stack
deployment after build phase - Service verification during preflight -
Tag consistency checks

# ## Manual Deployment

`scripts/deploy_service.sh` is now a thin wrapper:

``` bash
# !/usr/bin/env bash
exec "$script_dir/quickstart/deploy.sh" service "$@"
```

# ## TUI (fluxibri up)

`cmd/fluxibri/tui_quickup.go` invokes:

``` bash
./scripts/quickstart/deploy.sh stack deploy/compose/simple-compose.yml
```

# # Environment Variables

  --------------------------------------------------------------------------------
  Variable                  Default                         Purpose
  ------------------------- ------------------------------- ----------------------
  `TAG`                     `git hash`                      Docker image tag
                                                            (auto-detected, don't
                                                            set unless needed)

  `REGISTRY`                `localhost:5000`                Docker registry URL

  `COMPOSE_ENV`             `.env`                          Env file for docker
                                                            compose

  `COMPOSE_OVERRIDE`        `deploy/compose/override.yml`   Compose override file

  `COMPOSE_UP_FLAGS`        `--detach`                      Flags passed to
                                                            `compose up`
  --------------------------------------------------------------------------------

# # Troubleshooting

# ## "Image not found in registry"

**Cause**: Image wasn't pushed to registry, or TAG mismatch

**Solution**:

``` bash
# Check what's in registry
curl http://localhost:5000/v2/fluxibri-orchestrator/tags/list | jq

# Rebuild and push
TAG=$(git rev-parse --short HEAD) docker buildx bake orchestrator --push

# Verify
./scripts/quickstart/deploy.sh verify orchestrator
```

# ## "Container running unexpected image"

**Cause**: TAG was pinned in `.env.local`, preventing dynamic updates

**Solution**:

``` bash
# Remove TAG from .env.local
sed -i '/^TAG=/d' .env.local

# Redeploy
./scripts/quickstart/deploy.sh service orchestrator
```

# ## "Container failed to start"

**Cause**: Runtime error (config, dependencies, etc.)

**Solution**:

``` bash
# Check logs
docker logs compose-orchestrator-1 --tail 100

# Check health
docker inspect compose-orchestrator-1 | jq '.[0].State'

# Check dependencies (Redis, etc.)
docker compose -f deploy/compose/simple-compose.yml ps
```

# # Migration from Old Scripts

# ## Before (deploy_service.sh)

``` bash
# !/usr/bin/env bash
# ... 80 lines of code ...
TAG=$(git rev-parse --short HEAD)
docker buildx bake "$service" --no-cache --push
# ... duplicate verification logic ...
docker compose up -d --force-recreate "$service"
# ... duplicate info display ...
```

# ## After (deploy.sh)

``` bash
# !/usr/bin/env bash
exec "$script_dir/quickstart/deploy.sh" service "$@"
```

**Result**: 80 lines → 3 lines (96% reduction)

# # Best Practices

# ## DO ✅

-   Always use `deploy.sh` for deployments (directly or via wrappers)
-   Let TAG auto-detect from git (don't set unless releasing)
-   Use `verify` command to check deployment success
-   Check registry contents when debugging image issues

# ## DON'T ❌

-   Don't write TAG to `.env.local` (breaks dynamic tracking)
-   Don't duplicate deployment logic in other scripts
-   Don't skip verification steps (registry check, container check)
-   Don't hardcode TAG values (use env override if needed)

# # Future Enhancements

# ## Planned

-   [ ] Rollback command (deploy previous git tag)
-   [ ] Health check polling (wait for healthy state)
-   [ ] Multi-service deployment (deploy orchestrator + retriever)
-   [ ] Dry-run mode (show what would be deployed)
-   [ ] Integration with CI/CD (publish to external registry)

# ## Under Consideration

-   [ ] Blue-green deployment support
-   [ ] Canary deployment (gradual rollout)
-   [ ] Deployment history tracking
-   [ ] Automatic rollback on health check failure

# # Related Documentation

-   [`Docker_Build_Cache_Issues.md`](../troubleshooting/Docker_Build_Cache_Issues.md) -
    Understanding TAG management
-   [`Docker_Build_Cache_Root_Cause.md`](../troubleshooting/Docker_Build_Cache_Root_Cause.md) -
    Why pinning TAG breaks things
-   [`Config_Pattern_Comparison.md`](./Config_Pattern_Comparison.md) -
    Environment variable precedence
-   [`Build_Configuration.md`](./Build_Configuration.md) - Build system
    overview

# # References

-   **Issue**: Docker build cache preventing code deployment (#187ba939)
-   **Solution**: Unified deployment module with proper TAG handling
-   **Impact**: 80%+ reduction in deployment code duplication
-   **Date**: 2025-10-13
