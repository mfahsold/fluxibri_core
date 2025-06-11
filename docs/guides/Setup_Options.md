---
title: Setup Options
summary: Choose between prebuilt images or building from source.
updated: 2025-06-11
---

# Setup Options

Fluxibri can run directly from prebuilt container images or you can build every component yourself. Pick the path that matches your needs.

## 1. Using prebuilt images

If your registry already contains the images, you only have to start the services.

```bash
# set registry host and tag if they differ from the defaults
export REGISTRY_HOST=localhost
export REGISTRY_PORT=5000
export REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
export TAG=dev

docker compose -f fluxibri/infra/compose.yml up -d
```

This method skips any local builds and downloads the images from the registry. Ensure the environment variables point to the correct registry.

## 2. Building from source

When no images exist yet or you want custom modifications, build everything locally. The standard workflow is:

```bash
poetry install
poetry run build-proto
REGISTRY_HOST=localhost
REGISTRY_PORT=5000 docker compose -f docker-compose.registry.yml up -d
# if the command fails because port 5000 is already used,
# stop the previous registry container with `docker stop flux-registry`
# or set `REGISTRY_PORT` to an unused port before starting the service
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
ko build ./cmd/orchestrator
ko build --bare --platform=linux/amd64,linux/arm64 ./cmd/...
go run ./cmd/fluxibri dev-up
```

The guide [CLI Quickstart](CLI_Quickstart.md) covers each step in more detail. When `ko` is missing the `--bare` flag, upgrade as described in [Go and ko Setup](Go_Ko_Setup.md).

## 3. Build without a registry container

For short-lived tests you can skip the registry service entirely. `ko` accepts
`ko.local` as a pseudo repository and keeps images inside your Docker daemon:

```bash
export KO_DOCKER_REPO=ko.local
ko build --bare ./cmd/...
docker compose -f deploy/compose/docker-compose.yml up -d
```

The `--bare` flag requires a recent `ko` release; see
[Go and ko Setup](Go_Ko_Setup.md) if your binary is outdated.

Both flows rely on Redis. Install it with `sudo apt install redis-server` or set `REDIS_SERVER_BIN` to your local binary.
