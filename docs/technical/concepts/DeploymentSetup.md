---
title: Deployment Overview
summary: Brief guide to the local container and package layout.
updated: 2025-06-06
---

*A patient hummingbird builds its nest with care.*

# Deployment Overview

This draft summarizes how to start the local development environment, which containers are available and how to build the Go-based services. A minimal Python runtime only supports optional helper scripts.
For the full build-and-run sequence, see the [Quickstart section](../../README.md#quickstart).

## Containerization
- Dockerfiles are located under `infra/docker/`. There are images for the orchestrator, the small worker and the new big worker.
- `deploy/compose/docker-compose.yml` shows a minimal Compose example. Each service runs in its own container and Redis is started from the official image. For multi-node setups a lightweight Kubernetes cluster via [K3s](../guides/K3s_Setup.md) is an alternative. Example manifests reside in `deploy/k3s`.
- `ko build` creates multi-architecture images. Set `KO_DOCKER_REPO` to your
  registry and cross-compile to `amd64` and `arm64` in one command. Example:

  ```bash
  export REGISTRY_HOST=127.0.0.1
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# Always include a repository path such as "/llm".
# Omitting it leads to "repository can only contain" errors.
# Build amd64 images first
ko build --bare --platform=linux/amd64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Then cross‑compile for arm64 when the toolchain is available
ko build --bare --platform=linux/arm64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# To compile all targets from `.ko.yaml` simply run
# ko build --bare --platform=linux/amd64
  # Building for arm64 requires `gcc-aarch64-linux-gnu` or
  # `scripts/install_cross_compiler.sh`. The script
  # `scripts/cross_compile.sh` cross-compiles all binaries manually
  # when `ko` is not used and checks for the required toolchain
  # commands and the `llama.cpp` submodule before building.

  docker compose -f deploy/compose/docker-compose.yml up -d
  ```
  If port 5000 is in use, check whether a registry container is still
  running with `docker ps`. Stop it with `docker stop <id>` or choose a new
  `REGISTRY_PORT` and update `KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm`
  before building.
  -  `--bare` is available in `ko` v0.18+ only. Install the
   tool from the main branch if your release lacks this flag.
  -  All services share the `default` profile. Use `--profile <service>` to start a
     single container. Images follow the naming scheme
     `fluxibri-<component>:${TAG}`. Buildx remains a fallback when `ko` is not
     available. The Go implementations `go_worker_big`, `go_context_builder` and
     `go_energy_manager` are grouped under the `go` profile.

```bash
ko build --bare ./cmd/worker_small
```

Ensure your `ko` binary supports `--bare` (v0.18+). Use
`go install github.com/google/ko@main` to upgrade when needed.

- Set `PIP_EXTRA_INDEX_URL` only when you want GPU wheels. When you change the variable rebuild the base image with `--no-cache` to exclude outdated layers.
- By default CPU wheels are used. For GPU wheels add an additional PyTorch index before building:

```bash
PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cu121 \
ko build --bare ./cmd/worker_small
```
When switching indexes a `--no-cache` build is recommended to avoid stale layers.
The file `.ko.yaml` already lists all binaries so `ko build --bare` builds
`worker-small`, `worker-big` and the `orchestrator` by default.

  - The base image is built automatically. The Dockerfile `infra/docker/base/Dockerfile` installs Faiss depending on the platform: `libfaiss-dev` on `amd64` (with a symlink from `/usr/include/faiss` to `/usr/local/include/faiss`) and tries `pip install faiss-cpu==1.7.4` before building. On `arm64` Faiss is still built from source and requires `python3-dev` and `python3-numpy` before the CMake run. Additionally `PIP_DEFAULT_TIMEOUT=2400` and `PIP_RETRIES=30` are set to avoid BuildKit timeouts when downloading large packages.
 - The default `.env` stores images in a local registry on `localhost:5000`. To upload multi-arch builds to GitHub Packages, log in to GHCR once:

  ```bash
  echo <PAT> | docker login ghcr.io -u <user> --password-stdin
  ```
 - The Compose file `deploy/compose/docker-compose.yml` can build `worker_big` locally. A simple `docker compose build worker_big` creates the image if `ko build` is not used. Normally you build all images with `ko` and then start the stack:

  ```bash
  export REGISTRY_HOST=127.0.0.1
  export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
  export KOCACHE=$HOME/.cache/ko
  ko build ./cmd/worker_small
  ko build ./cmd/retriever
  ko build ./cmd/orchestrator
  ko build ./cmd/worker_big
  ko build ./cmd/context_builder
  ko build ./cmd/energy_manager
  TAG=<version> docker compose -f deploy/compose/docker-compose.yml up -d
  ```
  Upgrade `ko` if the `--bare` flag is missing; the main branch
  always contains the latest features.
  Use `--profile <service>` if only a specific container should run.
  The `orchestrator` profile automatically starts Redis as well.

- Remove old containers and unused images with

  ```bash
  ./fluxibri cleanup --skip-prune --force --prune-volumes
  # exits with a non-zero status on failure
  # remove only orchestrator containers
  ./fluxibri cleanup --skip-prune --profile orchestrator
  # the orchestrator profile also removes Redis
  ```

- Locally run `./fluxibri up`. The command launches the services on the host. Docker Compose adds the `redis/redis-stack-server` container automatically when the profile includes Redis.
- Locally run `./fluxibri up`. The command starts `redis-stack-server`
  directly on the host together with the orchestrator and both workers. When you
  use `docker compose`, Redis runs as its own container instead.
- `fluxibri up` uses `redis.conf` by default. With `REDIS_CONF` you can set an alternative path. If the file does not exist, `fluxibri up` exits with an error.
- Set `REDIS_AUTO_PORT=1` to automatically select a free Redis port when the configured one is busy.
- `REDIS_FORCE_FREE=1` kills the process occupying `REDIS_PORT` instead of assuming an external instance.
- The Prometheus port is chosen automatically. `fluxibri up` waits until Redis replies to a `PING` before the other processes begin. A log entry `[fluxibri up] Redis ready` indicates readiness.
- Press `Ctrl-C` to gracefully stop all processes.

## Port Configuration
`Settings.ORCHESTRATOR_GRPC_PORT` reads the gRPC port from the `.env` file or the
environment. If the variable is missing the orchestrator uses the default port
`9000`.

## Installation Package
Earlier versions used `poetry build` to publish a Python wheel. The Go implementation no longer relies on a Python package; only the optional scripts require Python 3.13.

### Table-aware Chunking

The Context Builder keeps tables together when loading documents. The method `split_into_chunks(text)` detects lines with uniform separators such as `|` or `,` and groups them into one block. Markdown and CSV tables therefore remain intact when the texts are split into small chunks and later prepared for the retrieval index.

*Takeaway: clear container boundaries simplify both local testing and multi-node deploys.*
