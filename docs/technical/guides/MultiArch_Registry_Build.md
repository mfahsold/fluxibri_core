---
title: Multi-Arch Registry Build
summary: Build Fluxibri images for AMD64 and ARM64 using a local registry.
updated: 2027-08-05
---

*A nimble hummingbird loops across architectures.*

> **Note**: This page remains for reference only. Use [Multi_Arch_Build.md](Multi_Arch_Build.md) for the up-to-date instructions.

# Multi-Arch Build with a Local Registry

This guide explains how to build Fluxibri for **amd64** and **arm64** on Ubuntu 24.04.
The `fluxibri build` helper starts a local registry, prepares Buildx and compiles
`llama.cpp` when needed. The steps below also work for remote nodes once
`fluxibri builder setup` attaches them.

## 1. Start the Registry

```
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
# optional when calling docker compose directly
docker compose -f docker-compose.registry.yml up -d
```

`fluxibri build` performs this automatically and sets `KO_DOCKER_REPO` to
`${REGISTRY_HOST}:${REGISTRY_PORT}/llm` when the variable is unset.

## 2. Build for the Host Architecture

Run the helper with the desired platform:

```
fluxibri build -p linux/amd64
```

or on a Raspberry Pi:

```
fluxibri build -p linux/arm64
```

The command verifies prerequisites, runs `go vet` and `staticcheck`, then pushes
the images to the registry.
Set `RUN_TESTS=1` to execute `go test ./...` as part of the build.

## 3. Build for Both Architectures

Run the LlamaCPP setup once so both static libraries are available:

```bash
scripts/setup_llama_cpp.sh --arch amd64,arm64
source local_env/llama_env.sh
```

When both amd64 and arm64 layers are required, call Buildx directly:

```
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
TAG=dev

docker buildx bake --set '*.platform=linux/amd64,linux/arm64' --push
docker buildx build --sbom=true --push .
```
The `sbom.spdx.json` file is written to the root of the output directory.


The Bake file picks up `CACHE_DIR` for layer caching. Ensure Buildx was created
with host networking so it can reach the registry:

```
docker buildx create --name llmbuilder --use \
  --driver-opt env.HOME="$HOME" --driver-opt network=host
```

See [Fluxi_Build_Workflow.md#buildx-cache](Fluxi_Build_Workflow.md#buildx-cache)
for details on maintaining the cache directory across builds.

> **Note**: Buildx ≥0.20 tightened filesystem checks. Set
> `BUILDX_BAKE_ENTITLEMENTS_FS=0` or run
> `docker buildx bake --allow=fs=<path>` when cache mounts are used. See
> [Buildx cache troubleshooting](Troubleshooting.md#buildx-cache-troubleshooting).

## 4. Distributed Builds

Additional machines can join the builder over TCP:

```
docker buildx create --append --name llmbuilder tcp://raspi:2375
```

Use `fluxibri builder setup` to add all hosts defined in `infra/nodes.yaml` and
then invoke the Bake command from any node. Each daemon must expose its API port.

## 5. Troubleshooting

- A 500 error during the push phase usually indicates the registry container
  is unreachable. Recreate the builder with `--driver-opt network=host`.
- When the registry keeps returning 500 errors, start it with
  `REGISTRY_VALIDATION_DISABLED=true` and set
  `REGISTRY_HTTP_HOST=${REGISTRY_HOST}:${REGISTRY_PORT}` so the host header
  matches your environment.
- Check that the registry data directory exists and is writable.
- Ensure `third_party/llama.cpp/build/<arch>/install/lib/libllama.a` exists. The helper
  prints a hint to run `scripts/setup_llama_cpp.sh` when missing.

## Takeaway

Run `fluxibri build` to compile the stack and push images to your local
registry. Use Buildx for multi-platform output and add remote nodes once you are
ready for distributed builds.
