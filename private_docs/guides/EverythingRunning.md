---
title: Everything Running

summary: Build and start all services with a distributed builder.

updated: 2025-06-08
---

# Everything Running


The quick way to bring up Fluxibri is:

```bash
go run ./cmd/fluxibri dev-up
```

`dev-up` launches `redis-server`, the orchestrator and both workers directly on the host. The `context_builder` and `energy_manager` containers run only when you start the stack via Docker Compose.

This note shows how to start the local registry and build all images with
[**ko**](https://ko.build). The tool cross-compiles to `arm64` and `amd64` and
pushes a manifest list to the registry in one step:

```bash
docker compose -f docker-compose.registry.yml up -d

export REGISTRY_HOST=localhost
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
ko build ./cmd/orchestrator
ko build --bare --platform=linux/amd64,linux/arm64 ./infra/docker/...
```
If port 5000 is unavailable, set `REGISTRY_PORT` accordingly and export
`KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}`.

`KO_DOCKER_REPO` selects the registry. The `--platform` flag produces a
multi-arch image for both architectures. Use `--bare` so `ko` respects the
existing Dockerfiles.

If `ko` is not installed you can still rely on Docker Buildx. The helper script
`scripts/build_everything.sh` sets up a distributed builder and runs
`docker buildx bake` as before.

## Legacy Python workflow

The earlier Python CLI still works for local testing and mirrors the commands above:

```bash
poetry run fluxibri dev-up
```
