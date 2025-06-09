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
REGISTRY_HOST=localhost
REGISTRY_PORT=5000
TAG=dev

docker buildx bake \
  --set '*.platform=linux/amd64,linux/arm64' \
  --set '*.tags=${REGISTRY_HOST}:${REGISTRY_PORT}/fluxibri-${target}:${TAG}' --push
```

Buildx **0.11** or newer is required so `${target}` works inside the `--set`
expression.

The helper script `scripts/build_everything.sh` wraps registry start, builder setup
and the above command in one go.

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

