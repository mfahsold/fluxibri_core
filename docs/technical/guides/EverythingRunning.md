---
title: Everything Running

summary: Build all images and run the full stack locally.

updated: 2025-07-19
---

# Everything Running


> **Note**: These steps are covered in detail in the [Quickstart section](../../README.md#quickstart).


Run the helper to build everything and start the stack:
`./fluxibri up`. Pass `-v` for developer logs or `--trace` to capture every command. Stop
the services with `./fluxibri down`. By default the command keeps the
BuildKit cache and volumes so restarting the stack is faster.
Tiny wings log each RPC call with the status code and peer address. Set `GRPC_LOGGING=0` in `.env` for a quieter run.
Use `./fluxibri deinstall` when you need a pristine environment. It
removes cached layers and resets the Docker data directory while preserving model files.

Before running the helper for the first time assign the IP from
`infra/nodes.yaml` and create the Buildx builder:

```bash
sudo go run ./cmd/network_setup --detect
./fluxibri builder setup
```

Once the network is configured the single command above builds all images
and starts the services.

The helper script loads `.env` and wraps `./fluxibri up`. When you skip the image build it still checks your Go toolchain. The script reads the required version from `go.mod` and warns when your local `go` binary is older.

`fluxibri build` verifies that the Docker daemon responds, warns about outdated `ko` or Buildx versions and shows a note when your Git working tree contains uncommitted changes. It starts a local registry when needed, sets up the Buildx builder and compiles all images. The command checks that `third_party/llama.cpp/build/<arch>/install/lib/libllama.a` exists and prints a hint to run `scripts/setup_llama_cpp.sh` when the library is missing. Layers are cached under `${CACHE_DIR:-.buildx-cache}/<target>` so repeated builds finish faster without race conditions. By default it runs `go vet` and `staticcheck` only; set `RUN_TESTS=1` if you also want to execute the Go test suite. Afterwards `fluxibri up` launches each service directly on your machine. If the build aborts early the temporary registry container is cleaned up automatically.

`./fluxibri up` always launches a `redis/redis-stack-server` container, then starts the orchestrator and both workers directly on the host. The `context_builder` and `energy_manager` containers run only when you start the stack via Docker Compose.

```text
        +--------------+
        | Orchestrator |
        +--------------+
`./fluxibri up` launches the orchestrator and both workers directly on the host. Docker Compose adds the `context_builder` and `energy_manager` containers when you start the stack with profiles.
          v   v  v   v
   worker-small worker-big context-builder energy-manager
           \    |   |   /
                v   v  
               +------+
               |Redis|
               +------+
```

This note shows how to build the container images first and then start
every service. The quick path above skips the build step and runs the
host binaries directly. For a registry-based workflow set up a local
registry and build all images with [**ko**](https://ko.build).

## 1. Build all images

```bash
docker compose -f docker-compose.registry.yml up -d

# Select a registry and prepare the `llama.cpp` submodule
# Prefer the IPv4 loopback address if Buildx cannot reach localhost
export REGISTRY_HOST=127.0.0.1
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# prepares the `llama.cpp` submodule. Docker builds compile libllama.a
scripts/setup_llama_cpp.sh
# Run "go env -w GOPRIVATE=github.com/mfahsold/*" and
# "go env -w GONOSUMDB=github.com/mfahsold/*" manually if Go cannot access the repository
# "ko" rejects values without a repository path such as "/llm".
export KOCACHE=$HOME/.cache/ko
ko build ./cmd/worker_small
ko build ./cmd/retriever
ko build ./cmd/orchestrator
ko build ./cmd/worker_big
ko build ./cmd/context_builder
ko build ./cmd/energy_manager
```

For cross-platform images see [Multi-Arch Build](Multi_Arch_Build.md).
If port 5000 is unavailable, set `REGISTRY_PORT` accordingly and export
`KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm`.

`KO_DOCKER_REPO` selects the registry. The `--platform` flag produces a
multi-arch image for both architectures. Use `--bare` so `ko` respects the
existing Dockerfiles.

If `ko` is not installed you can still rely on Docker Buildx. Run `fluxibri build`
to set up a distributed builder, start the registry when needed and invoke
`docker buildx bake` just like the manual steps shown here.

## 2. Run the stack

Start all containers from the registry with Docker Compose or use the
Go helper for host processes:

```bash
TAG=dev docker compose -f deploy/compose/docker-compose.yml up -d
```

```bash
fluxibri devstack
```
Run `fluxibri up` next time to start the stack without rebuilding the images.

## 3. Verify

Follow the [Smoke Tests](SmokeTests.md) to confirm the services respond.
You can also send a quick request with `fluxibri prompt "Hello"`. The
command times out after two minutes unless you override the limit via
`--timeout` or the `CLIENT_TIMEOUT_SEC` environment variable.

