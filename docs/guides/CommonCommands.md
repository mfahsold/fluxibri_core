---
title: Common Commands
summary: Frequently used commands for building and running Fluxibri.
updated: 2025-06-07
---

# Common Commands

This short reference lists typical commands you need during development.
For details on each topic follow the links throughout the documentation.

## Build Images

Use Buildx to build all containers for multiple platforms and push them to the local registry:

```bash
REGISTRY_PORT=5000
REGISTRY=localhost:${REGISTRY_PORT}
TAG=dev

docker buildx bake \
  --set '*.platform=linux/amd64,linux/arm64' \
  --push
```

Buildx **0.11** or newer is required so `${target}` works inside the `--set`
expression.

The helper script `scripts/build_everything.sh` wraps registry start, builder setup
and the above command in one go. The builder is recreated for each run so unreachable
nodes are dropped automatically with a warning.
When the local registry port is already occupied, the script assumes an existing
registry and skips starting a new one. Override `REGISTRY_PORT` or use `-r` to
skip the check entirely.

## Standard Build & Deploy

The typical workflow builds the local images, starts all services and later cleans
up unused containers. `REGISTRY` should include host and port, `TAG` selects the
image tag.

```bash
TAG=dev docker buildx bake --set *.platform=linux/amd64 --load
TAG=dev docker compose --profile dev -f fluxibri/infra/compose.yml up -d
poetry run fluxibri cleanup --force --prune-volumes
```

## Start Development Stack

```bash
poetry run fluxibri dev-up
```

All core services will be started in Docker using `fluxibri/infra/compose.yml`.

## Clean Up Containers

Remove stopped containers and dangling images:

```bash
poetry run fluxibri cleanup --force
```

Add `--prune-volumes` to delete orphaned volumes.

