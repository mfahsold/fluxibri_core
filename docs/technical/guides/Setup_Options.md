---
title: Setup Options
summary: Decide between prebuilt images and local builds.
updated: 2025-06-13
---

*A humble hummingbird ushers us in.*

# Setup Options

Fluxibri can run directly from prebuilt container images or you can build every
component yourself. Pick the path that matches your needs. The full command
sequence lives in [Dev Up Workflow](Dev_Up_Workflow.md), which is the single
source of truth for building and starting the stack.

## 1. Using prebuilt images

If your registry already contains the images, you only have to start the services.

```bash
# set registry host and tag if they differ from the defaults
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
export REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
export TAG=dev

docker compose -f deploy/compose/docker-compose.yml up -d
```

This method skips any local builds and downloads the images from the registry. Ensure the environment variables point to the correct registry.

## 2. Building from source

When no images exist yet or you want custom modifications, build everything locally.
This step only creates the container images. Start the services afterwards.

### Build

```bash
REGISTRY_HOST=127.0.0.1
REGISTRY_PORT=5000 docker compose -f docker-compose.registry.yml up -d
# All services are implemented in Go. Python is no longer required.
# if the command fails because port 5000 is already used,
# stop the previous registry container with `docker stop flux-registry`
# or set `REGISTRY_PORT` to an unused port before starting the service
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# Include the repository path; otherwise `ko` cannot publish.
export KOCACHE=$HOME/.cache/ko
ko build ./cmd/worker_small
ko build ./cmd/retriever
ko build ./cmd/orchestrator
ko build ./cmd/worker_big
ko build ./cmd/context_builder
ko build ./cmd/energy_manager
```

### Run

Start the services after the images exist:

```bash
fluxibri devstack
```

This Go command replaces the former `scripts/dev_stack.sh` helper and keeps the environment consistent.
Run `fluxibri up` next time to start the stack without rebuilding.

See [Everything Running](EverythingRunning.md) for a combined example
that builds all images and runs the stack with Docker Compose.

The [Quickstart section](../../README.md#quickstart) covers each step in more detail. When `ko` is missing the `--bare` flag, upgrade as described in [Go and ko Setup](Go_Ko_Setup.md).

## 3. Build without a registry container

For short-lived tests you can skip the registry service entirely. `ko` accepts
`ko.local` as a pseudo repository and keeps images inside your Docker daemon:

```bash
export KO_DOCKER_REPO=ko.local
ko build --bare \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
docker compose -f deploy/compose/docker-compose.yml up -d
```

The `--bare` flag requires a recent `ko` release; see
[Go and ko Setup](Go_Ko_Setup.md) if your binary is outdated.

Both flows rely on Redis. Docker Compose already runs the `redis/redis-stack-server` container. Installing the package with `sudo apt install redis-stack-server` is optional when you want a stand-alone service.
