---
title: Developer Log 2026-10-09
summary: Local build with fluxibri and Buildx on a Raspberry Pi
updated: 2026-10-09
---

_This log references the old `fluxi.sh` workflow. See [CLI Quickstart](../technical/guides/CLI_Quickstart.md) for the current `fluxibri devstack` command._

_A nimble hummingbird flits above the workbench, sorting the building blocks._ This log captures how the Fluxibri environment was built step by step and which hurdles appeared along the way.

## Starting Point
- Goal: `bash scripts/fluxi.sh build` should create and start all images on a Raspberry Pi 5.
- Buildx 0.11+, the Docker Compose plugin and Go 1.24 were installed, but the Buildx configuration was missing.

## Issues and Fixes
- **Missing dependencies:** `fluxibri check --strict` reported an outdated Compose plugin. After running `fluxibri install --yes` the check succeeded.
- **Outdated Llama binding:** The C++ archive `libllama.a` was absent or mismatched. `scripts/setup_llama_cpp.sh --force` rebuilt the library.
- **Model files:** Paths in `.env` pointed to empty folders. `./fluxibri model env --download` fetched Phi‑1.5 and validated the architecture.
- **Buildx cache:** The first attempt printed `local cache importer requires either explicit digest`. Deleting `.buildx-cache` and rerunning `scripts/setup_buildx_builder.sh` fixed it.
- **Memory limits:** The Compose file set `--memory 4g --memory-swap 4g` so the worker would not hit swap. ZRAM remained enabled.

## Build Steps
1. `bash scripts/fluxi.sh build --trace` launched the process and logged to `logs/fluxi.log`.
2. `setup_llama_cpp.sh` ran automatically and created `third_party/llama.cpp/build/arm64/libllama.a`.
3. `build_everything.sh` built all images with Buildx and pushed them to the local registry.
4. `docker compose -f docker-compose.registry.yml up -d` started the registry and Redis.
5. After the images finished, `fluxibri` invoked `docker compose up` to start orchestrator, API and worker.

## Result
All containers reported **ready**. The file `logs/fluxi.log` contained no errors. A request to `curl http://localhost:8100/v1/models` returned the loaded models.

**Takeaway:** With up-to-date dependencies, a fresh Buildx cache and correct model paths, `bash scripts/fluxi.sh build` runs reliably on the Raspberry Pi.
