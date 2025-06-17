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
REGISTRY_HOST=127.0.0.1
REGISTRY_PORT=5000
REGISTRY=${REGISTRY_HOST}:${REGISTRY_PORT}
TAG=dev

docker buildx bake \
  --set '*.platform=linux/amd64' \
  --push
# Build arm64 layers next
docker buildx bake \
  --set '*.platform=linux/arm64' \
  --push
```

The Bake file includes the orchestrator, workers, the context builder and the
energy manager.

If port 5000 is already taken, set `REGISTRY_PORT` to another value
before running the commands above.

Buildx **0.11** or newer is required so `${target}` works inside the `--set`
expression.

The helper script `scripts/build_everything.sh` wraps registry start, builder setup
and the above command in one go. Pass `-r` if you already run a registry and want
to skip the startup step. The script reuses a running ``flux-registry`` container,
cleans up abandoned processes, restarts Docker if necessary and selects a free
port automatically when the default is busy. It verifies that
`third_party/go-llama.cpp/build/<arch>/libbinding.a` exists and prints a hint to
run `scripts/setup_llama_cpp.sh` when the library is missing. Before compiling
binaries the script executes `go test ./...` to catch failures early.

## Standard Build & Deploy

The typical workflow builds the local images, starts all services and later cleans
up unused containers. `REGISTRY` should include host and port, `TAG` selects the
image tag.

```bash
TAG=dev docker buildx bake --set *.platform=linux/amd64 --load
TAG=dev docker compose --profile dev -f deploy/compose/docker-compose.yml up -d
go run ./cmd/fluxibri cleanup --force --prune-volumes
```

## Start Development Stack

```bash
bash scripts/run_everything.sh --build
```
`--build` is an alias for the deprecated `--build-images` flag.

`run_everything.sh` calls `build_everything.sh` and `dev_startup.sh` for you. It refreshes `docs_index.json`, loads `.env`, verifies prerequisites and invokes `go run ./cmd/fluxibri dev-up`. A helper script checks for Go 1.24+ at the very beginning and aborts if the toolchain is missing.

Any extra arguments are passed directly to `scripts/dev_startup.sh`.

```bash
LOG_LEVEL=DEBUG bash scripts/run_everything.sh --build-images -v
```

`dev-up` runs `redis-server`, the orchestrator and workers directly on the host.
To use Docker Compose instead, start
`deploy/compose/docker-compose.yml` manually.

## Clean Up Containers

Remove stopped containers and dangling images:

```bash
go run ./cmd/fluxibri cleanup --force
```

Add `--prune-volumes` to delete orphaned volumes.
The command calls `scripts/cleanup_env.py` internally. Although images are typically built
with `ko`, Docker Compose still runs the containers. If `docker stop` fails with
*permission denied*, run `sudo aa-remove-unknown` and restart the Docker daemon.

`--prune-builder` removes BuildKit cache layers. Use `--reset-daemon` for a hard
wipe of `/var/lib/docker` or the rootless directory `~/.local/share/docker`.
See [Docker Maintenance](Docker_Maintenance.md) for details.

