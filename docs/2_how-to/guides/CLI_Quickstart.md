---
title: "CLI Quickstart"
updated: 2026-01-09
---

*A humble hummingbird ushers us in.*

# CLI Quickstart

This guide shows how to use **Fluxibri** from the command line. It
targets developers who want to experiment with the orchestrator and
workers.

For a step‑by‑step installation see the [Complete Setup
Guide](../dev/Developer_Onboarding.md#6-deploy-to-kubernetes).

*A nostalgic wingbeat:* Use `fluxibri` as the primary CLI.
`fluxibri devstack` replaces the old `scripts/dev_stack.sh` helper.

If you already have container images available, you can skip most build
steps. See the [Complete Setup
Guide](../dev/Developer_Onboarding.md#2-github-tokens-pat--token-flow) for a comparison
of prebuilt versus source build workflows.

# # Migration notes (older commands)

To reduce confusion for users coming from older docs/scripts: -
`fluxibri devstack --build-images` → use `fluxibri devstack --build`. -
`fluxibri devstack --compose` → removed; use `fluxibri devstack` (and
`--build` when you need image builds). - `docker-compose …` (command) →
use `docker compose …` (plugin). File names like `docker-compose.yml`
remain unchanged. - `go run ./cmd/devstack` (legacy helper) → use
`fluxibri devstack`.

# # Requirements

-   Go 1.25 or newer (Fluxibri generally tracks the latest stable
    release)
-   [`ko`](https://ko.build) and Docker
-   running `redis/redis-stack-server` via Docker (recommended).
    `./fluxibri up` starts the container automatically. Installing
    `redis-stack-server` with `apt` is optional when you prefer a
    persistent host service. The helper adds the `packages.redis.io`
    repository when needed. Docker Compose always provides Redis as its
    own container.

# # Installation

*A gentle wingbeat gathers the tools.*

The full setup lives in [Dev Up Workflow](Dev_Up_Workflow.md). Run the
essentials:

--8\<-- "../snippets/quickstart_commands.md"

This compiles `llama.cpp` and starts all services at once. The helper
waits for the Redis container to become healthy via
`scripts/wait_for_redis.sh` before continuing. \### Compile the CLI

*Tiny wings craft the command for you.* `scripts/quickstart.sh` builds
the `fluxibri` binary and runs a light TUI preflight (installs
prerequisites, verifies the environment). Use `--preflight-stack-build`
to pre-build Docker images up front, or `--skip-preflight` to bypass
this step. The helper can still call `fluxibri devstack --build` in
scripted flows. The helper compiles the CLI automatically whenever the
binary is missing, so this is enough for most setups. Run
`go build -o fluxibri ./cmd/fluxibri` only when you need a custom build
or cross‑compilation. See the [Onboarding
Overview](../../onboarding/README.md) for manual build details. Add
`--start-model-server` to launch the demo server.

Tests: Quickstart runs fast "quick tests" by default (CGO off, library
focus). Use `--tests=smoke` to run smoke tests, or `--tests=all` for
both.

# ## One-Command Up

*A single hum threads the stack together.* Use this consolidated command
when you want Fluxibri to install prerequisites, ensure models, build
images, and start the Docker stack in one sweep.

``` bash
# 1) Point to your local registry (if using the included registry compose)
export REGISTRY=127.0.0.1:5050

# 2) Ensure models from .env or MODELS_FILE (optional flag validates GGUF headers)
fluxibri model ensure --verify-header

# 3) Build and start everything (prompts to install prerequisites if missing)
fluxibri up -v   # launches an interactive TUI menu by default
# Headless mode for CI/scripting:
# FLUXIBRI_NONINTERACTIVE=1 fluxibri up -v
# or: fluxibri up --non-interactive -v

# Distributed roles (controller/workers)
# Controller node:
fluxibri up --role controller -v
# Worker nodes (point to controller’s overlay IP, e.g., Tailscale):
fluxibri up --role workers --controller 100.64.0.10 -v
# env overrides also work:
# REDIS_URL=redis://100.64.0.10:6379/0 \
# LLAMA_SERVER_ENDPOINT=http://100.64.0.10:8080 \
# fluxibri up --role workers -v

# The 'up' command will:
# - run a prerequisite check and optionally 'fluxibri install --yes'
# - ensure configured models exist (download only when needed)
# - build images and start the compose stack using TAG=$(git rev-parse --short HEAD)
```

Takeaway: `fluxibri up` now guides you via a Bubble Tea TUI by default;
use the non-interactive flags when scripting deployments. Run
`./fluxibri` directly in the examples below. \### Shell completion

*Wings beat a hint toward speed.* Generate helper scripts for your shell
with:

`cat docs/snippets/quickstart_commands.md`

Place the output in your startup files so `fluxibri` commands
auto-complete.

# ## View service logs

Tiny feathers flutter as the stack comes alive. Follow their trail with:

``` bash
./fluxibri logs
```

The command tries `docker compose logs` first and falls back to
`journalctl` when the services run under systemd. Exit with `Ctrl-C`
once you've seen enough.

The services run via a small Go CLI. Build container images with `ko`
and start the stack from the repository root:

``` bash
# override default port when 5000 is occupied
export REGISTRY_HOST=127.0.0.1
export REGISTRY_PORT=5000
docker compose -f docker-compose.registry.yml up -d
# If the registry fails to start because port $REGISTRY_PORT is in use,
# stop the previous container with `docker ps` and `docker stop <id>` or
# choose a different free port:
# export REGISTRY_PORT=5001
# docker compose -f docker-compose.registry.yml up -d
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# "127.0.0.1:5000/llm" is valid, whereas "127.0.0.1:5000" causes
# a "repository can only contain" error.
```bash
docker buildx bake --set *.platform=linux/amd64,linux/arm64 --push
```

See [Multi-Arch Build](Multi_Arch_Build.md) for the detailed workflow.

The Docker bake setup includes a `llama-build` stage that compiles
`libllama.a` only once. `worker_small` and `worker_big` pull the archive
with `COPY --from=llama-build` so BuildKit reuses the same layer across
images. From Buildx **0.11** onwards this stage defines
`output = ["type=cacheonly"]` so the default group pushes without
complaints.


# ## Verify the cross compiler

    Run the toolchain binaries to ensure they are available:

    ```bash
    aarch64-linux-gnu-gcc -v
    aarch64-linux-gnu-as --version

A quick manual build confirms that `cgo` uses the compiler:

``` bash
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC=aarch64-linux-gnu-gcc \
  go build ./cmd/retriever
```

`scripts/build_everything.sh` prints a warning and skips the ARM build
when the compiler is missing.

``` bash
fluxibri devstack
```

The command waits for the `redis-stack` container to report a `healthy`
status before it returns.

The helper checks `${MODEL_CACHE}` for the model files before attempting
any download or mount via `${MODEL_CACHE_SERVER}`. The large worker only
wakes up after you uncomment `BIG_MODEL_PATH` in `.env`.

Small wings verify your build flags. When `CGO_CFLAGS` or `CGO_LDFLAGS`
are empty, `fluxibri devstack` runs `go run -C cmd/loadenv .` to
regenerate `cmd/loadenv/local_env/llama_env.sh` automatically and
sources that file. Set `FLUXIBRI_LOADENV_DIR` to override the helper
path.

# ## Automatic model download

Silent wings beat fastest. Add `--auto-download` so the helper fetches
missing weights without a question:

``` bash
fluxibri devstack --auto-download
```

Takeaway: use this flag for unattended setups.

The helper stops any lingering services first via
`scripts/cleanup_dev_stack.sh` so the new stack starts with a clean
slate. This cleanup script remains for edge cases when the Go helper
cannot run.

If `ko` complains about an unknown `--bare` flag, install a newer
release via `go install github.com/google/ko@main` or run
`fluxibri build`. The command wraps the legacy
`scripts/build_everything.sh`, prepares the local registry, builds all
images with Docker Buildx and cleans up stale containers.

# ## Hermetic Dockerfiles

*Tiny wings shelter the source within the container.*

All Go images copy the local `pkg` directory during build. Services that
depend on gRPC also copy `proto` so the exact sources remain available
offline. This keeps Docker builds reproducible and avoids fetching
missing files from the network.

Takeaway: include `COPY pkg ./pkg` and, when protobufs are used,
`COPY proto ./proto` in every Dockerfile.

# ## Build without a registry container

When you only need images locally, skip the registry service and use the
pseudo repository `ko.local`:

``` bash
export KO_DOCKER_REPO=ko.local
ko build --bare \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
docker compose -f deploy/compose/docker-compose.yml up -d
```

`ko` must support the `--bare` flag; upgrade via [Go and ko
Setup](Go_Ko_Setup.md) if necessary.

# # Start the services

# ## New essentials

-   Backend override: switch CPU/GPU backends quickly during local runs.

``` bash
# CPU-first BitNet draft (requires -tags=bitnet when building Go programs)
fluxibri devstack --backend bitnet --debug

# GPU-first LLaMA path (default)
fluxibri devstack --backend llama --debug
```

-   Health and E2E:

``` bash
# Verify Redis, Retriever (gRPC health) and Orchestrator (Ping)
fluxibri self-check

# Ask the orchestrator directly (quick demo)
fluxibri ask --timeout 60 "What are our GDPR retention periods?"
```

-   Energy policy helpers:

``` bash
# Set the orchestrator mode (eco | balanced | performance)
fluxibri energy mode --mode eco

# Update Honey Badger's global power budget (watts-like units)
fluxibri energy budget --set 180

# Wake a worker by MAC/IP via Orchestrator (Magic Packet)
fluxibri wol --mac AA:BB:CC:DD:EE:FF --ip 192.168.2.42
```

Takeaway: Use `--backend` to toggle CPU/GPU paths, `self-check` to
verify health, `energy budget` to steer Honey Badger and `ask` to
validate end-to-end locally.

To start all core components from a single terminal, run:

``` bash
fluxibri devstack
```

Run `go version` beforehand to verify that the toolchain is available.
Install it via `sudo snap install go --classic` or
`scripts/install_go_local.sh` when the command fails. The quickstart
script now checks the installed version first and skips the installation
when it already matches.

`./fluxibri up` double-checks that `go` is on your `PATH` and aborts

`./fluxibri up` uses the `redis.conf` file in the project root by
default. Set `REDIS_CONF=/path/to/redis.conf` to use a custom
configuration. When you override the path, ensure it is absolute or
prefixed with `./` so Docker mounts the file instead of creating a named
volume. If you already run Redis elsewhere, set `REDIS_SKIP_START=1` so
`./fluxibri up` merely waits for `REDIS_HOST` and `REDIS_PORT` to become
reachable. `REDIS_AUTO_PORT=1` starts Redis on the next free port when
`REDIS_PORT` is occupied. Set `REDIS_FORCE_FREE=1` to kill the process
blocking `REDIS_PORT` before Redis starts. When `./fluxibri up` changes
the port this way, it passes `--port $REDIS_PORT` to
`redis-stack-server`, so the command-line value always overrides the
config file. When the port is busy and `REDIS_AUTO_PORT` is unset,
`./fluxibri up` automatically assumes an external instance and waits for
it to respond. `redis-stack-server` bundles common modules. Additional
libraries in `REDIS_MODULES_DIR` are only loaded when using a plain
`redis-server` binary.

This launches the orchestrator, workers and helper services in the
background.

Stop them with `Ctrl-C`. If any containers or processes remain
afterwards, remove them while keeping cached layers with:

``` bash
./fluxibri cleanup --skip-prune
# returns a non-zero code when cleanup fails
```

To speed up the small worker you can specify a thread count:

``` bash
WORKER_THREADS=6 go run ./cmd/worker_small
```

You can also export `WORKER_THREADS=6` before running `./fluxibri up`.

# ## Using the gRPC Backchannel

The optional backchannel lets workers request extra context while they
stream an answer. Enable it by setting `ENABLE_BACKCHANNEL=true` before
launching the services:

``` bash
ENABLE_BACKCHANNEL=true ./fluxibri up
# or when starting a single worker directly
ENABLE_BACKCHANNEL=true go run ./cmd/worker_small
```

See [Backchannel](../concepts/Backchannel.md) for details on the RPC
protocol.

For cleaning up the Docker environment, use

``` bash
./fluxibri cleanup --skip-prune --force
# the command now reports errors on failure
```

With `--prune-volumes` you can also remove orphaned volumes. Use
`--profile <service>` to stop only specific containers. The subcommand
is handy before building new images or after a `git pull`.
`./fluxibri down` now preserves BuildKit caches and Docker volumes by
default. Use `--prune-builder` to drop cached layers and
`--prune-volumes` when you want a fully clean environment. Add
`--reset-repo` if the working tree should be reverted via
`reset_repo_keep_models.sh`. `./fluxibri deinstall` combines these flags
with `--reset-daemon` to remove all Docker data while keeping your
models. `--reset-daemon` wipes all Docker data including the rootless
directory `~/.local/share/docker`.

# # Test your first prompt

In a second terminal, send a prompt to the orchestrator and follow the
response token by token:

``` bash
./fluxibri prompt "Hello World"
```

Use `--stream` to print tokens as they arrive:

``` bash
./fluxibri prompt "Write a haiku" --stream
```

# # Naming Workshop

The creative workshop demonstrates small workers that comment on naming
ideas. It currently lives on the roadmap, so no direct CLI command
exists yet.

# # Build the context index

A well-fed hummingbird can recall every corner of your notes. Copy your
`.txt` files into `context_builder/documents` or set `CTX_DOC_DIR` to a
custom folder. You can also import an entire directory with:

``` bash
go run ./cmd/context_ingest /path/to/notes
```

After the documents are in place, build the retrieval index once:

``` bash
go run ./cmd/context_builder
```

The API server and workers draw context from this index for all later
prompts. `fluxibri devstack` automatically seeds the folder with a few
Fluxibri notes when no documents are present so new contributors have
something to index. Pull requests should not modify these example files.

# ## Troubleshooting the retrieval index

When our tiny archivist forgets its map and the retriever logs
`Unknown Index name`, rebuild the RediSearch schema:

``` bash
go run ./cmd/setup_rs_index
```

Start the service again once the command succeeds. Recent releases wait
for Redis before creating the index automatically when you run
`devstack`. Older versions called the command too early and reported
`connection refused`.

# # OpenAI-compatible API server

Once the stack is humming you can start a lightweight server that
mirrors the OpenAI REST API via the CLI. `fluxibri` loads `.env` for
you, so simply run:

``` bash
./fluxibri api server
```

Metrics flow over `${PROM_PORT:-8000}`. Set a custom value when another
service already uses the port before starting the server:

``` bash
PROM_PORT=8200 ./fluxibri api server
```

The server listens on `${API_PORT:-8100}` and streams tokens over SSE
when `stream: true`. Try it with the new chat helper:

``` bash
./fluxibri api chat "Hello" --stream
```

`fluxibri devstack --build` now fetches the llama.cpp sources and
compiles the library

automatically. If you still hit `common.h` errors, run
`scripts/setup_llama_cpp.sh` manually before retrying.

# ## Build the demo helpers

Two small tools showcase direct llama.cpp integration. Compile them with
the `llama` build tag so the bindings are active:

``` bash
go build -tags llama -o llama_runner ./cmd/llama_runner
go build -tags llama -o menu ./cmd/menu
```

For an overview of additional environment variables see
[Environment Variables](../../3_reference/Environment_Variables_Complete.md). The guide [Go and ko
Setup](Go_Ko_Setup.md) explains how to install the toolchain and
configure cross compilation. When you want to compare prebuilt images
with local builds, consult the [Complete Setup
Guide](../dev/Developer_Onboarding.md#2-github-tokens-pat--token-flow). Our [Development
Principles](Development_Principles.md) describe why the scripts print
detailed build steps.

# # Script overview

*Old wings still flutter:* Not every helper has migrated to the Go CLI
yet. The table below lists each script and whether an equivalent command
exists.

  Script                     Decision
  -------------------------- -----------------------------------
  benchmark_tokens.sh        Go command (cmd/benchmark_tokens)
  bootstrap_worker_node.sh   keep (system setup)
  build_everything.sh        replaced by fluxibri build
  chaos_monkey.sh            Go command (cmd/chaos_monkey)
  check_buildx_node.sh       keep
  check_buildx_version.sh    keep

> Scripts now live under `scripts/bootstrap/`, `scripts/build/`,
> `scripts/checks/`, `scripts/ops/`, and `scripts/extras/`. The wrappers
> listed here remain for backwards compatibility.

| check_coverage_xml.sh \| keep \|
| check_front_matter.sh \| keep \|
| check_go_version.sh \| keep \|
| check_links.sh \| keep \|
| check_module_updates.sh \| keep \|
| check_rs_index.sh \| keep \|
| check_symlinks.sh \| keep \|
| cleanup_dev_stack.sh \| replaced by fluxibri down/cleanup \|
| cleanup_registry.sh \| keep \|
| collect_env_info.sh \| keep \|
| cross_compile.sh \| keep \|
| debug_compose.sh \| replaced by fluxibri devstack \|
| fetch_llama_cpp.sh \| removed -- submodule provides sources \|
| git_cleanup_and_rebase.sh \| keep \|
| install_cross_compiler.sh \| keep \|
| install_go_local.sh \| keep (used by CLI check) \|
| mount_model_cache.sh \| keep (used by CLI) \|
| net_check.sh \| keep \|
| net_watch.sh \| keep \|
| nfs_heal.sh \| keep \|
| raspi_sync.sh \| keep \|
| repair_buildx_cache.sh \| keep \|
| reset_repo_keep_models.sh \| keep \|
| rotate_logs.sh \| keep \|
| run_doc_server.sh \| keep \|
| run_smoke_tests.sh \| keep \|
| run_vllm_benchmark.sh \| keep \|
| setup_buildx_builder.sh \| replaced by `fluxibri builder setup` \|
| setup_conky.sh \| keep \|
| setup_hf_cli.sh \| keep \|
| setup_llama_cpp.sh \| keep \|
| setup_mkdocs.sh \| keep \|
| setup_onnxruntime.sh \| keep \|
| setup_tls.sh \| keep \|
| sudo_prompt.sh \| keep \|
| test_fluxi_chain.sh \| keep \|
| wait_for_docker.sh \| keep \|

# # Security scan with OSV-Scanner

Fluxibri provides a small wrapper around
[OSV-Scanner](https://github.com/google/osv-scanner) so you can check
third-party dependencies for known vulnerabilities. Run the scanner from
the repository root:

Install the tool first if `osv-scanner` is missing:

``` bash
go install github.com/google/osv-scanner/cmd/osv-scanner@latest
```

Then run the wrapper command:

``` bash
go run ./cmd/osv_scan
```

The command uses the ignore list from `.osv-scanner.toml` and stores the
results under `osv-report.json`. Review that file to confirm no new
issues were found.

If you only need the bare essentials to spin up Fluxibri, start with the
following snippet. It mirrors the [Quickstart
section](../../1_tutorials/quickstart_tldr.md) and pulls directly from
`../snippets/quickstart_commands.md` so all guides stay consistent:

``` bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
git submodule sync --recursive
git submodule update --init --recursive third_party/llama.cpp
git submodule update --remote --recursive third_party/llama.cpp
cp .env.example .env
# edit MODEL_CACHE and HF_TOKEN if needed
set -o allexport; source .env; set +o allexport
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH:-}"
source local_env/llama_env.sh
HF_HUB_DOWNLOAD_TIMEOUT=900 bash scripts/quickstart.sh --start-model-server # set FETCH_LATEST_LLAMA=0 to skip submodule update; add --start-model-server to launch the demo server
```

Add `--start-model-server` to launch the demo server.
