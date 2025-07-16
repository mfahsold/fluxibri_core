---
title: Common Commands
summary: Frequently used commands for building and running Fluxibri.
updated: 2025-06-07
---

# Common Commands

This short reference lists typical commands you need during development.
For details on each topic follow the links throughout the documentation.
`fluxibri devstack --build` and `fluxibri up` automatically verify required tools via `fluxibri check --strict`. If something is missing the output recommends `fluxibri install --yes` (or the shell fallback). The helper checks the Go version, fetches `llama.cpp` and reads `.env` so missing model paths are flagged early.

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

The Bake file includes the orchestrator, API server, Web UI, both workers, the
context builder and the energy manager.

If port 5000 is already taken, set `REGISTRY_PORT` to another value
before running the commands above.

Buildx **0.11** or newer is required so `${target}` works inside the `--set`
expression.

The command `fluxibri build` wraps registry start, builder setup and the above
`docker buildx bake` invocation. Pass `-r` if you already run a registry and want
to skip the startup step. It reuses a running ``flux-registry`` container,
cleans up abandoned processes, restarts Docker if necessary and selects a free
port automatically when the default is busy. The helper verifies that
`third_party/llama.cpp/build/<arch>/libllama.a` exists and prints a hint to
run `scripts/setup_llama_cpp.sh` when the library is missing. `fluxibri build`
relies on `setup_llama_cpp.sh` to fetch `third_party/llama.cpp` (including its
internal `llama.cpp`) and only rebuilds the archive if needed. Before compiling
binaries the command runs `go vet ./...` and `staticcheck ./...` by default. Set
`RUN_TESTS=1` to also execute `go test ./...`.
The expanded policy encourages running these checks even for Docker-only changes;
set `RUN_TESTS=0` only when tests would be irrelevant. Buildx caches layers
under `${CACHE_DIR:-.buildx-cache}/<target>` by default to avoid concurrency conflicts.

## Standard Build & Deploy

The typical workflow builds the local images, starts all services and later cleans
up unused containers. `REGISTRY` should include host and port, `TAG` selects the
image tag.

```bash
TAG=dev docker buildx bake --set *.platform=linux/amd64 --load
TAG=dev docker compose --profile dev -f deploy/compose/docker-compose.yml up -d
# or keep a list for repeated runs
export COMPOSE_PROFILES=dev,redis
docker compose -f deploy/compose/docker-compose.yml up -d
# Docker Compose automatically runs the `redis/redis-stack-server` container when the profile includes Redis.
# Drop containers and dangling images while keeping the BuildKit cache
./fluxibri cleanup --skip-prune --force
# add --prune-volumes when you want to remove orphaned volumes
# returns an error code when cleanup fails
```

## Start Development Stack

```bash
./fluxibri up
```
`fluxibri up` loads `.env`, verifies the images and launches `docker compose` with the default profile. The command starts `orchestrator`, `api_server` and `worker_small` together with Redis and the llama server.

Only the flags shown in `fluxibri up --help` are allowed. A mistyped option aborts
startup early so you notice immediately.

Pass `-v` for developer logs or `--trace` to see every command. Without flags `fluxibri up` prints concise English messages.

See the [Quickstart section](../../README.md#quickstart) for the full setup instructions.

## Clean Up Containers

Remove stopped containers and dangling images:

```bash
./fluxibri cleanup --skip-prune --force
# now exits non-zero on failure
```

Add `--prune-volumes` to delete orphaned volumes.
Unknown flags after `down` now abort the command and print the
usage summary.
`./fluxibri down` now keeps the BuildKit cache and all Docker volumes by default.
Use `./fluxibri down --prune-volumes` or pass the flag to `fluxibri cleanup` when you
want a completely clean state. Add `--prune-builder` when you want to drop cached layers. Pass `--reset-repo` to revert tracked files via `reset_repo_keep_models.sh`. Use `--force-reset` to skip the safety prompt. The command calls
the `cleanup` subcommand internally. Although images are typically built with `ko`,
Docker Compose still runs the containers. If `docker stop` fails with
*permission denied*, run `sudo aa-remove-unknown` and restart the Docker daemon.

`--reset-daemon` wipes `/var/lib/docker` or the rootless directory
`~/.local/share/docker`. Combine it with `--prune-builder` for a hard reset.
See [Docker Maintenance](Docker_Maintenance.md) for details.

### Full Deinstall

Remove all caches and reset Docker when you want to start from a pristine state:

```bash
./fluxibri deinstall
```

The command forwards `--prune-volumes`, `--prune-builder` and `--reset-daemon`
to `fluxibri cleanup` and then deletes `registry-data/`, `redis_data/` and cached
layers under `.buildx-cache/`. Models referenced in `.env` remain untouched.

