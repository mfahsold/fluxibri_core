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
Run `scripts/setup_redisearch.sh` when `redisearch.so` is missing so the
retriever can initialise correctly.
The page also links a copy‑and‑paste command list for convenience.
Run `mise settings add idiomatic_version_file_enable_tools python` to silence the version-file warning.
For a fully automated local setup simply run `bash scripts/quickstart.sh` after cloning. The helper installs all prerequisites, fetches submodules, builds `llama.cpp`, runs the unit tests and launches the development stack.
*Tiny wingbeats compile the library for you.* If you prefer manual control, initialise the submodule and build the bindings with:

```bash
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
```
`git submodule sync` refreshes the path from `.gitmodules` so no pathspec errors flutter in.

This step compiles the vendored sources under
`third_party/llama.cpp/build/<arch>`. Afterwards create a directory for
local environment files and export the CGO flags via `llama_flags`.
The Makefile also copies the archive to `build/libllama.a` so a
successful build survives repository resets. A failed build or
`make clean` removes the cached copy automatically.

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
This ensures the compiled libraries and `redisearch.so` are available.


### Raspberry Pi build

*A chirp leaps across architectures.*
To target Raspberry Pi 5 or other ARM64 hardware run:

```bash
scripts/setup_llama_cpp.sh --arch arm64
go run ./cmd/llama_flags > local_env/llama_env_arm64.sh
source local_env/llama_env_arm64.sh
```
This copies the archive to `third_party/llama.cpp/build/arm64` and exports matching flags.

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
