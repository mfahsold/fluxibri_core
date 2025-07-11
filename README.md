---
title: Fluxibri
summary: Overview and internal doc server instructions
updated: 2026-05-21
---

# Fluxibri

[![CI](https://github.com/mfahsold/llm_local/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/mfahsold/llm_local/actions/workflows/ci.yml)
[![Coverage](https://codecov.io/gh/mfahsold/llm_local/branch/main/graph/badge.svg)](https://codecov.io/gh/mfahsold/llm_local)

Fluxibri – Energy-aware AI. Local. Private. Renewable.
Cloudless by default, sustainable by design – Fluxibri runs locally on modest hardware without sacrificing features.

For the guiding metaphors behind this tone, see [Fluxibri Brand Vision](docs/business/marketing/Flux_Brand_Vision.md) and the [Writing Style Guide](docs/technical/guides/Writing_Style_Guide.md).

For branding context see the [Fluxibri Business Vision](docs/business/strategy/Fluxibri_Business_Vision.md).


The full documentation resides under [docs/README.md](docs/README.md) and is built with **MkDocs Material**. See `docs/technical/guides/README.md` for a list of all guides.
For a quick offline preview run the **internal doc server**:

```bash
scripts/run_internal_doc_server.sh
```
The helper detects when the `llama.cpp` local copy is missing and
automatically sets `GOWORK=off`. Pass it explicitly if you prefer:

```bash
GOWORK=off scripts/run_internal_doc_server.sh
```
Then browse to `http://127.0.0.1:8090/` (or the port printed by the server) and open any document via the sidebar.
The former WebAssembly tooltip preview has been removed for stability so the helper now just regenerates the index.
For a guided setup covering GitHub registration, VS Code installation and doc server dependencies, open `docs/onboarding/GitHub_VSCode_Setup.pdf`.

## Quickstart

*A single wingbeat and you're airborne.*

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
# ensure Go 1.24 or newer is installed
# (see docs/technical/guides/Go_Ko_Setup.md for options)
go version || sudo apt install -y golang-go
go build -o fluxibri ./cmd/fluxibri
./fluxibri install --yes  # install Docker, Go and friends
# requires an APT-based Linux system with sudo; install packages manually on other setups
# add --verbose for detailed output
./fluxibri builder setup             # join Buildx builder for multi-platform builds
# Buildx caches layers under $HOME/.cache/fluxibri/buildx by default; export
# CACHE_DIR=/path/to/cache before this step to pick another spot
                                            # see docs/technical/guides/Worker_Node_Setup.md
cp .env.example .env              # adjust model paths if needed
# The Go CLI loads `.env` automatically via `config.LoadAll()`
# from the `godotenv` library; you rarely need to `source` it manually.
mkdir -p "$MODEL_CACHE"  # ensure the cache path is writable
scripts/setup_llama_cpp.sh        # fetch and build libllama.a using all cores
# check that the header exists alongside the library
ls third_party/llama.cpp/ggml/include/ggml.h \
   third_party/llama.cpp/build/$(go env GOARCH)/libllama.a
# confirm the helper created these files; the first run needs internet access to clone llama.cpp
./fluxibri devstack               # start the stack
```
`./fluxibri devstack` starts the services directly without rebuilding.
Use `fluxibri` as the main command and invoke it directly.
The former wrappers `scripts/fluxi` and `scripts/install_prerequisites.sh` were removed; run `./fluxibri` directly.
Create the directory first so our hummingbird has a nest before fetching weights.
Run `./fluxibri install --yes` before the first build. `./fluxibri devstack` checks again and offers to rerun it if tools are missing.
For a deeper dive into multi-host builds see [Worker Node Setup](docs/technical/guides/Worker_Node_Setup.md).

`./fluxibri devstack` checks all prerequisites and downloads missing weights automatically.
The helper compiles the Go CLI, builds container images and starts the services in one step.

Example for community GGUF files:

```bash
export SMALL_MODEL_REPO=TKDKid1000/phi-1_5-GGUF
export SMALL_MODEL_PATH=${PHI3_PATH}/phi-1_5-Q4_K_M.gguf
```
Gemma‑3n powers the micro worker in the default setup.
If your machine lacks an NVIDIA GPU, set `LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server` before running `fluxibri devstack`. The default `server-cuda` image requires one.

Older `llama.cpp` snapshots reject the **Phi‑1.5** architecture. When the worker exits instantly,
switch to the ONNX backend or keep `LLAMA_SERVER_IMAGE` set so a llama-server handles the model.

Should the retriever complain about `FT.SEARCH` run `scripts/setup_redisearch.sh` and restart the stack.
`fluxibri devstack` now creates the `emb_idx` schema automatically once Redis is ready.

### Compose Model Path

*Our hummingbird returns to the same nest.*

`deploy/compose/docker-compose.yml` mounts `./models` into every container and
the environment variables from `.env.example` point `${MODEL_CACHE}` there.
Ensure your chosen GGUF file resides under this directory or adjust the volume
mapping when using a different location.

Stop the services with `./fluxibri down`. For advanced options see [CLI Quickstart](docs/technical/guides/CLI_Quickstart.md).
Remove leftover containers with:

```bash
./fluxibri cleanup --skip-prune
```
Add `--prune-volumes` for a thorough wipe.


Automated LLM agents must read [AGENTS.md](AGENTS.md) before proposing changes to ensure repository rules are followed.
See [docs/technical/guides/Documentation_Build.md](docs/technical/guides/Documentation_Build.md) for instructions on running the documentation server.
Run `scripts/setup_llama_cpp.sh` once after cloning. It automatically clones
`third_party/llama.cpp` and builds `libllama.a`.
Before running `go test`, ensure the script completed so the
`third_party/llama.cpp` directory and archive exist.
- `go test ./...` fails unless `scripts/setup_llama_cpp.sh` fetched `third_party/llama.cpp` and built `libllama.a`. See [docs/technical/tests/README.md](docs/technical/tests/README.md) for details.

Run `scripts/setup_llama_cpp.sh` once after cloning to fetch `third_party/llama.cpp` and build `libllama.a`. The script reuses an existing archive on later runs and rebuilds only when the llama.cpp revision changes or when invoked with `--force`.
If you encounter linker errors such as `could not determine what C.llama_free refers to`,
rebuild the archive with:

```bash
scripts/setup_llama_cpp.sh --force --verbose
```
The newer llama.cpp snapshots renamed `llama_init_from_file` to
`llama_load_model_from_file` and split the context creation into
`llama_new_context_with_model`. Rebuilding ensures the Go bindings match the C library.

When linking manually, remember that CGO_LDFLAGS is architecture-specific:

```bash
export CGO_LDFLAGS="-L$(pwd)/third_party/llama.cpp/build/$(go env GOARCH) -llama -pthread -lstdc++"
```

## Building llama.cpp

*A hummingbird only soars with sturdy wings.*

The helper `scripts/setup_llama_cpp.sh` also fetches the C library under `third_party/llama.cpp` and builds `libllama.a`. Tests rely on this folder. When it is absent `go test ./...` fails with missing package errors. Run the script to restore the library.
To keep the build as nimble as a hummingbird, the script now passes `-DLLAMA_BUILD_EXAMPLES=OFF` so the verbose examples are skipped and their warnings disappear.

## Running tests

*A graceful glide depends on firm wings.*

`go test ./...` fails with `llama.h: No such file or directory` when `third_party/llama.cpp` or `libllama.a` are missing. Build them once with the helper:

Run `scripts/setup_llama_cpp.sh` once after cloning to fetch `third_party/llama.cpp` and build `libllama.a`. The script reuses an existing archive on later runs and rebuilds only when the llama.cpp revision changes or when invoked with `--force`.
If you encounter linker errors such as `could not determine what C.llama_free refers to`,
rebuild the archive with:

```bash
scripts/setup_llama_cpp.sh --force --verbose
```
The newer llama.cpp snapshots renamed `llama_init_from_file` to
`llama_load_model_from_file` and split the context creation into
`llama_new_context_with_model`. Rebuilding ensures the Go bindings match the C library.

When linking manually, remember that CGO_LDFLAGS is architecture-specific:

```bash
export CGO_LDFLAGS="-L$(pwd)/third_party/llama.cpp/build/$(go env GOARCH) -llama -pthread -lstdc++"
```

## Mission & Scope

For the full business context, see the [Fluxibri Business Vision](docs/business/strategy/Fluxibri_Business_Vision.md).

Fluxibri democratizes advanced language models by packaging them into a lightweight stack that still delivers strong results on small hardware.
No on-device model training, no all-in-one "Auto-ML" toolkit.
Key metrics: <5 W idle on Raspberry Pi 5, <1 s streaming latency, aiming for 90 % test coverage (current line-rate 0.1657 ≈16.6%)

A quick glance at the [Fluxibri Business Vision](docs/business/strategy/Fluxibri_Business_Vision.md) sets the flight path for this mission.

Core principles:
- Cloudless first – every feature works offline; online services are optional.
 - Energy adaptivity – model routing and index rebuilds depend on renewable energy availability and battery status.
- Modular agent architecture – each part can start, crash and redeploy independently.
- Up‑to‑date dependencies – Fluxibri follows the latest stable library versions and only pins older releases when a new one breaks compatibility.
- JSON encoding uses [goccy/go-json](https://github.com/goccy/go-json) for faster serialization on Raspberry Pi devices.
- Planned compile-time DI via [Google Wire](https://github.com/google/wire) keeps startup lean. A starter injector lives in `cmd/orchestrator/wire.go`.
- Optional MP4 vector store via the experimental **Memvid** backend.
   Set `MEMVID_RS_BIN` to use the high-performance Rust version (based on
   [memvid-rs](https://github.com/AllenDang/memvid-rs), tagged v1.2.0). When set,
   both index builds and search queries delegate to this binary.

See [Memvid Vector Store](docs/technical/concepts/MemvidVectorStore.md) for details.
For instructions on linking Rust components into the Go stack, refer to the
[Rust Integration Guide](docs/technical/guides/Rust_Integration.md).

### Stack components
A nimble overview of the moving parts.
- **Orchestrator** – gRPC gateway managing the workers and Energy Manager.
- **Retriever** – Go service building a memory graph with Redis or Memvid.
- **Worker** – runs quantized models; choose small or large depending on power.
- **Energy Manager** – schedules heavy jobs based on PV output and battery state.
- **Web UI** – optional portal mirroring core CLI actions.
- **Token Manager** – *future feature* for trading surplus compute on the green marketplace.

When our hummingbird stretches its wings on a CPU-only machine, the stack tries
the `onnx` backend first. Ensure `SMALL_MODEL_PATH` and `ONNX_MODEL_PATH` point to real files—`ONNX_MODEL_PATH` defaults to `${MODEL_CACHE}/phi-3-mini-onnx/phi3-mini-4k-instruct-cpu-int4-rtn-block-32-acc-level-4.onnx`.
Run `go run ./cmd/verify_models --check-architecture` so the worker doesn't fail with `error loading model: ''`. The helper stores a `.sha256` file next to each model and only recomputes the digest when the timestamp changes, speeding up repeated runs. Set `FLUXIBRI_BACKEND=llama.cpp` to force the C library backend.
If you want to keep using the ONNX backend, install the system `onnxruntime`
packages (`apt-get install onnxruntime onnxruntime-dev`). The helper
`scripts/setup_onnxruntime.sh` handles this step and falls back to
`pip install --user --break-system-packages onnxruntime` when native packages are unavailable.
The helper reuses an existing `libonnxruntime.so` and only reinstalls when called
with `--force`.
`./fluxibri up` invokes the setup script automatically when the shared library is missing,
so end users rarely have to call it directly.
`./fluxibri dev-up` now
compiles helpers with `-tags=onnx` automatically when `FLUXIBRI_BACKEND=onnx`.
The `Service` interface now exposes `Close()` so each worker can cleanly release
resources when shutting down.
Each worker also accepts `--backend` to override the variable once.

For a step-by-step overview of how the helper scripts chain together, see [Fluxi Process](docs/technical/guides/Fluxi_Process.md).

To use the llama-server backend set `LLAMA_SERVER_ENDPOINT` to your server URL. Compose sets it to `http://llama_server:8080` by default. Add `FLUXIBRI_BACKEND=llama-server` to your `.env` or prefix the command.
`FLUXIBRI_BACKEND=llama-server ./fluxibri up` starts the stack without compiling the local C library.
Environment variables exported in your shell override values from `.env`, so prefixing commands works as expected.
If `.env` sets `FLUXIBRI_BACKEND=llama.cpp` the build script prints a reminder: set `FLUXIBRI_BACKEND=llama-server` to skip compiling the native bindings. Leaving the variable empty now defaults to the local `llama.cpp` backend.
Images are tagged with the current Git commit. The `fluxibri` alias uses the same tag when starting containers. If you encounter `fluxibri-base:latest not found` errors, export `TAG=$(git rev-parse --short HEAD)` and rebuild.
When Buildx reports `local cache importer requires either explicit digest`, run `bash scripts/repair_buildx_cache.sh` and retry the build. The helper now overwrites any existing `index.json` files and accepts `CACHE_DIR=/path/to/cache` when your caches live elsewhere.

An experimental web interface lives under `cmd/webui`. Launch it alongside the stack with `./fluxibri up --webui`. The helper falls back to `go run ./cmd/webui` when Docker is missing. This stub uses **fasthttp** and stays optional for now.
For API clients expecting OpenAI's schema, the new `cmd/api_server` exposes `/v1/chat/completions` and `/v1/embeddings` on `API_PORT` (default `8100`). It streams tokens via Server-Sent Events when `stream: true`. Start it with `ORCHESTRATOR_ADDR=localhost:9000 go run ./cmd/api_server` once the stack is up. If the build fails with `-lbinding` errors, run `scripts/setup_llama_cpp.sh` to fetch and compile the native library before retrying.


## Cross-Platform Builds

Hover across architectures with our tiny wings.
Use `xgo` to produce ARM64 binaries straight from an x86 host.
See [Xgo Cross Compile](docs/technical/guides/Xgo_Cross_Compile.md) for step-by-step instructions.
Now your laptop can build for Raspberry Pi without extra setup.
Tip: start the ARM emulator once via `docker run --rm --privileged tonistiigi/binfmt:latest` so
Docker transparently executes the resulting binaries.


For cluster deployments see [K3s Setup](docs/technical/guides/K3s_Setup.md) with example manifests.

## Roadmap & Open Source

The current roadmap and backlog live under [docs/general](docs/general/README.md) with the latest plans in [roadmap.md](docs/general/roadmap.md).
Business planning documents now reside in the ``docs/business`` folder alongside the technical guides.
The unified [Marketing_Playbook](docs/business/Marketing_Playbook.md) collects personas, competitor notes, naming ideas and support offers. Recent cleanup moved separate "Unique Selling Points" and logo notes into this playbook.
A short strategy for publishing a public subset as **Fluxibri Lite** appears in the [open source strategy](docs/business/marketing/Marketing_Playbook.md#open-source-strategy) section of the Marketing Playbook.
For the long-term horizon, see how our small wings aim high in the [Fluxibri Business Vision](docs/business/strategy/Fluxibri_Business_Vision.md).

## How to Contribute

We welcome pull requests and issue reports. See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## Support

For help or bug reports see [Support Workflow](docs/general/Support_Workflow.md). That document is the single source of truth for contacting the team.

## License

Fluxibri is released under the [Apache License 2.0](LICENSE). Third-party dependencies are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
