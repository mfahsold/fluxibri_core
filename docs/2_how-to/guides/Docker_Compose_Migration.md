---
title: "Docker Compose Migration Guide"
updated: 2026-01-09
---

# Docker Compose Migration Guide

# # Overview

**Phase 2B** consolidates all Docker Compose files into the canonical
stack location `deploy/compose/docker-compose.yml`. Root-level entry
points (`docker-compose.yml`, `docker-compose.minimal-llmd.yml`) now
forward to these canonical definitions via Compose `include`, keeping a
single source of truth while preserving familiar entry points.

# # What Changed

# ## Removed Files (Root Directory)

The following root-level files are **deprecated** and have been removed:

-   `docker-compose.yml` → Replaced by
    `deploy/compose/docker-compose.yml` (profile: `single`)
-   `docker-compose.redis.yml` → Redundant, Redis included in main
    profiles
-   `docker-compose.logging.yml` → Integrated as **`logging` profile**
-   `docker-compose.monitoring.yml` → Integrated as **`monitoring`
    profile**
-   `docker-compose.registry.yml` → Integrated as **`registry` profile**
-   `compose.debug.yaml` → Legacy debug service removed

# ## New Profile-Based Architecture

All services now live in `deploy/compose/docker-compose.yml` and use
**Compose profiles** for selective activation:

``` bash
# Core application profiles (existing)
--profile controller    # Orchestrator, API server, Redis, llama_server
--profile single        # Full stack: controller + workers
--profile workers       # Worker services (small, micro, big)
--profile demo          # Demo model server
--profile go            # Experimental Go services

# New observability profiles (Phase 2B)
--profile monitoring    # Prometheus + Grafana
--profile logging       # Loki + Promtail
--profile registry      # Local container registry
```

# # Migration Instructions

# ## Before (Root-Level Files)

``` bash
# Old: Multiple compose files in root
docker-compose -f docker-compose.yml up -d
docker-compose -f docker-compose.monitoring.yml up -d
docker-compose -f docker-compose.logging.yml up -d
docker-compose -f docker-compose.registry.yml up -d
```

# ## After (Canonical Stack with Profiles)

``` bash
# New: Single compose file with profiles
cd deploy/compose

# Start full stack with monitoring
docker compose --profile single --profile monitoring up -d

# Start only monitoring stack
docker compose --profile monitoring up -d

# Start logging stack
docker compose --profile logging up -d

# Start local registry
docker compose --profile registry up -d

# Combine multiple profiles
docker compose \
  --profile single \
  --profile monitoring \
  --profile logging \
  up -d
```

# # Profile Reference

# ## Core Profiles (Existing)

  ------------------------------------------------------------------------
  Profile                Services                 Use Case
  ---------------------- ------------------------ ------------------------
  `controller`           orchestrator,            Orchestration layer only
                         api_server, redis,       
                         llama_server             

  `single`               All core services +      Complete development
                         workers                  stack

  `workers`              worker_small,            Worker services only
                         worker_micro, worker_big 

  `demo`                 model-server             Demo inference server

  `go`                   Go implementations       Alternative Go-based
                         (experimental)           workers
  ------------------------------------------------------------------------

# ## Observability Profiles (Phase 2B)

  -----------------------------------------------------------------------
  Profile           Services            Ports         Use Case
  ----------------- ------------------- ------------- -------------------
  `monitoring`      prometheus, grafana 9090, 3000    Metrics collection
                                                      and visualization

  `logging`         loki, promtail      3100          Log aggregation and
                                                      querying

  `registry`        registry:2          5000          Local container
                                                      image registry
  -----------------------------------------------------------------------

# # Configuration

# ## Environment Variables

The canonical compose file respects the following environment variables:

``` bash
# Observability ports (with defaults)
PROMETHEUS_PORT=9090        # Prometheus web UI
GRAFANA_PORT=3000          # Grafana dashboard
GRAFANA_ADMIN_PASSWORD=admin  # Grafana admin password
LOKI_PORT=3100             # Loki API endpoint
REGISTRY_PORT=5000         # Local registry

# Core application (existing)
ORCHESTRATOR_GRPC_PORT=9000
REDIS_URL=redis://redis:6379/0
LLAMA_SERVER_HOST_PORT=8081
MODEL_CACHE=./models
```

# ## Persistent Volumes

New volumes added in Phase 2B:

-   `prometheus_data` - Prometheus TSDB storage (30-day retention)
-   `grafana_data` - Grafana dashboards and configuration
-   `loki_data` - Loki log storage
-   `registry_data` - Local container registry images

