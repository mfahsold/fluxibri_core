---
title: Deployment Overview
summary: Brief guide to the local container and package layout.
updated: 2025-06-06
---

# Deployment Overview

This draft summarizes how to start the local development environment, which containers are available and how to provide a Python installation package.

## Containerization
- Dockerfiles are located under `infra/docker/`. There are images for the orchestrator, the small worker and the new big worker.
- `deploy/compose/docker-compose.yml` shows a minimal Compose example. Each service runs in its own container and Redis is started from the official image. For multi-node setups a lightweight Kubernetes cluster via [K3s](../guides/K3s_Setup.md) is an alternative. Example manifests reside in `deploy/k3s`.
- `ko build` creates multi-architecture images. Set `KO_DOCKER_REPO` to your
  registry and cross-compile to `amd64` and `arm64` in one command. Example:

  ```bash
  export REGISTRY_HOST=localhost
  export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
  ko build --bare --platform=linux/amd64,linux/arm64 ./cmd/*
  docker compose -f fluxibri/infra/compose.yml up -d
  ```
  If port 5000 is in use, check whether a registry container is still
  running with `docker ps`. Stop it with `docker stop <id>` or choose a new
  `REGISTRY_PORT` and update `KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}`
  before building.
  -  `--bare` and multi-platform builds require `ko` v0.18+.
     Verify the version with `ko version` and install from the main branch
     when the flag is missing.
  -  All services share the `default` profile. Use `--profile <service>` to start a
     single container. Images follow the naming scheme
     `fluxibri-<component>:${TAG}`. Buildx remains a fallback when `ko` is not
  available.

```bash
ko build --bare ./cmd/orchestrator
```

Ensure your `ko` binary supports `--bare` and multi-platform images (v0.18+).
Use `go install github.com/google/ko@main` to upgrade when needed.

- Set `PIP_EXTRA_INDEX_URL` only when you want GPU wheels. When you change the variable rebuild the base image with `--no-cache` to exclude outdated layers.
- By default CPU wheels are used. For GPU wheels add an additional PyTorch index before building:

```bash
PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cu121 \
ko build --bare ./cmd/orchestrator
```
When switching indexes a `--no-cache` build is recommended to avoid stale layers.
The `.ko.yaml` file enumerates every image used in this project. Running
`ko build --bare ./cmd/*` expands to all service directories so `ko`
builds `worker-small`, `worker-big` and the `orchestrator` at once.

- The base image is built automatically. The Dockerfile `infra/docker/base/Dockerfile` installs Faiss depending on the platform: `libfaiss-dev` on `amd64` (with a symlink from `/usr/include/faiss` to `/usr/local/include/faiss`) and tries `pip install faiss-cpu==1.7.4` before `poetry install`. On `arm64` Faiss is still built from source and requires `python3-dev` and `python3-numpy` before the CMake run. Additionally `PIP_DEFAULT_TIMEOUT=2400` and `PIP_RETRIES=30` are set to avoid BuildKit timeouts when downloading large packages.
- The containers will later be published through GitHub Packages. To upload multi-arch images, log in to GHCR once:

  ```bash
  echo <PAT> | docker login ghcr.io -u <user> --password-stdin
  ```
- The Compose file `fluxibri/infra/compose.yml` can build `worker_big` locally. A simple `docker compose build worker_big` creates the image if `ko build` is not used. Normally you build all images with `ko` and then start the stack:

  ```bash
  export REGISTRY_HOST=localhost
  export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
  ko build --bare --platform=linux/amd64,linux/arm64 ./cmd/*
  TAG=<version> docker compose -f fluxibri/infra/compose.yml up -d
  ```
  Upgrade `ko` if the `--bare` flag is missing; the main branch
  always contains the latest features.
  Use `--profile <service>` if only a specific container should run.
  - If you only updated the orchestrator code you can build just that image.
    This speeds up local development because `ko` skips the other binaries:

  ```bash
ko build --bare ./cmd/orchestrator
  ```

- Remove old containers and unused images with

  ```bash
  go run ./cmd/fluxibri cleanup --force --prune-volumes
  # remove only orchestrator containers
  go run ./cmd/fluxibri cleanup --profile orchestrator
  ```

-## Dev-Server Startup
- Locally run `go run ./cmd/fluxibri dev-up`. The command starts `redis-server`
  directly on the host together with the orchestrator and both workers. When you
  use `docker compose`, Redis runs as its own container instead.
- `dev-up` uses `redis.conf` by default. With `REDIS_CONF` you can set an alternative path. If the file does not exist, `dev-up` exits with an error.
- The Prometheus port is chosen automatically. `dev-up` waits until Redis replies to a `PING` before the other processes begin. A log entry `[dev-up] Redis ready` indicates readiness.
- Press `Ctrl-C` to gracefully stop all processes.

## Port Configuration
The file `fluxibri/infra/ports.yaml` contains customizable port numbers. `Settings.ORCHESTRATOR_GRPC_PORT` reads the stored gRPC port at startup. If no entry is found the orchestrator uses the default port `9000`.

## Installation Package
- A regular Python wheel is created with `poetry build`. After publishing, the package can be installed with `pip install fluxibri`.
- The installed CLI provides the command `Fluxibri`, which offers `dev-up` and further subcommands. Container builds can use the wheel as a base.

### Table-aware Chunking

The Context Builder keeps tables together when loading documents. The method `split_into_chunks(text)` detects lines with uniform separators such as `|` or `,` and groups them into one block. Markdown and CSV tables therefore remain intact when the texts are split into small chunks and later prepared for LlamaIndex.
