---
title: Fluxibri

summary: Overview and local preview instructions
updated: 2025-07-20
---

# Fluxibri

Fluxibri orchestrates lightweight language models on everyday hardware.
This README is the canonical reference for preparing, building and starting Fluxibri on Ubuntu amd64 and Raspberry Pi 5.
Detailed guides live in [docs/README.md](docs/README.md).
Browse the [Backlog Overview](docs/general/backlog.md#backlog-overview) to see what's next
and consult the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md)
when you run into issues.
See [docs/technical/guides/README.md](docs/technical/guides/README.md) for in-depth guides.

_A hummingbird perches on your desktop._ Start the [Desktop Docs Viewer](docs/technical/guides/Desktop_Viewer_Guide.md) to browse everything offline. It's the recommended way to explore the documentation without a local server.
Automated contributors must read [AGENTS.md](AGENTS.md) before making changes.

## Quickstart

_A swift wingbeat prepares your workspace._

--8<-- "docs/snippets/quickstart_commands.md"
For local clusters with self-signed certificates pass `--insecure` to the worker binaries.
Head over to [Dev Up Workflow](docs/technical/guides/Dev_Up_Workflow.md) for a detailed walkthrough. Quickstart already runs `mise settings add idiomatic_version_file_enable_tools python` so the version-file warning never chirps. Other helpers like `scripts/setup_llama_cpp.sh` and `scripts/install_go_local.sh` call the same command before continuing.
For a fully automated local setup simply run `bash scripts/quickstart.sh` after cloning. The helper installs all prerequisites, fetches submodules, pulls the latest `llama.cpp` revision and checks it via `go run ./cmd/check_llama_env`. When the check fails it advises rebuilding with `scripts/setup_llama_cpp.sh --force` before running the unit tests and launching the development stack. It now also creates `local_env/llama_env.sh` with the required CGO flags so subsequent builds link correctly. Existing Go installations are reused when they meet the required version and the Redis keyring is only added once. Set `FETCH_LATEST_LLAMA=0` to keep the pinned version.
Pass `--start-model-server` to run a tiny model server in the background during setup.
Run `git submodule sync --recursive` if you see path errors after switching branches.

Before launching the local stack ensure `ffmpeg` is installed and `BIG_MODEL_PATH` points to a real `.gguf` file.
Missing prerequisites lead to early failures in `fluxibri check` and the integration test `TestSmokeStartupShutdown`.
_Tiny wingbeats compile the library for you._ If you prefer manual control, initialise the submodule and build the bindings with:

```bash
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
## Updating
Run `scripts/update_llama.sh` to pull the latest pinned commit and rebuild `libllama.a`. The script also tidies `go.sum`.
```

`git submodule sync` refreshes the path from `.gitmodules` so no pathspec errors flutter in.

This step compiles the vendored sources under
`third_party/llama.cpp/build/<arch>` and installs a `llama.pc` file.
Verify that `libllama.a` and its ggml archives appear in this folder after the
run. Otherwise rerun the script with `--force`.
Export `PKG_CONFIG_PATH` as printed by the script so Go resolves all
CGO flags automatically. Manual `CGO_*` variables are no longer
required.

```bash
export PKG_CONFIG_PATH="third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
```

CI runners append the module path so pkg-config resolves bundled files:

```bash
export PKG_CONFIG_PATH="$(go env GOPATH)/pkg/mod/pkgconfig:$(pkg-config --variable pc_path pkg-config)"
```

Generate a reusable environment file and source it so every shell finds the
pkg-config data:

```bash
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
export BUILDX_BAKE_ENTITLEMENTS_FS=0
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

### Local build flags

All Go commands must enable the Llama backend. Use `CGO_ENABLED=1` and the `llama` build tag when building or testing locally:

```bash
CGO_ENABLED=1 go build -tags llama ./cmd/fluxibri
CGO_ENABLED=1 go test -tags llama ./...
```

### Troubleshooting failing tests

_A stuck hummingbird rarely finds missing nectar._ When `go test` aborts with `cannot find -llama` or `pkg-config` errors,
rebuild the bindings and export the pkg-config path:

```bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
export BUILDX_BAKE_ENTITLEMENTS_FS=0
```

Missing tools such as `ffmpeg`, `docker` or `pkg-config` also cause failures. Run `./fluxibri install --yes` or see
[Check Prerequisites](docs/technical/guides/Check_Prerequisites.md) for the full list.
Tests that depend on these tools use the `integration` build tag. Run them with `go test -tags integration ./...`.
If gRPC TLS errors appear, generate certificates with `scripts/setup_tls.sh` (see [Environment](docs/technical/guides/Environment.md#grpc-server)).

More CGO tips live in the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md#cgo-binding-issues).

### Redis connection issues

_A flurry of requests can overwhelm our tiny wings._ When Redis logs `pool timeout` errors during tests or heavy workloads, increase the pool size:

```bash
REDIS_POOL_SIZE=50
REDIS_POOL_TIMEOUT_MS=2000
```

Apply these settings in `.env` and restart the stack so each client picks up the new limits.

### Ubuntu amd64 build

_A bright hum guides you through the standard path._ The steps below prepare a fresh Ubuntu 22.04 system.

Install the prerequisites:

```bash
sudo apt update
sudo apt install -y \
  build-essential cmake git pkg-config golang-go \
  curl gh docker.io docker-buildx-plugin docker-compose-plugin \
  netcat-openbsd python3-pip
