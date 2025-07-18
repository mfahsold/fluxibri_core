---
title: Fluxibri

summary: Overview and local preview instructions
updated: 2026-11-28

---

# Fluxibri

Fluxibri orchestrates lightweight language models on everyday hardware.
All documentation lives in [docs/README.md](docs/README.md).
Browse the [Backlog Overview](docs/general/backlog.md#backlog-overview) to see what's next
and consult the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md)
when you run into issues.
See [docs/technical/guides/README.md](docs/technical/guides/README.md) for in-depth guides.

*A hummingbird perches on your desktop.* Start the [Desktop Docs Viewer](docs/technical/guides/Desktop_Viewer_Guide.md) to browse everything offline. It's the recommended way to explore the documentation without a local server.
Automated contributors must read [AGENTS.md](AGENTS.md) before making changes.

## Quickstart

*A swift wingbeat prepares your workspace.*

Head straight to [Dev Up Workflow](docs/technical/guides/Dev_Up_Workflow.md) for a fully
guided installation. It walks through cloning the repo, building
`llama.cpp`, running `./fluxibri install --yes` and starting the stack.
The page also links a copy‑and‑paste command list for convenience.
Run `mise settings add idiomatic_version_file_enable_tools python` to silence the version-file warning.
For a fully automated local setup simply run `bash scripts/quickstart.sh` after cloning. The helper installs all prerequisites, fetches submodules, builds `llama.cpp` and checks it via `go run ./cmd/check_llama_env`. When the check fails it advises rebuilding with `scripts/setup_llama_cpp.sh --force` before running the unit tests and launching the development stack.
*Tiny wingbeats compile the library for you.* If you prefer manual control, initialise the submodule and build the bindings with:

```bash
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
```
`git submodule sync` refreshes the path from `.gitmodules` so no pathspec errors flutter in.

This step compiles the vendored sources under
`third_party/llama.cpp/build/<arch>` and installs a `llama.pc` file.
Export `PKG_CONFIG_PATH` as printed by the script so Go resolves all
CGO flags automatically. Manual `CGO_*` variables are no longer
required.

```bash
export PKG_CONFIG_PATH="third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:$PKG_CONFIG_PATH"
```

Generate a reusable environment file and source it so every shell finds the
pkg-config data:

```bash
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

Verify the library with:

```bash
go run ./cmd/check_llama_env
```
When the command reports missing symbols, rebuild with `--force` and regenerate `llama_env.sh`.

Before running the unit tests verify the environment with:

```bash
make check-prereqs
```
This ensures the compiled libraries are available and the Redis Stack container is healthy.

### Troubleshooting failing tests

*A stuck hummingbird rarely finds missing nectar.* When `go test` aborts with `cannot find -llama` or `pkg-config` errors,
rebuild the bindings and export the pkg-config path:

```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:$PKG_CONFIG_PATH"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```

Missing tools such as `ffmpeg`, `docker` or `pkg-config` also cause failures. Run `./fluxibri install --yes` or see
[Check Prerequisites](docs/technical/guides/Check_Prerequisites.md) for the full list.

More CGO tips live in the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md#cgo-binding-issues).


### Raspberry Pi build

*A chirp leaps across architectures.*
When targeting Raspberry Pi&nbsp;5 or other ARM64 hardware follow the same steps as the
[LlamaCPP Setup](docs/technical/guides/LlamaCPP_Setup.md) guide:

```bash
cmake -B build/arm64 -DCMAKE_TOOLCHAIN_FILE=toolchain_arm64.cmake \
      -DGGML_K_QUANTS=ON ..
cmake --build build/arm64 --parallel $(nproc)
scripts/setup_llama_cpp.sh --arch arm64
export PKG_CONFIG_PATH="third_party/llama.cpp/build/arm64/install/lib/pkgconfig:$PKG_CONFIG_PATH"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
```
This copies the archive to `third_party/llama.cpp/build/arm64` and exposes the
pkg-config file for Go.

When building, running or testing with the native bindings enable CGO and pass
the `llama` build tag:

```bash
CGO_ENABLED=1 go test -tags llama ./...
CGO_ENABLED=1 go build -tags llama -o fluxibri ./cmd/fluxibri
CGO_ENABLED=1 go run -tags llama ./cmd/fluxibri --help
```

See [LlamaCPP Setup](docs/technical/guides/LlamaCPP_Setup.md) for details.

## FluxShare network storage

*One feeder keeps every model within reach.*

The shared volume **FluxShare** lives under `/srv/fluxshare` and is exported via NFS or Samba.
Mount it on each node as `/mnt/fluxibri-models` and set `MODEL_CACHE_SERVER` accordingly.
Samba users expose the share as `[FluxShare]` in `smb.conf`.

Takeaway: ensure FluxShare is online before running `fluxibri devstack`.
