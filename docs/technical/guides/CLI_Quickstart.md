---
title: CLI Quickstart
summary: Quick guide for using Fluxibri from the command line.
updated: 2026-11-18
---

# CLI Quickstart

This guide shows how to use **Fluxibri** from the command line. It targets developers who want to experiment with the orchestrator and workers.

_A nostalgic wingbeat:_ Use `fluxibri` as the primary CLI.
`fluxibri devstack` replaces the old `scripts/dev_stack.sh` helper.

If you already have container images available, you can skip most build steps.
See [Setup Options](Setup_Options.md) for a comparison of prebuilt versus source
build workflows.

## Requirements

- Go 1.24 or newer (Fluxibri generally tracks the latest stable release)
- [`ko`](https://ko.build) and Docker
- running `redis-stack-server` (local or networked). `./fluxibri up` starts the
  binary directly; install it on Ubuntu with `sudo apt install
redis-stack-server` or export `REDIS_SERVER_BIN` to the correct path.
  The installer adds the `packages.redis.io` repository automatically when the
  package isn't found. When
  you rely on Docker Compose, Redis is provided as its own container
  instead.

## Installation

_A gentle wingbeat gathers the tools._

Check your permissions so the installer can cache sudo credentials:

```bash
sudo -v
sudo -l
id -nG
```

```bash
./fluxibri install --yes        # add -v for details
cp .env.example .env  # adjust ports and paths if needed
mkdir -p "$MODEL_CACHE"  # ensure the cache path is writable
# `fluxibri install` creates "$HOME/fluxibri-models" automatically when MODEL_CACHE is unset.
# Example: mount a shared model directory
# sudo mount -t nfs4 raspi:/srv/fluxshare/models /mnt/fluxibri-models
# MODEL_CACHE=/mnt/fluxibri-models
# MODEL_CACHE="$HOME/Fluxibri_local"  # local path if not using NFS
# mkdir -p "$MODEL_CACHE"           # create the cache directory once
# Keeping the weights outside the repo avoids slow LFS scans.
# The `devstack` command loads this file automatically when present
# `fluxibri devstack --build` now downloads models and builds the llama library automatically.
# The commands below are only needed for advanced manual setups.
scripts/install_go_local.sh       # installs Go and builds llama.cpp
source local_env/llama_env.sh
./fluxibri builder setup     # create Buildx builder for multi-platform builds
./fluxibri model env --download   # fetches weights defined in .env
go run ./cmd/verify_models --check-architecture   # validate the weights, including the ONNX model
# ONNX models come with a matching .onnx.data file; the helper ensures the link even when the .onnx file already exists
```

If `docker info` still reports `permission denied` after the installer adds you to the `docker` group, run:

```bash
newgrp docker
```

or log out and back in. The CLI tries `newgrp docker -c 'docker info'` automatically when available and prints a hint when manual action is required.

Create the directory first so our hummingbird has a nest before fetching weights.

If you skip the installer both `fluxibri devstack --build` and `fluxibri up` exit with a clear message pointing to `fluxibri install --yes`.

Edit `.env` and set `SMALL_MODEL_REPO` to the Hugging Face repository for the
small worker model. Optionally define `BIG_MODEL_REPO` to fetch a larger model
for the big worker. The helper command `./fluxibri model env --download` reads these
variables to download the weights via HTTPS and place the files under
`SMALL_MODEL_PATH` and `BIG_MODEL_PATH`. See [Model
Download](Model_Download.md) for configuration details and consult
[models/README.md](https://github.com/mfahsold/llm_local/blob/main/models/README.md)
for disk and RAM estimates. For a deep dive into how `.env` is loaded and
overridden, see [Environment](Environment.md).

When the stack relies on a GPU-based llama server you can override the default model path
via `LLAMA_SERVER_MODEL`. The compose file loads `/models/llama-2-13b-chat.Q4_K_M.gguf`
when the variable is unset. Point it to any GGUF file to test alternative weights.

Tiny sensors check your GPU's heartbeat. If `nvidia-smi` is missing,
`./fluxibri` falls back to the CPU image `ghcr.io/ggml-org/llama.cpp:server`.
Override the container choice by exporting `LLAMA_SERVER_IMAGE` before running `fluxibri devstack`.

`./fluxibri model env --download` fetches the configured weights via HTTPS and resumes
interrupted downloads automatically.

To check which Go modules have newer releases available, run:

```bash
bash scripts/check_module_updates.sh
```

The helper requires `jq` and prints each module with its upgrade version.
Set `MODULE_UPDATE_EMAIL=you@example.com` to print a stub message that would
mail the list once an email service is wired up.

`setup_llama_cpp.sh` clones **llama.cpp** into `third_party/llama.cpp`
when the folder is missing and builds `libllama.a` via CMake. On subsequent
runs the script checks the current commit id and skips rebuilding unless the
submodule changed or you pass `--force`. This keeps development iterations
quick. `./fluxibri up` fails with `-lllama` errors when the archive is absent, so
rerun the script after cleaning the repository or after pulling a new upstream
revision.
Run `scripts/setup_llama_cpp.sh --force` to rebuild the binding if the helper skips the step but the library is missing.
The `devstack` command builds the library on demand and exports the required
`CGO_LDFLAGS` automatically. Run `scripts/setup_llama_cpp.sh -h` to see all
available options.

`setup_onnxruntime.sh` and `setup_redisearch.sh` follow the same pattern:
they reuse existing artifacts and only download new ones when invoked with
`--force`.

Run `fluxibri install --yes` to install Docker, Go and other packages. `-v` shows each command.
Both `fluxibri devstack --build` and `fluxibri up` run
`fluxibri check --strict` automatically. The helper reads `.env`,
ensures a compatible Go toolchain and builds the `llama.cpp` library when
missing so model paths are detected early.

If you just want to see Fluxibri in action without tweaking each
build step, combine everything with:

```bash
fluxibri devstack --build
```

Run the helper from the repository root so subsequent `exec` calls locate the script again. The helper relies on `docker compose`, so ensure the Compose plugin is installed. When you see `docker: 'compose' is not a docker command.`, install the `docker-compose-plugin` (or `docker-compose-v2` when the plugin package is unavailable) or update Docker Desktop.
Set `RUN_SMOKE_TESTS=1` to verify the stack automatically after startup:

```bash
RUN_SMOKE_TESTS=1 fluxibri devstack --build
```

`./fluxibri up` only starts the dev stack. It prints warnings for missing tools or models but continues so you can inspect the environment. Use `fluxibri devstack --build` when the stack hasn't been compiled yet – it builds all images, checks for required files in *strict* mode and finally calls `./fluxibri up`.
`fluxibri devstack --build` prints each executed command when you pass `-v`. Add `--trace` to store a full log under `logs/fluxi.log`. Without flags the helper only shows short English messages.


Stop the stack with `./fluxibri down`. The command keeps your BuildKit cache and Docker volumes intact.
Add `-v` for detailed output or `--prune-volumes` when you want to remove all volumes.
Use `./fluxibri deinstall` to wipe caches and reset Docker while keeping your models.

### Compile the CLI

_Tiny wings craft the command for you._ `fluxibri devstack --build` compiles the
helper binary automatically whenever it is missing. This is usually enough for
everyday usage. Rebuild the CLI manually only for advanced scenarios like cross
compilation or debugging:

If `./fluxibri` is missing, see the [Onboarding Overview](../../onboarding/README.md) for build instructions.


Run `./fluxibri` directly in the examples below.


### Shell completion

_Wings beat a hint toward speed._ Generate helper scripts for your shell with:

```bash
./fluxibri completion bash        # or zsh, fish, powershell
```

Place the output in your startup files so `fluxibri` commands auto-complete.

### View service logs

Tiny feathers flutter as the stack comes alive. Follow their trail with:

```bash
./fluxibri logs
```

The command tries `docker compose logs` first and falls back to `journalctl` when the services run under systemd. Exit with `Ctrl-C` once you've seen enough.

The services run via a small Go CLI. Build container images with
`ko` and start the stack from the repository root:

```bash
# override default port when 5000 is occupied
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
docker compose -f docker-compose.registry.yml up -d
# If the registry fails to start because port $REGISTRY_PORT is in use,
# stop the previous container with `docker ps` and `docker stop <id>` or
# choose a different free port:
#   export REGISTRY_PORT=5001
#   docker compose -f docker-compose.registry.yml up -d
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# "127.0.0.1:5000/llm" is valid, whereas "127.0.0.1:5000" causes
# a "repository can only contain" error.
ko build --bare --platform=linux/amd64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Building for arm64 requires a cross compiler such as
# `gcc-aarch64-linux-gnu`. Install it with
# `sudo apt install gcc-aarch64-linux-gnu` or run
# `scripts/install_cross_compiler.sh`.
ko build --bare --platform=linux/arm64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
 ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Alternatively `scripts/cross_compile.sh` can cross-compile all binaries
# manually when you need full control. It verifies the presence of `go`, the
# AArch64 toolchain and prepares the vendored `llama.cpp` sources if needed.

The Docker bake setup includes a `llama-build` stage that compiles `libllama.a`
only once. `worker_small` and `worker_big` pull the archive with
`COPY --from=llama-build` so BuildKit reuses the same layer across images.
From Buildx **0.11** onwards this stage defines `output = ["type=cacheonly"]` so
the default group pushes without complaints.

```

### Verify the cross compiler

Run the toolchain binaries to ensure they are available:

```bash
aarch64-linux-gnu-gcc -v
aarch64-linux-gnu-as --version
```

A quick manual build confirms that `cgo` uses the compiler:

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC=aarch64-linux-gnu-gcc \
  go build ./cmd/retriever
```

`scripts/build_everything.sh` prints a warning and skips the ARM build when the
compiler is missing.

```bash
fluxibri devstack
```

### Automatic model download

Silent wings beat fastest. Add `--auto-download` so the helper fetches missing weights without a question:

```bash
fluxibri devstack --auto-download
```

Takeaway: use this flag for unattended setups.

The helper stops any lingering services first via `scripts/cleanup_dev_stack.sh`
so the new stack starts with a clean slate. This cleanup script remains for edge cases when the Go helper cannot run.

If `ko` complains about an unknown `--bare` flag, install a newer
release via `go install github.com/google/ko@main` or fall back to
`scripts/build_everything.sh`. The helper script prepares the local registry,
builds all images with Docker Buildx and cleans up stale containers.

### Hermetic Dockerfiles

_Tiny wings shelter the source within the container._

All Go images copy the local `pkg` directory during build. Services that depend on gRPC also copy `proto` so the exact sources remain available offline. This keeps Docker builds reproducible and avoids fetching missing files from the network.

Takeaway: include `COPY pkg ./pkg` and, when protobufs are used, `COPY proto ./proto` in every Dockerfile.

### Build without a registry container

When you only need images locally, skip the registry service and use the
pseudo repository `ko.local`:

```bash
export KO_DOCKER_REPO=ko.local
ko build --bare \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
docker compose -f deploy/compose/docker-compose.yml up -d
```

`ko` must support the `--bare` flag; upgrade via
[Go and ko Setup](Go_Ko_Setup.md) if necessary.

## Start the services

To start all core components from a single terminal, run:

```bash
fluxibri devstack
```

Run `go version` beforehand to verify that the toolchain is available.
Install it via `sudo snap install go --classic` or
`scripts/install_go_local.sh` when the command fails.

`./fluxibri up` double-checks that `go` is on your `PATH` and aborts

`./fluxibri up` uses the `redis.conf` file in the project root by default. Set `REDIS_CONF=/path/to/redis.conf` to use a custom configuration. If you already run Redis elsewhere, set `REDIS_SKIP_START=1` so `./fluxibri up` merely waits for `REDIS_HOST` and `REDIS_PORT` to become reachable.
`REDIS_AUTO_PORT=1` starts Redis on the next free port when `REDIS_PORT` is occupied.
Set `REDIS_FORCE_FREE=1` to kill the process blocking `REDIS_PORT` before Redis starts.
When `./fluxibri up` changes the port this way, it passes `--port $REDIS_PORT` to `redis-stack-server`, so the command-line value always overrides the config file.
When the port is busy and `REDIS_AUTO_PORT` is unset, `./fluxibri up` automatically assumes an external instance and waits for it to respond.
`redis-stack-server` bundles common modules. Additional libraries in `REDIS_MODULES_DIR` are only loaded when using a plain `redis-server` binary.

This launches the orchestrator, workers and helper services in the background.

Stop them with `Ctrl-C`. If any containers or processes remain afterwards,
remove them while keeping cached layers with:

```bash
./fluxibri cleanup --skip-prune
# returns a non-zero code when cleanup fails
```

To speed up the small worker you can specify a thread count:

```bash
WORKER_THREADS=6 go run ./cmd/worker_small
```

You can also export `WORKER_THREADS=6` before running `./fluxibri up`.

### Using the gRPC Backchannel

The optional backchannel lets workers request extra context while they stream an
answer. Enable it by setting `ENABLE_BACKCHANNEL=true` before launching the
services:

```bash
ENABLE_BACKCHANNEL=true ./fluxibri up
# or when starting a single worker directly
ENABLE_BACKCHANNEL=true go run ./cmd/worker_small
```

See [Backchannel](../concepts/Backchannel.md) for details on the RPC protocol.

For cleaning up the Docker environment, use

```bash
./fluxibri cleanup --skip-prune --force
# the command now reports errors on failure
```

With `--prune-volumes` you can also remove orphaned volumes. Use `--profile <service>` to stop only specific containers. The subcommand is handy before building new images or after a `git pull`.
`./fluxibri down` now preserves BuildKit caches and Docker volumes by default. Use
`--prune-builder` to drop cached layers and `--prune-volumes` when you want a
fully clean environment. Add `--reset-repo` if the working tree should be reverted
via `reset_repo_keep_models.sh`. `./fluxibri deinstall` combines these flags
with `--reset-daemon` to remove all Docker data while keeping your models.
`--reset-daemon` wipes all Docker data including the rootless directory `~/.local/share/docker`.

## Test your first prompt

In a second terminal, send a prompt to the orchestrator and follow the response token by token:

```bash
./fluxibri prompt "Hello World"
```

Use `--stream` to print tokens as they arrive:

```bash
./fluxibri prompt "Write a haiku" --stream
```

## Naming Workshop

The creative workshop demonstrates small workers that comment on naming ideas.
It currently lives on the roadmap, so no direct CLI command exists yet.

## Build the context index

A well-fed hummingbird can recall every corner of your notes. Copy your `.txt` files into `context_builder/documents` or set `CTX_DOC_DIR` to a custom folder. You can also import an entire directory with:

```bash
go run ./cmd/import_documents /path/to/notes
```

After the documents are in place, build the retrieval index once:

```bash
go run ./cmd/context_builder
```

The API server and workers draw context from this index for all later prompts.
`fluxibri devstack` automatically seeds the folder with a few Fluxibri
notes when no documents are present so new contributors have something to index.
Pull requests should not modify these example files.

### Troubleshooting the retrieval index

When our tiny archivist forgets its map and the retriever logs `Unknown Index name`, rebuild the RediSearch schema:

```bash
go run ./cmd/setup_rs_index
```

Start the service again once the command succeeds.
Recent releases wait for Redis before creating the index automatically when you
run `devstack`. Older versions called the command too early and reported
`connection refused`.

## OpenAI-compatible API server

Once the stack is humming you can start a lightweight server that mirrors the OpenAI REST API via the CLI. `fluxibri` loads `.env` for you, so simply run:

```bash
./fluxibri api server
```

Metrics flow over `${PROM_PORT:-8000}`. Set a custom value when another service already uses the port before starting the server:

```bash
PROM_PORT=8200 ./fluxibri api server
```

The server listens on `${API_PORT:-8100}` and streams tokens over SSE when `stream: true`.
Try it with the new chat helper:

```bash
./fluxibri api chat "Hello" --stream
```

`fluxibri devstack --build` now fetches the llama.cpp sources and compiles the library



automatically. If you still hit `common.h` errors, run
`scripts/setup_llama_cpp.sh` manually before retrying.

For an overview of additional environment variables see
[Environment](Environment.md). The guide [Go and ko Setup](Go_Ko_Setup.md)
explains how to install the toolchain and configure cross compilation.
When you want to compare prebuilt images with local builds, consult
[Setup Options](Setup_Options.md). Our [Development Principles](Development_Principles.md)
describe why the scripts print detailed build steps.

## Script overview

_Old wings still flutter:_ Not every helper has migrated to the Go CLI yet.
The table below lists each script and whether an equivalent command exists.

| Script | Decision |
|-------|----------|
| benchmark_tokens.sh | Go command (cmd/benchmark_tokens) |
| bootstrap_worker_node.sh | keep (system setup) |
| build_everything.sh | replaced by fluxibri build |
| chaos_monkey.sh | Go command (cmd/chaos_monkey) |
| check_buildx_node.sh | keep |
| check_buildx_version.sh | keep |
| check_coverage_xml.sh | keep |
| check_front_matter.sh | keep |
| check_go_version.sh | keep |
| check_links.sh | keep |
| check_module_updates.sh | keep |
| check_rs_index.sh | keep |
| check_symlinks.sh | keep |
| cleanup_dev_stack.sh | replaced by fluxibri down/cleanup |
| cleanup_registry.sh | keep |
| collect_env_info.sh | keep |
| cross_compile.sh | keep |
| debug_compose.sh | replaced by fluxibri devstack |
| fetch_llama_cpp.sh | keep (used by model_setup) |
| git_cleanup_and_rebase.sh | keep |
| install_cross_compiler.sh | keep |
| install_go_local.sh | keep (used by CLI check) |
| mount_model_cache.sh | keep (used by CLI) |
| net_check.sh | keep |
| net_watch.sh | keep |
| nfs_heal.sh | keep |
| raspi_sync.sh | keep |
| repair_buildx_cache.sh | keep |
| reset_repo_keep_models.sh | keep |
| rotate_logs.sh | keep |
| run_doc_server.sh | keep |
| run_smoke_tests.sh | keep |
| run_vllm_benchmark.sh | keep |
| setup_buildx_builder.sh | replaced by `fluxibri builder setup` |
| setup_conky.sh | keep |
| setup_hf_cli.sh | keep |
| setup_llama_cpp.sh | keep |
| setup_mkdocs.sh | keep |
| setup_onnxruntime.sh | keep |
| setup_redisearch.sh | keep |
| setup_tls.sh | keep |
| sudo_prompt.sh | keep |
| test_fluxi_chain.sh | keep |
| wait_for_docker.sh | keep |

## Security scan with OSV-Scanner

Fluxibri provides a small wrapper around
[OSV-Scanner](https://github.com/google/osv-scanner) so you can check third-party dependencies for known vulnerabilities. Run the scanner from the
repository root:

Install the tool first if `osv-scanner` is missing:

```bash
go install github.com/google/osv-scanner/cmd/osv-scanner@latest
```

Then run the wrapper command:

```bash
go run ./cmd/osv_scan
```

The command uses the ignore list from `.osv-scanner.toml` and stores the
results under `osv-report.json`. Review that file to confirm no new issues were
found.

If you only need the bare essentials to spin up Fluxibri, start with the
following snippet. It mirrors the [Quickstart section](../../README.md#quickstart)
and pulls directly from `../snippets/quickstart_commands.md` so all guides stay consistent:


```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
go mod tidy                    # ensure all module dependencies are fetched
go version # ensure Go 1.24 or newer is available
scripts/install_go_local.sh    # installs Go, builds llama.cpp and writes local_env/llama_env.sh
source local_env/llama_env.sh    # load environment variables for llama.cpp
# see docs/technical/guides/LlamaCPP_Setup.md for troubleshooting
go build -o fluxibri ./cmd/fluxibri
./fluxibri install --yes
sudo apt install pre-commit || \
    pip install --user --break-system-packages pre-commit  # install the hooks helper
pre-commit install        # run once if you want the Git hooks
cp .env.example .env        # edit SMALL_MODEL_REPO to your Hugging Face repo
./fluxibri model env --download
./fluxibri devstack --build   # builds images and starts the stack
# rebuild the stack only after code changes; otherwise use 'fluxibri up'
# or add $PWD to PATH and run 'fluxibri devstack --build'
export CGO_ENABLED=1  # required for cgo-based libraries
go test ./...
```


---

For a structured list of all guides, see [Guides Overview](README.md).
