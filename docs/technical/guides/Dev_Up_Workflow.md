---
title: Dev Up Workflow
summary: Robust steps to compile the CLI and launch the development stack.
updated: 2026-12-12
---

*A humble hummingbird ushers us in.*

# Dev Up Workflow

*A bold hummingbird charts the first flight.*

This guide summarises the initial build process for the Go stack and how to start
the services reliably. Bare‑Metal ist der Standard: wir bevorzugen einen bereits
laufenden System‑Redis (redis‑stack‑server). Quickstart erkennt das automatisch
und startet keinen Container, wenn auf dem Zielport ein PONG beantwortet wird. Falls
kein Dienst läuft, wird ein Container auf einem freien Port gestartet und `REDIS_PORT`
in `.env.local` persistiert. Die Befehle sind aus einem geteilten Snippet gezogen, damit jeder
Guide in Sync bleibt. Kopiere den Block unten oder führe ihn Schritt für Schritt aus.

--8<-- "../snippets/quickstart_commands.md"

*A quick chirp before takeoff.* Run `mise settings add idiomatic_version_file_enable_tools python` to silence the version-file warning or pass `"[]"` to disable idiomatic files entirely.

## Environment setup

*A careful hummingbird arranges its nest.*

```bash
cp .env.example .env
# edit MODEL_CACHE and HF_TOKEN
scripts/setup_llama_cpp.sh --arch amd64,arm64
./fluxibri model env --download
```

See [Environment](Environment.md) for the full variable table. You can override the worker backend explicitly during local runs:

```bash
fluxibri dev-up --backend bitnet   # CPU-first draft (requires -tags=bitnet when building)
fluxibri dev-up --backend llama    # GPU-first (default)
```

## Steps explained

1. **Fetch dependencies** – `scripts/install_go_local.sh` installs Go and builds
   `llama.cpp`. Run `go mod tidy` and `scripts/setup_llama_cpp.sh --arch amd64,arm64` to prepare the
   environment. When the `third_party/llama.cpp` directory is missing,
   `setup_llama_cpp.sh` now fetches the submodule automatically so a fresh clone
   compiles without extra steps.
2. **Sync submodules** – run `git submodule update --init --recursive third_party/llama.cpp`
   before any Docker build. CI jobs and custom scripts should call it explicitly;
   `scripts/quickstart.sh` also updates to the latest upstream commit unless
   `FETCH_LATEST_LLAMA=0`.
3. **Build the CLI** – `scripts/quickstart.sh` compiles the binary, checks `llama.cpp` with `go run ./cmd/check_llama_env` and then calls
   `fluxibri devstack --build`. If the environment check fails it prints a hint to run `scripts/setup_llama_cpp.sh --force`.
   Use `go build -tags llama -o fluxibri ./cmd/fluxibri` only for custom builds or cross‑compilation. Afterwards run
  `./fluxibri install --yes -v` to install dependencies and start the Redis Stack container with `scripts/start_redis_stack.sh` when needed.
4. **Install hooks and download models** – enable pre-commit, copy `.env` and
   fetch the sample model via `./fluxibri model env --download`.
   *Our hummingbird consults the cache before fetching anew.* `fluxibri devstack`
   first uses files under `${MODEL_CACHE}`. When `MODEL_CACHE_SERVER` is defined
   it mounts the share with `scripts/mount_model_cache.sh` and only offers to
   download weights when the paths remain empty.
5. **Build and start the stack** – run `bash scripts/setup_fluxibri.sh` to build the images and launch the services. Pass `--build-only` or `--runtime-only` to skip parts. After boot the CLI performs a one‑time `self-check` and logs whether Redis, Retriever and Orchestrator are reachable.
   When multiple architectures were built `check_prereqs` validates each set of libraries.
Subsequent runs can reuse the images with `./fluxibri up`.
   *Our hummingbird checks the toolbox before lifting off.* The
   [`ko` CLI](https://ko.build/install) must be present to build container
   images. Install it with `go install github.com/google/ko@latest` and ensure
   `$(go env GOPATH)/bin` is in your `PATH`. When missing, the command fails with
   `✗ 'ko' missing`. See [Go and ko Setup](Go_Ko_Setup.md) for a detailed guide.
6. **Run tests** – `CGO_ENABLED=1 go test -tags llama ./...` ensures the
   bindings work.
   Install `ffmpeg` via your package manager or bake it into the base Docker
   image so video-related tests pass. See [Environment](Environment.md) for
   details.

Failures often indicate that `llama.cpp` was not built or `CGO_LDFLAGS` are missing.
Re-run `scripts/setup_llama_cpp.sh --arch amd64,arm64` and `source local_env/llama_env.sh` if you
encounter linker errors. The sourced file sets `PKG_CONFIG_PATH` for the first
architecture in the list.

## Troubleshooting undefined symbols

*A watchful hummingbird listens for stray notes.*

When `go run ./cmd/check_llama_env` prints `undefined symbol` messages the
`llama.cpp` libraries are out of sync with your current toolchain. Rebuild them
with:

```bash
scripts/setup_llama_cpp.sh --arch amd64,arm64 --force
```

Run `source local_env/llama_env.sh` afterward so the updated paths apply.
`PKG_CONFIG_PATH` then points to the build directory for the first architecture.

**Takeaway:** Rebuilding the C libraries resolves most symbol errors.

**Takeaway:** Install Go once, build the CLI, fetch the models and then run
`make devstack` to start developing.
