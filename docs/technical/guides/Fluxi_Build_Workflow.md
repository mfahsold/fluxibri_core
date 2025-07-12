---
title: Fluxi Build Workflow
summary: How `fluxibri devstack --build -v` compiles and starts the stack.
updated: 2026-12-18
---

# Fluxi Build Workflow

A hummingbird flits from script to script, guiding the stack to life.

This short page walks through the main steps behind `fluxibri devstack --build -v` so you can anticipate each stage.

## 1. Verify prerequisites

`fluxibri devstack --build` and `fluxibri up` call `fluxibri check --strict` for you. The helper confirms Docker, Buildx and other tools are available, validates the Go version and builds `libllama.a` when needed. It loads `.env` and warns about missing model paths early.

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
All container images are now produced solely via `docker buildx bake`; `ko` only checks the `.ko.yaml` manifest.

## 4. Cache maintenance {#buildx-cache}

A watchful hummingbird keeps its nest tidy. By default layers land under `$HOME/.cache/fluxibri/buildx`. Each target subdirectory holds an `index.json` placeholder because BuildKit 0.22+ rejects empty indexes when importing a local cache. The stub contains `schemaVersion: 2`, `mediaType: "application/vnd.oci.image.index.v1+json"` and a dummy manifest tagged `latest` so Buildx can safely initialise the cache without race conditions. During the first build these stubs are replaced with proper OCI indexes produced by BuildKit. Pass `CACHE_DIR=/path/to/cache` and `--builder llmbuilder` whenever you invoke Buildx directly so everything nests together. `./fluxibri down --prune-builder` wipes the directory and the builder itself, forcing the next build to recreate every layer. When the cache misbehaves, delete the cache directory entirely and rerun `fluxibri build`; this regenerates the `index.json` stubs before the next build. The directory persists between builds, ensuring repeat runs stay swift.

## 5. Seeding the Buildx cache

A clever bird stashes twigs for the next flight. On the first run `fluxibri build` exports `CACHE_DIR=$HOME/.cache/fluxibri/buildx` and invokes `docker buildx bake` with `--cache-from` and `--cache-to` pointing to that folder. The bake file maps each target to `${CACHE_DIR}/<target>`, so later invocations reuse the cached layers instead of rebuilding everything. Copy or share this directory between machines to skip cold builds. The directory persists between runs, ensuring repeat builds stay quick.

## 6. Upcoming modules

*Curious wings prepare new nests.*

Recent backlog updates add a task scheduler and the MemVid store. Their packages live under `pkg/scheduler` and `pkg/memvid` and build automatically with `fluxibri devstack --build`. Run the unit tests to verify them:

```bash
go test ./pkg/scheduler ./pkg/memvid
```

Keep an eye on build logs for new flags or environment variables as these modules evolve.

## Takeaway

Check prerequisites, download the models once and then run `fluxibri devstack --build -v` for an annotated build. Add `--trace` when you need every detail.
