---
title: Fluxi Build Workflow
summary: How `fluxibri devstack --build -v` compiles and starts the stack.
updated: 2026-10-11
---

*A humble hummingbird ushers us in.*

# Fluxi Build Workflow

A hummingbird flits from script to script, guiding the stack to life.

This short page walks through the main steps behind `fluxibri devstack --build -v` so you can anticipate each stage.

## 1. Verify prerequisites

`fluxibri devstack --build` and `fluxibri up` call `fluxibri check --strict` for you. The helper confirms Docker, Buildx and other tools are available, validates the Go version and builds `libllama.a` when needed. It loads `.env` and warns about missing model paths early.

BuildKit has to be active so the Dockerfile cache mounts work. Either set `DOCKER_BUILDKIT=1` or rely on `docker buildx bake`. Version 0.22 or newer is required because older releases ignore cache indexes.

## 2. Automatic downloads

`fluxibri devstack --build` now fetches missing weights automatically and verifies them via `verify_models`. Run the command directly when you want to update the cache without rebuilding:

```bash
./fluxibri model env
```

## 3. Build and start the stack

Invoke the helper after adding `fluxibri` to your `$PATH`:

```bash
fluxibri devstack --build -v
```

The `-v` flag shows each executed command. Add `--trace` to store a full log under `logs/fluxi.log` for troubleshooting. Behind the scenes the script compiles `llama.cpp`, builds all images and then runs Docker Compose to launch the services.
BuildKit refuses to run when `HOME` is empty, so the helper defaults to `/tmp` and exports the variable for any child processes. This avoids noisy warnings from `docker buildx`.
It also builds the CLI binary so subsequent commands start instantly.
Go binaries and Dockerfiles are compiled with `-trimpath -ldflags "-s -w"` so debug symbols vanish and the images stay lean.
Think of it as our hummingbird shedding extra weight before takeoff.
All container images are now produced solely via `docker buildx bake`; `ko` only checks the `.ko.yaml` manifest.

## 4. Cache maintenance {#buildx-cache}

A watchful hummingbird keeps its nest tidy. By default layers land under `$HOME/.cache/fluxibri/buildx`. Each target subdirectory holds an `index.json` placeholder because BuildKit 0.22+ rejects empty indexes when importing a local cache. The stub contains `schemaVersion: 2`, `mediaType: "application/vnd.oci.image.index.v1+json"` and a dummy manifest tagged `latest` so Buildx can safely initialise the cache without race conditions. During the first build these stubs are replaced with proper OCI indexes produced by BuildKit. Pass `CACHE_DIR=/path/to/cache` and `--builder llmbuilder` whenever you invoke Buildx directly so everything nests together. `./fluxibri down --prune-builder` wipes the directory and the builder itself, forcing the next build to recreate every layer. When the cache misbehaves run `scripts/repair_buildx_cache.sh` to refresh the stubs. Keep the `.buildx-cache` directory persistent across builds and mount the same path in CI jobs so container layers are reused.

A nimble bird sometimes nests on a network branch. When several hosts build the stack, point `CACHE_DIR` to an NFS or SMB share so every machine reuses the same layers. If such a share is not feasible, the backlog outlines a registry-based approach using `CACHE_REGISTRY` and `CACHE_TAG` to push caches to a container registry. The helper now reads these variables from `.env` and forwards them to Buildx automatically.

## 5. Seeding the Buildx cache

A clever bird stashes twigs for the next flight. On the first run `fluxibri build` exports `CACHE_DIR=$HOME/.cache/fluxibri/buildx` and invokes `docker buildx bake` with `--cache-from` and `--cache-to` pointing to that folder. The bake file maps each target to `${CACHE_DIR}/<target>`, so later invocations reuse the cached layers instead of rebuilding everything. Copy or share this directory between machines to skip cold builds. The directory persists between runs, ensuring repeat builds stay quick.

## 6. Build cache setup

*A nimble swoop keeps our caches fresh.*

Several helpers respect common cache variables so repeated builds stay quick:

| Variable    | Purpose                                         |
|-------------|-------------------------------------------------|
| `GOCACHE`   | Compiled Go objects                             |
| `GOMODCACHE`| Downloaded Go modules                           |
| `KOCACHE`   | Layers produced by `ko build`                   |
| `CACHE_DIR` | Directory for Buildx layers and local images    |

Populate these paths in your shell or add them to `.env` so both `pre-commit`
and `fluxibri build` reuse the same cache. The optional
[LlamaCPP Setup](LlamaCPP_Setup.md) explains how the `.stamp` mechanism skips a
rebuild of `llama.cpp`. The helper always includes the k‑quant kernels. Use
`--no-lto` (or `LLAMA_LTO=0`) if link time optimisation breaks the build.
See [tests guide](../../tests/README.md) and [Precommit Hooks](Precommit_Hooks.md)
for more background on caching during development.

## 7. Verify the stack

*A brisk flutter checks the nest.*

Run `scripts/verify_build.sh` whenever a host might be missing tools or environment variables:

```bash
./scripts/verify_build.sh
```

The helper locates `fluxibri` in your `PATH`, falling back to `./fluxibri`. It then runs `fluxibri devstack --build` followed by `go test ./... | tee verify.log`. If any test logs `FAIL` the script exits with a non-zero status so automation stops early.

## Takeaway

Check prerequisites, download the models once and then run `fluxibri devstack --build -v` for an annotated build. Add `--trace` when you need every detail.
