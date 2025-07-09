---
title: Fluxi Build Workflow
summary: How `fluxi build -v` compiles and starts the stack.
updated: 2026-10-09
---

# Fluxi Build Workflow

A hummingbird flits from script to script, guiding the stack to life.

This short page walks through the main steps behind `fluxi build -v` so you can anticipate each stage.

## 1. Verify prerequisites

`fluxi build` and `fluxi up` call `scripts/check_prerequisites.sh --strict` for you. The helper confirms Docker, Buildx and other tools are available, validates the Go version and builds `libllama.a` when needed. It loads `.env` and warns about missing model paths early.

## 2. Automatic downloads

`fluxi.sh build` now fetches missing weights automatically and verifies them via `verify_models`. Run the command directly when you want to update the cache without rebuilding:

```bash
./fluxibri model env
```

## 3. Build and start the stack

Invoke the helper after adding `fluxi` to your `$PATH`:

```bash
fluxi build -v
```

The `-v` flag shows each executed command. Add `--trace` to store a full log under `logs/fluxi.log` for troubleshooting. Behind the scenes the script compiles `llama.cpp`, builds all images and then runs Docker Compose to launch the services.
It also builds the CLI binary so subsequent commands start instantly.
All container images are now produced solely via `docker buildx bake`; `ko` only checks the `.ko.yaml` manifest.

## 4. Cache maintenance

A watchful hummingbird keeps its nest tidy. By default layers land under `$HOME/.cache/fluxibri/buildx`. Each target subdirectory holds an `index.json` placeholder so Buildx can import the cache without race conditions. Pass `CACHE_DIR=/path/to/cache` and `--builder llmbuilder` whenever you invoke Buildx directly so everything nests together. `fluxi.sh down --prune-builder` wipes the directory and the builder itself, forcing the next build to recreate every layer. When the cache misbehaves, delete the cache directory entirely and rerun `scripts/build_everything.sh` to reinitialise the directories and their `index.json` markers. The directory persists between builds, ensuring repeat runs stay swift.

## Takeaway

Check prerequisites, download the models once and then run `fluxi build -v` for an annotated build. Add `--trace` when you need every detail.
