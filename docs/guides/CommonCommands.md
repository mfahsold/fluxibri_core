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
binaries the script runs `go test ./...` by default. The expanded policy encourages running the suite even for Docker-only changes; set `RUN_TESTS=0` only when tests would be irrelevant. Buildx caches layers under
`${CACHE_DIR:-.buildx-cache}` by default.

## Standard Build & Deploy

The typical workflow builds the local images, starts all services and later cleans
up unused containers. `REGISTRY` should include host and port, `TAG` selects the
image tag.

```bash
TAG=dev docker buildx bake --set *.platform=linux/amd64 --load
TAG=dev docker compose --profile dev -f deploy/compose/docker-compose.yml up -d
# Drop containers and dangling images while keeping the BuildKit cache
go run ./cmd/cleanup_env --skip-prune --force
# add --prune-volumes when you want to remove orphaned volumes
# returns an error code when cleanup fails
```

## Start Development Stack

```bash
bash scripts/fluxi.sh up
```
`fluxi up` wraps the older `run_everything.sh --build` command and prints each step by default.
It refreshes `docs_index.json`, loads `.env`, verifies prerequisites and invokes `fluxi up`. A helper script checks for Go 1.24+ at the very beginning and aborts if the toolchain is missing.

Only the flags shown in `fluxi up --help` are allowed. A mistyped option aborts
startup early so you notice immediately.

`fluxi up` now calls `run_everything.sh` in verbose mode, which prints every command and sets `LOG_LEVEL=DEBUG` plus `FLUXIBRI_DEBUG=1` when the variables are undefined.
`fluxi up` runs `redis-server`, the orchestrator and workers directly on the host.
To use Docker Compose instead, start
`deploy/compose/docker-compose.yml` manually.

See [Quickstart](Quickstart.md) for the full setup instructions.

## Clean Up Containers

Remove stopped containers and dangling images:

```bash
go run ./cmd/cleanup_env --skip-prune --force
# now exits non-zero on failure
```

Add `--prune-volumes` to delete orphaned volumes.
Unknown flags after `down` now abort the command and print the
usage summary.
`fluxi.sh down` now keeps the BuildKit cache and all Docker volumes by default.
Use `fluxi.sh down --prune-volumes` or pass the flag to `cleanup_env` when you
want a completely clean state. Add `--prune-builder` when you want to drop cached layers. Pass `--reset-repo` to revert tracked files via `reset_repo_keep_models.sh`. Use `--force-reset` to skip the safety prompt. The command calls
`reset_repo_keep_models.sh` now updates the `third_party/llama.cpp` submodule so the tree stays in sync. The command calls
`cmd/cleanup_env` internally. Although images are typically built with `ko`,
Docker Compose still runs the containers. If `docker stop` fails with
*permission denied*, run `sudo aa-remove-unknown` and restart the Docker daemon.

`--reset-daemon` wipes `/var/lib/docker` or the rootless directory
`~/.local/share/docker`. Combine it with `--prune-builder` for a hard reset.
See [Docker Maintenance](Docker_Maintenance.md) for details.

### Full Deinstall

Remove all caches and reset Docker when you want to start from a pristine state:

```bash
bash scripts/fluxi.sh deinstall
```

The command forwards `--prune-volumes`, `--prune-builder` and `--reset-daemon`
to `cleanup_env` and then deletes `registry-data/`, `redis_data/` and cached
layers under `.buildx-cache/`. Models referenced in `.env` remain untouched.