go install honnef.co/go/tools/cmd/staticcheck@latest
sudo mv ~/go/bin/staticcheck /usr/local/bin/
```

Clone the repository and build `llama.cpp`:

```bash
gh repo clone mfahsold/llm_local
cd llm_local
git submodule update --init --recursive third_party/llama.cpp
bash scripts/setup_llama_cpp.sh --arch amd64 --force
```

Export the environment variables so `pkg-config` resolves the amd64 archive:

```bash
export PKG_CONFIG_PATH="$HOME/llm_local/third_party/llama.cpp/build/amd64/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
export BUILDX_BAKE_ENTITLEMENTS_FS=0
```

Build the CLI and install it if desired:

```bash
CGO_ENABLED=1 go build -tags llama -o ./bin/fluxibri ./cmd/fluxibri
sudo install -m 755 ./bin/fluxibri /usr/local/bin/fluxibri
```

Set up the builder and verify the development stack:

```bash
docker buildx rm llmbuilder 2>/dev/null || true
docker buildx create --name llmbuilder \
  --driver docker-container --use --bootstrap \
  --driver-opt env.HOME="$HOME" --driver-opt network=host \
  --buildkitd-flags --allow-insecure-entitlement=network.host
docker buildx inspect llmbuilder --bootstrap
./bin/fluxibri check
./bin/fluxibri devstack --check   # ensure everything is set up correctly
./bin/fluxibri devstack --dry-run
./bin/fluxibri devstack --build-images
```

When all containers show **healthy** the machine is ready to serve.

### Raspberry Pi build

_A chirp leaps across architectures._
Follow these steps when working on a Raspberry Pi&nbsp;5 or any other ARM64 board.

Install the usual prerequisites:

```bash
sudo apt update
sudo apt install -y \
  build-essential cmake git pkg-config golang-go \
  gcc-aarch64-linux-gnu g++-aarch64-linux-gnu \
  curl gh docker.io docker-buildx-plugin docker-compose-plugin \
  netcat-openbsd python3-pip # redis-stack-server optional

# Redis runs in a container by default. Install `redis-stack-server` only
# when you want a local service.
go install honnef.co/go/tools/cmd/staticcheck@latest
sudo mv ~/go/bin/staticcheck /usr/local/bin/
# some distributions only provide `docker.io`; create a symlink so tools find `docker`
sudo ln -sf /usr/bin/docker.io /usr/bin/docker
# verify ffmpeg is available in PATH
which ffmpeg
```

_A tiny hum from the cache._ The compose file `docker-compose.redis.yml` mounts `redis.conf` for the
container and strips the `bind 127.0.0.1` line so Redis listens on all
interfaces. Adjust this file to tweak persistence or memory settings. The
`fluxibri` CLI now uses the same file and volume `redis_data` when starting a
temporary Redis container. It runs `redis-stack-server /redis.conf` directly so
custom options apply unchanged.
The container stores data under `/data` via the named volume `redis_data`.
Create it once with:

````bash
docker volume create redis_data
# Remove the volume when you want a pristine cache
docker volume rm redis_data

Start the service whenever you need Redis:

```bash
docker compose up -d redis
````

Clone the repository and build `llama.cpp`:

```bash
gh repo clone mfahsold/llm_local
cd llm_local
git submodule update --init --recursive third_party/llama.cpp
bash scripts/setup_llama_cpp.sh --arch arm64 --force
```

Export the environment variables so `pkg-config` resolves the ARM64 archive:

```bash
export PKG_CONFIG_PATH="$HOME/llm_local/third_party/llama.cpp/build/arm64/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
export BUILDX_BAKE_ENTITLEMENTS_FS=0
```

Then build the CLI and install it if desired:

```bash
CGO_ENABLED=1 go build -tags llama -o ./bin/fluxibri ./cmd/fluxibri
sudo install -m 755 ./bin/fluxibri /usr/local/bin/fluxibri
```

Set up the builder and verify the development stack:

```bash
docker buildx rm llmbuilder 2>/dev/null || true
docker buildx create --name llmbuilder \
  --driver docker-container --use --bootstrap \
  --driver-opt env.HOME="$HOME" --driver-opt network=host \
  --buildkitd-flags --allow-insecure-entitlement=network.host
docker buildx inspect llmbuilder --bootstrap
./bin/fluxibri check
./bin/fluxibri devstack --dry-run
./bin/fluxibri devstack --build-images
```

When all containers show **healthy** the Pi is ready to serve.

See [LlamaCPP Setup](docs/technical/guides/LlamaCPP_Setup.md) for more background on cross-compiling.

## Multi-Architecture Builds

_A hummingbird hovers across CPUs._ Run `fluxibri build -p linux/amd64` on x86_64 hosts and `fluxibri build -p linux/arm64` on ARM boards. For both at once execute `docker buildx bake --set '*.platform=linux/amd64,linux/arm64' --push`. See [Multi-Arch Registry Build](docs/technical/guides/MultiArch_Registry_Build.md) for the full workflow.

## FluxShare network storage

_One feeder keeps every model within reach._

The shared volume **FluxShare** lives under `/srv/fluxshare` and is exported via NFS or Samba.
Mount it on each node as `/mnt/fluxibri-models` and set `MODEL_CACHE_SERVER` accordingly.
Samba users expose the share as `[FluxShare]` in `smb.conf`.

Takeaway: ensure FluxShare is online before running `fluxibri devstack`.

## Monitoring

_Tiny pulses reveal the hummingbird's heartbeat._

Each service exposes Prometheus metrics when `PROM_PORT` is set. Browse `http://localhost:$PROM_PORT/metrics` in your browser. Integration tests override the variable with `PROM_PORT=0` to pick a free port automatically.