# # Usage Examples

# ## Development with Full Observability

``` bash
cd deploy/compose

# Start everything: app + monitoring + logging
export COMPOSE_PROFILES=single,monitoring,logging
docker compose up -d

# View logs
docker compose logs -f orchestrator
docker compose logs -f prometheus

# Check status
docker compose ps

# Access services
# - App API: http://localhost:8100
# - Orchestrator gRPC: localhost:9000
# - Prometheus: http://localhost:9090
# - Grafana: http://localhost:3000 (admin/admin)
# - Loki: http://localhost:3100
```

# ## Minimal Stack (No Observability)

``` bash
cd deploy/compose

# Start only core application services
docker compose --profile single up -d
```

# ## Local Registry for Image Builds

``` bash
cd deploy/compose

# Start local registry
docker compose --profile registry up -d

# Build and push images
export REGISTRY=localhost:5000
docker buildx bake --set "*.platform=linux/amd64" --push

# Use images from local registry
docker compose --profile single up -d
```

# ## Troubleshooting

# ### Port Conflicts

If default ports are occupied, override them:

``` bash
export PROMETHEUS_PORT=9091
export GRAFANA_PORT=3001
export LOKI_PORT=3101
export REGISTRY_PORT=5001

docker compose --profile monitoring up -d
```

# ### Profile Not Starting

List active profiles and services:

``` bash
docker compose config --profiles
docker compose config --services
```

Explicitly set profiles:

``` bash
export COMPOSE_PROFILES=single,monitoring,logging
docker compose up -d
```

# ### Data Persistence

Volumes persist data across restarts. To reset:

``` bash
# Stop services
docker compose down

# Remove volumes (WARNING: deletes data)
docker compose down --volumes

# Or remove specific volumes
docker volume rm deploy_prometheus_data
docker volume rm deploy_grafana_data
docker volume rm deploy_loki_data
docker volume rm deploy_registry_data
```

# # Automated Tools

# ## Using `fluxibri` CLI

The `fluxibri` CLI automatically uses the canonical compose file:

``` bash
# Start full stack (uses deploy/compose/docker-compose.yml)
./fluxibri up

# With verbose output
./fluxibri up -v

# Check service status
./fluxibri status

# Stop services
./fluxibri cleanup
```

To enable monitoring/logging with `fluxibri`, set profiles before
running:

``` bash
export COMPOSE_PROFILES=single,monitoring,logging
./fluxibri up
```

# ## Using Quickstart Script

The quickstart script respects `COMPOSE_PROFILES`:

``` bash
export COMPOSE_PROFILES=single,monitoring
./scripts/quickstart.sh
```

# # Migration Checklist

-   [x] Understand profile-based architecture
-   [ ] Update any custom scripts referencing root-level compose files
-   [ ] Replace `docker-compose` (command) with `docker compose`
    (plugin)
-   [ ] Change working directory to `deploy/compose/`
-   [ ] Use `--profile` flags instead of `-f` multiple files
-   [ ] Update CI/CD pipelines to use canonical compose location
-   [ ] Set `COMPOSE_PROFILES` environment variable for repeated runs
-   [ ] Review environment variables (ports, passwords, paths)
-   [ ] Test observability stack with your application

# # Related Documentation

-   [Local Container Registry Guide](LocalContainerRegistry.md)
-   [Common Commands Reference](CommonCommands.md)
-   [Deployment Setup Overview](../concepts/DeploymentSetup.md)
-   [Troubleshooting Guide](Troubleshooting.md)
-   [Environment Variables
    Reference](../../3_reference/Environment_Variables_Complete.md)

# # Support

If you encounter issues after migration:

1.  Check [Troubleshooting Guide](Troubleshooting.md)
2.  Review [Common Commands](CommonCommands.md)
3.  Inspect active profiles: `docker compose config --profiles`
4.  Check service logs: `docker compose logs <service-name>`
5.  Open an issue with your compose command and error output

# # Summary

**Phase 2B** consolidates Docker Compose configuration into a single,
profile-based stack. This:

-   ✅ Reduces root directory clutter (6 files removed)
-   ✅ Simplifies deployment workflows (one canonical location)
-   ✅ Enables flexible service combinations via profiles
-   ✅ Maintains backward compatibility through environment variables
-   ✅ Improves documentation discoverability

All services now live in `deploy/compose/docker-compose.yml` with clear,
documented profiles.
