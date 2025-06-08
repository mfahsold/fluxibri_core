---
title: Deployment-Überblick
summary: Kurzer Leitfaden zur lokalen Container- und Paketstruktur.
updated: 2025-06-06
---

# Deployment Overview

This draft summarizes how to start the local development environment, which containers are available and how to provide a Python installation package.

## Containerization
- Dockerfiles are located under `infra/docker/`. There are images for the orchestrator, the small worker and the new big worker.
- `deploy/compose/docker-compose.yml` shows a minimal Compose example. Each service runs in its own container and Redis is started from the official image.
- `docker buildx` can create multi-architecture images (amd64 and arm64).
- All build targets are collected in `docker-bake.hcl`. A single
  `TAG=<version> docker buildx bake --set *.platform=linux/amd64,linux/arm64 --load`
  builds the orchestrator and worker in one run. Buildx cannot export manifest lists with `--load`. If you build for multiple platforms you will see `docker exporter does not currently support exporting manifest lists`. Build only one architecture and load the result or use `--push` to upload the images to a registry. `bake` tags the base image as `fluxibri-base:${TAG}` and passes the name through `BASE_IMAGE`. Without `--load` or `--push` the result stays in the BuildKit cache and follow-up targets report "pull access denied". Compose uses the same tag to start the containers:

  ```bash
  TAG=<version> docker compose -f fluxibri/infra/compose.yml up -d
  ```
  All services share the `default` profile. To start a single container
  use `--profile <service>`.
- Starting with Buildx ≥ 0.11 the bake file uses `target:base` as an internal build context so the base image is available in the same run. Older versions do not support this feature and often fail with "pull access denied" or "tls: bad record MAC". Build `fluxibri-base:${TAG}` manually or update Buildx:

```bash
docker buildx build -t fluxibri-base:${TAG} -f infra/docker/base/Dockerfile --load
```

- Set `PIP_EXTRA_INDEX_URL` only when you want GPU wheels. When you change the variable rebuild the base image with `--no-cache` to exclude outdated layers.
- By default CPU wheels are used. For GPU wheels add an additional PyTorch index before building:

```bash
PIP_EXTRA_INDEX_URL=https://download.pytorch.org/whl/cu121 \
docker buildx build -f infra/docker/base/Dockerfile -t fluxibri-base:gpu .
```
When switching indexes a `--no-cache` build is recommended to avoid stale layers.

- The base image is built automatically. The Dockerfile `infra/docker/base/Dockerfile` installs Faiss depending on the platform: `libfaiss-dev` on `amd64` (with a symlink from `/usr/include/faiss` to `/usr/local/include/faiss`) and tries `pip install faiss-cpu==1.7.4` before `poetry install`. On `arm64` Faiss is still built from source and requires `python3-dev` and `python3-numpy` before the CMake run. Additionally `PIP_DEFAULT_TIMEOUT=2400` and `PIP_RETRIES=30` are set to avoid BuildKit timeouts when downloading large packages (große Pakete).
- The containers will later be published through GitHub Packages. To upload multi-arch images, log in to GHCR once:

  ```bash
  echo <PAT> | docker login ghcr.io -u <user> --password-stdin
  ```
- The Compose file `fluxibri/infra/compose.yml` can build `worker_big` locally. A simple `docker compose build worker_big` creates the image if `docker buildx bake` is not used. Normally you build all images with Buildx and then start the stack:

  ```bash
  TAG=<version> docker buildx bake --set *.platform=linux/amd64,linux/arm64 --load
  TAG=<version> docker compose -f fluxibri/infra/compose.yml up -d
  ```
  Use `--profile <service>` if only a specific container should run.
- For targeted builds on AMD64 or ARM64 you can pass `TARGETPLATFORM`:

  ```bash
  docker compose -f deploy/compose/docker-compose.yml build \
      --build-arg TARGETPLATFORM=linux/amd64

  docker compose -f deploy/compose/docker-compose.yml build \
      --build-arg TARGETPLATFORM=linux/arm64
  ```

- Remove old containers and unused images with

  ```bash
  poetry run fluxibri cleanup --force --prune-volumes
  # remove only orchestrator containers
  poetry run fluxibri cleanup --profile orchestrator
  ```

## Dev-Server Startup
- Locally run `poetry run fluxibri dev-up`. The command starts `redis-server`, the orchestrator and both workers.
- `dev-up` uses `redis.conf` by default. With `REDIS_CONF` you can set an alternative path. If the file does not exist, `dev-up` exits with an error.
- The Prometheus port is chosen automatically. `dev-up` waits until Redis replies to a `PING` before the other processes begin. A log entry `[dev-up] Redis ready` indicates readiness.
- Press `Ctrl-C` to gracefully stop all processes.

## Port Configuration
The file `fluxibri/infra/ports.yaml` contains customizable port numbers. `Settings.ORCHESTRATOR_GRPC_PORT` reads the stored gRPC port at startup. If no entry is found the orchestrator uses the default port `50051`.

## Installation Package
- A regular Python wheel is created with `poetry build`. After publishing, the package can be installed with `pip install fluxibri`.
- The installed CLI provides the command `Fluxibri`, which offers `dev-up` and further subcommands. Container builds can use the wheel as a base.

### Table-aware Chunking

The Context Builder keeps tables together when loading documents. The method `split_into_chunks(text)` detects lines with uniform separators such as `|` or `,` and groups them into one block. Markdown and CSV tables therefore remain intact when the texts are split into small chunks and later prepared for LlamaIndex.
