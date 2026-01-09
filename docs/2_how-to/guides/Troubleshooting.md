---
title: "Troubleshooting"
summary: "Troubleshooting documentation for Fluxibri."
updated: 2025-12-19
---

# Troubleshooting

When a hummingbird wobbles mid-flight, we trace every feather. This
document collects typical issues encountered while building or running
Fluxibri. Each section lists symptoms, known fixes and links to other
guides.

# # Collecting environment info

When something fails, capture the environment first. All startup logs go
to `logs/fluxi.log`, so peek there when a step fails. When `fluxi`
detects a failed startup it automatically appends
`docker compose logs llama_server` to the same file. Run the helper
script (or simply `fluxibri env-info`) and attach the output when
reporting issues:

``` bash
bash scripts/collect_env_info.sh > env.txt
```

The file shows your Go, Docker and model path setup so others can
reproduce the problem. - **Quick check** -- if startup logs spew
multiple errors, ensure Redis can write to its data directory, verify
`REDIS_PORT` matches the running instance, set `HF_TOKEN` for private
model downloads and update `third_party/llama.cpp` via
`scripts/setup_llama_cpp.sh`. Workers now warn when `HF_TOKEN` is
missing or the RediSearch module is not loaded. - **Model sync fails**
-- verify your `HF_TOKEN` can read every repository listed under
`*_MODEL_REPO`. The orchestrator uses this token when `fluxibri pull`
runs in the background. - **Mise version warnings** -- run
`mise settings add idiomatic_version_file_enable_tools python` to keep
idiomatic files enabled or pass `"[]"` to disable them entirely.

# # Docker environment

-   **Images fail to build or push** → verify `REGISTRY_HOST` and
    `REGISTRY_PORT` and run `docker system prune -a` if the daemon is
    full.

-   **Permission denied** when executing `ko` → ensure your user belongs
    to the `docker` group and restart the shell.

    If the membership change does not take effect, log out or run
    `newgrp docker` once.

-   **Docker daemon not running** → on Linux with systemd run
    `sudo systemctl start docker`. On macOS or Windows start Docker
    Desktop manually.

-   **Buildx plugin missing** → install the `docker-buildx-plugin` (or
    `docker-buildx`) package when available or update Docker Desktop.

-   **Builder fails under `sudo`** → a hummingbird perched in `/root`
    loses its cache. Pass `--driver-opt env.HOME="$HOME"` to
    `docker buildx create` (or rely on `fluxibri builder setup`) so
    Buildx nests correctly when `sudo` resets `$HOME`.

-   **Verify `$HOME` before setup** → run `echo "$HOME"` and confirm it
    points to your user before calling `fluxibri builder setup`.

-   **HOME vanishes in scripts** → interactive shells export the
    variable, but build tools may skip your rc files. Check with
    `printenv HOME` and `echo "$HOME"`. Prefix non-interactive runs with
    `bash -lc` or source `~/.bash_profile` so the builder inherits the
    right path.

-   **Compose plugin missing** → install the `docker-compose-plugin`
    package or update Docker Desktop. Use `docker-compose-v2` only when
    the plugin package is unavailable. `fluxibri devstack --build` and
    `fluxibri up` call `docker compose`.

-   **Registry port already used** → set a different `REGISTRY_PORT`
    before starting the local registry.

-   **Ports 9000 or 9001 busy** → run `sudo lsof -i :9000` and
    `sudo lsof -i :9001` to identify the process. Stop it or set
    `ORCHESTRATOR_GRPC_PORT` and `RETRIEVER_PORT` to free ports before
    running `fluxibri up`. See the [Retriever guide](Retriever.md) for
    configuration hints.

-   **Connection refused on first startup** → `fluxibri devstack` now
    calls `go mod download` automatically. Wait for the modules to
    finish downloading or run the command manually before launching the
    stack.

-   **No space left on device** errors → check `docker system df` and
    prune unused images.

-   **NVIDIA runtime missing** → `fluxibri up` warns and switches
    `LLAMA_SERVER_IMAGE` to the CPU build
    `ghcr.io/ggml-org/llama.cpp:server`. Install the NVIDIA Container
    Toolkit to keep GPU acceleration.

-   **Redis warns `overcommit_memory is set to 0`** → snapshots may
    fail. Give the hummingbird more room:

``` bash
echo 'vm.overcommit_memory = 1' | sudo tee -a /etc/sysctl.conf
sudo sysctl -w vm.overcommit_memory=1
```

See [Environment Variables](../../3_reference/Environment_Variables_Complete.md#redis) for variable details. -
**`cc1: bad value 'armv8-a' for '-march='` during `llama-cpp-python`
build** → arm flags leaked into x86 builds. Pull the latest base image
or unset `CFLAGS`/`CXXFLAGS` when compiling on amd64. - **Odd container
behaviour** → run
`./fluxibri cleanup --force --prune-volumes --prune-builder --verbose`
to see each Docker command. The command exits non-zero on failure. Add
`--reset-daemon` to wipe `/var/lib/docker` completely. - **Test
container reuse** → integration tests reuse Docker containers. When
`Reuse: true` is enabled, set `TESTCONTAINERS_RYUK_DISABLED=1` (or
`TC_HOST`) so Ryuk stays out of the way. The tests now use 60 s timeouts
to detect stalled setups quickly. - **`.env` overrides test settings** →
`go test` may load `.env` in some packages. Set `NO_DOTENV=1` so
`config.Load()` and `config.LoadEnv()` ignore repo files and `t.Setenv`
values win. - **Unknown index name** → the context builder pushes to
`RS_INDEX_NAME` (default `emb_idx`). If `.env` changes this value, tests
still query `emb_idx` and fail. Set `NO_DOTENV=1` or
`RS_INDEX_NAME=emb_idx` during `go test`. - **Unexpected Redis address**
→ leftover `REDIS_RS_HOST`, `REDIS_RS_PORT` or `REDIS_URL` can misdirect
tests. Unset them or override the variables with `t.Setenv`. - **Run
tests with a clean environment** → `env -i PATH="$PATH" go test ./...`
avoids leaking host variables.

# # Networking issues

-   **Worker cannot reach the orchestrator** → check `ORCHESTRATOR_HOST`
    and port `9000` on both machines and ensure firewalls allow the
    traffic.

-   **Buildx node unreachable** → verify `tcp://<ip>:2375` with
    `nc -vz <ip> 2375` or run `scripts/check_buildx_node.sh <IP>`.

-   **Name resolution fails** → confirm mDNS works on your router or use
    the static IPs from `.env` and `infra/nodes.yaml`.

-   **error loading model: ''** → set `SMALL_MODEL_PATH` (and
    `BIG_MODEL_PATH` if used) to a valid GGUF file in your `.env`.

-   **SMALL_MODEL_PATH path '`<path>`{=html}' missing** → the file does
    not exist. Run `./fluxibri model env` to fetch the weights or fix
    the path in `.env`.

-   **fluxibri up aborts when models are missing** → the script now
    checks the paths from `.env` before starting Docker Compose.

-   **Models missing during startup** → both `fluxibri devstack --build`
    and `fluxibri devstack` call `./fluxibri model env` automatically
    when `SMALL_MODEL_PATH` or related files are absent.

-   **worker exits immediately** → ensure `SMALL_MODEL_PATH` or
    `BIG_MODEL_PATH` is configured; see [Environment Variables](../../3_reference/Environment_Variables_Complete.md).

-   **worker fails with Phi‑1.5** → rebuild the bindings with
    `scripts/setup_llama_cpp.sh` to pull the latest `llama.cpp` sources.

-   *Note:* the bindings do not yet recognise the `phi3` architecture.
    Use the ONNX backend or a llama-server in the meantime.

-   *Update:* the GGUF inspector now recognises `gemma3n` alongside
    `gemma`.

-   **unknown model architecture: 'phi2'** → set `LLAMA_CPP_REV` to a
    revision that still supports Phi‑2 and rerun
    `scripts/setup_llama_cpp.sh`. The script falls back to `master` when
    the revision is missing. Afterwards run mkdir -p local_env go run
    ./cmd/llama_flags \> local_env/llama_env.sh source
    local_env/llama_env.sh

-   **Phi‑1.5 ONNX file missing** → update `ONNX_MODEL_PATH` to
    `${MODEL_CACHE}/phi-1_5-onnx/phi-1_5-int4-rtnt-block-32.onnx` and
    rerun `./fluxibri model env` to fetch the weights. Ensure the
    accompanying `*.onnx.data` file resides next to the `.onnx` file.
    `devstack` now aborts early when the data file is missing.

-   **Phi‑1.5 ONNX models require past_key_values** → our ONNX backend
    now checks for `past_key_values.*` inputs and initializes them with
    zeros on the first run. Subsequent runs may provide actual state.

-   **"Not in a Git repository" during `./fluxibri model env`** → the
    target directory was created manually. Remove the existing folder
    under `${MODEL_CACHE}` and rerun the command to download the weights
    again.

-   **`fluxibri model env` prints usage** → build the CLI and run
    `./fluxibri model env` instead. \## Go and Buildx setup

-   **`ko` or `go` missing** → check your `PATH` and follow [Go and ko
    Setup](Go_Ko_Setup.md).

-   **Buildx cannot reach worker nodes** → ensure Docker listens on
    `tcp://0.0.0.0:2375` and the firewall allows access.
    `bash scripts/check_buildx_node.sh <IP>` tests the connectivity.

-   **No active builder** → run
    `docker buildx create --use --driver-opt env.HOME="$HOME" --driver-opt network=host --name llmbuilder`
    and repeat the build.

-   **Push to 127.0.0.1 fails** → ensure the builder uses `network=host`
    or recreate it with the command above.

-   **`illegal instruction` at startup** → mismatched CPU flags in the
    binary can crash on another architecture. Rebuild with the correct
    `-march` or disable SIMD. When cross-compiling `llama.cpp`, set
    `LLAMA_NO_SIMD=1` to omit AVX2 instructions.

# # Buildx cache troubleshooting

When the cache grows unruly, the hummingbird tidies each twig. Check
these items before rebuilding:

-   `docker buildx inspect llmbuilder` lists the active node.

-   `.buildx-cache/*` is owned by your user and writable.

-   Pass `--builder llmbuilder` or run `docker buildx use llmbuilder` so
    every command shares the same cache.

-   `./fluxibri down --prune-builder` wipes the caches and forces a full
    rebuild.

-   **`target llama-build: local cache importer requires either explicit digest`**
    → remove `CACHE_DIR/llama-build/index.json` and rerun
    `fluxibri build`. The script now writes a minimal stub so the first
    build succeeds. The same trick applies when Buildx fails with
    `target orchestrator: local cache importer requires either explicit digest`
    -- delete the offending `index.json` and retry.

-   `scripts/repair_buildx_cache.sh` scans all cache directories and
    recreates the stub `index.json` files automatically. Run this helper
    when builds fail with cache importer errors.

-   `fluxibri build` now calls the repair helper right before

    `docker buildx bake` so repeated failures are less likely. Both
    `fluxibri build` and `fluxibri devstack --build` export
    `BUILDX_BAKE_ENTITLEMENTS_FS=0` when the variable is unset so Buildx
    may mount the cache directories. Buildx 0.20 tightened the default
    filesystem checks. Without an explicit entitlement the build aborts
    with
    `failed to solve: filesystem entitlements are required for <path>`.
    Set `BUILDX_BAKE_ENTITLEMENTS_FS=0` or pass
    `docker buildx bake --allow=fs=<path>` for each cache mount to grant
    access.

**Takeaway:** consistent permissions and builder names keep Buildx from
flapping aimlessly. \## Vendored dependencies

-   **Missing headers or compilation errors** → fetch the vendored
    library:

``` bash
git submodule deinit -f third_party/llama.cpp
rm -rf .git/modules/third_party/llama.cpp
git rm -f third_party/llama.cpp
git submodule add https://github.com/ggerganov/llama.cpp.git third_party/llama.cpp
git config -f .gitmodules submodule.third_party/llama.cpp.branch master
git submodule sync third_party/llama.cpp
git submodule update --init --remote third_party/llama.cpp
git clean -xfd -e third_party/llama.cpp/
```

-   **`pathspec` errors when running `setup_llama_cpp.sh`** → the
    directory lacks the required sources. Run
    `git submodule sync third_party/llama.cpp` and then
    `git submodule update --init --remote third_party/llama.cpp` before
    rerunning the script.

-   **Repeated download logs** during `setup_llama_cpp.sh` → network
    hiccups may leave partial files. Clean the folder with
    `git clean -xfd third_party/llama.cpp` and run the command again.

-   **403 during clone** → network access to GitHub is blocked. Ensure
    `third_party/llama.cpp` exists and rerun
    `scripts/setup_llama_cpp.sh`.

-   **`llama.cpp` folder missing** → run the sequence above to recreate
    the submodule before rerunning the setup script.

-   **Makefile errors like `Keine Regel, um`clean`zu erstellen`** → the
    sources were not downloaded correctly. Run:

``` bash
git submodule update --init --remote third_party/llama.cpp
scripts/setup_llama_cpp.sh --verbose
```

to rebuild the bindings.

# # Push rejected after submodule update

*A startled flap warns that the branch moved on.*

When `git push` reports:

    hint: Updates were rejected because the remote contains work that you do
    hint: not have locally.

Fetch the latest commits and rebase or merge:

``` bash
git fetch origin
git rebase origin/main  # or git merge origin/main
```

Resolve conflicts with `git status` and `git rebase --continue`.
Afterward push again:

``` bash
git push origin main
```

For submodules commit and push inside `third_party/llama.cpp` first,
then update the pointer in the main repository:

``` bash
cd third_party/llama.cpp
git add .
git commit -m "Describe changes"
git push origin HEAD
cd ../..

git add third_party/llama.cpp
git commit -m "Update llama.cpp submodule"
git push
```

**Takeaway:** integrate remote changes before updating the submodule
pointer. \## CGO binding issues - **`-lllama` not found** when running
`fluxibri up` or building workers → compile the C++ library:
`bash   scripts/setup_llama_cpp.sh` The script compiles `libllama.a`
from `third_party/llama.cpp`. Use `--arch` to specify targets or run
`scripts/build/build_llama_examples.sh` for the bundled demo tools. The
library is rebuilt automatically when missing. Export the CGO flags for
linking in three steps:

``` bash
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
echo "$CGO_LDFLAGS"
```

Example output should contain the absolute path to `libllama.a` and the
additional ggml archives:

``` text
  -L/workspace/fluxibri_core/third_party/llama.cpp/build/amd64 -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++
```

# ## Build or tests appear idle

*A restless hum hints at missing nectar.*

When `go build` or `go test` finishes instantly or shows no CPU usage,
the native library or CGO flags are likely absent. Run the following
commands to rebuild the bindings and export the environment:

``` bash
 git submodule update --init --remote third_party/llama.cpp
 bash scripts/setup_llama_cpp.sh
 mkdir -p local_env
 go run ./cmd/llama_flags > local_env/llama_env.sh
 source local_env/llama_env.sh
 CGO_ENABLED=1 go test -v ./...
```

Use `strace go build -x` to diagnose lingering stalls.

**Takeaway:** compile `llama.cpp` and load the CGO flags before
building. \### `CGO_CXXFLAGS` unset after rebuilding llama

*A misaligned feather causes the wingbeat to stall.*

When `go test ./cmd/fluxibri` or the quickstart health checks fail with
messages such as
`CGO_CXXFLAGS unset; regenerate local_env/llama_env.sh via scripts/setup_llama_cpp.sh --force`,
the `local_env/llama_env.sh` file was overwritten without the
include/library flags. This can happen after running
`scripts/setup_llama_cpp.sh --force` when `pkg-config` cannot resolve
`llama.pc`.

Fix the environment and regenerate the file:

``` bash
PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/$(go env GOARCH)/install/lib/pkgconfig:${PKG_CONFIG_PATH}" \
  go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
env | grep CGO_
```

Ensure the printed `CGO_CFLAGS` and `CGO_LDFLAGS` contain `-I`/`-L`
entries pointing at the `third_party/llama.cpp/build/<arch>/install`
tree. If they are still empty, re-run
`scripts/setup_llama_cpp.sh --force --arch $(go env GOARCH)` to rebuild
the archives and then repeat the commands above. Quickstart now surfaces
an error when the regenerated file is empty, so re-run
`scripts/quickstart.sh --build-only` once the flags look correct. \###
Linking multiple ggml archives

*A nimble hummer gathers twigs from several branches before weaving its
nest.*

`llama.cpp` now splits CPU functions into three `ggml` archives. Set
`CGO_LDFLAGS` so the Go linker includes them all:

``` bash
export CGO_LDFLAGS="-L${LLAMA_BUILD}/amd64 \
  -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a \
  -lcurl -lm -pthread -lstdc++"
```

-   **`undefined reference to 'ggml_*'`** -- the static library wasn't
    built. Use `nm -u libllama.a` to check for missing symbols. Then
    follow the [Debugging unresolved ggml
    symbols](../../../archive/docs/LlamaCPP_Setup_2025-12-19.md#debugging-unresolved-ggml-symbols)
    section and reload the environment: Run the setup and reload the
    environment:

    ``` bash
    scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
    mkdir -p local_env
    go run ./cmd/llama_flags > local_env/llama_env.sh
    source local_env/llama_env.sh
    ```

    The last line defines `CGO_LDFLAGS` so the linker finds `libllama.a`
    and the required `ggml` archives.

-   **`ggml_backend_cpu_repack_buffer_type` not found** -- the symbol is
    missing in both `libggml-cpu.a` and `libllama.a`. Rebuild with
    `scripts/setup_llama_cpp.sh --force` and reload
    `local_env/llama_env.sh`. See [LlamaCPP Setup](../../../archive/docs/LlamaCPP_Setup_2025-12-19.md)
    for the full sequence.

-   **`quantize_row_*` not found** -- the library was built without
    k-quants. `scripts/check_llama_env.sh` reports the same. Verify with

    ``` bash
    nm -g third_party/llama.cpp/build/$(go env GOARCH)/libllama.a | \
      grep "[TW] .*quantize_row_q4_0"
    ```

    If nothing prints, rebuild with `scripts/setup_llama_cpp.sh --force`
    to enable `-DGGML_K_QUANTS=ON` and reload `local_env/llama_env.sh`.

-   **`nm` exits with code 1 but prints nothing** -- like a silent
    wingbeat, this just means no undefined symbols exist. The helper now
    gathers definitions from `libllama.a`, `libggml-cpu.a`, `libggml.a`
    and `libggml-base.a` and compares them with every undefined entry.
    Symbols missing from this union cause the verification to fail.

-   **`quantize_row_*` not found** -- the library was built without
    k‑quant support. `scripts/check_llama_env.sh` reports the same.
    Verify with

    ``` bash
    nm -g third_party/llama.cpp/build/$(go env GOARCH)/libllama.a | \
      grep "[TW] .*quantize_row_q4_0"
    ```

    If the command prints nothing, rebuild with
    `scripts/setup_llama_cpp.sh --force` to enable `-DGGML_K_QUANTS=ON`
    and reload `local_env/llama_env.sh`.

-   **`libllama.a` missing after setup** -- verify
    `third_party/llama.cpp/build/<arch>/install/lib/libllama.a` exists.
    If not, rerun `scripts/setup_llama_cpp.sh` and reload the
    environment with
    `go run ./cmd/llama_flags && source local_env/llama_env.sh` as
    above.

-   **`libcurl headers missing`** -- run `./fluxibri install --yes` to
    install `libcurl4-openssl-dev`. Without it the setup aborts with the
    message above and CMake fails with `Could NOT find CURL`.

-   **`undefined reference to 'GOMP_barrier'`** -- the linker was called
    without OpenMP enabled. `setup_llama_cpp.sh` and the Makefile now
    build with OpenMP support. If you compile manually, add
    `-fopenmp -lgomp` to `CGO_LDFLAGS`:

``` bash
export CGO_CFLAGS="-I$(pwd)/third_party/llama.cpp -fopenmp"
export CGO_LDFLAGS="-L$(pwd)/third_party/llama.cpp/build/$(go env GOARCH) -fopenmp -lgomp"
```

-   **Missing struct fields after setup** -- certain compile flags
    vanish after setup. After running `scripts/setup_llama_cpp.sh`, load
    them with:

    ``` bash
    mkdir -p local_env
    go run ./cmd/llama_flags > local_env/llama_env.sh
    source local_env/llama_env.sh
    ```

    This defines `CGO_CFLAGS` and `CGO_LDFLAGS`. If the build still
    fails, your `llama.cpp` checkout may be outdated---rerun
    `scripts/setup_llama_cpp.sh` to refresh the sources.

-   **`common.h` not found** → missing llama.cpp headers. Run
    `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)` and then
    regenerate `local_env/llama_env.sh` via `go run ./cmd/llama_flags`.

-   **`devstack` fails** and complains about a missing `libllama.a` →
    your network connection was interrupted during `setup_llama_cpp.sh`.
    After fixing the issue, rerun `scripts/setup_llama_cpp.sh --verbose`
    and start the setup again.

-   **`fluxibri up` aborts with `libllama.a` missing** → run
    `scripts/setup_llama_cpp.sh --force` to rebuild the library before
    starting the retriever.

-   **`redis-stack-server` missing** → start the
    `redis/redis-stack-server` container or set `REDIS_SERVER_BIN` to
    your local binary so `fluxibri up` can launch it. `REDIS_SERVER_BIN`
    to the full path of your local binary so `fluxibri up` can start the
    service automatically.

-   **`redis-stack` container unhealthy** → the health check may fail if
    `redis-cli` is not installed inside the container. Inspect the logs
    with `docker logs redis-stack` and verify that port `6379` is
    available. Use `scripts/wait_for_redis.sh` to poll `docker inspect`
    until the container reports `healthy`. You can also start a fresh
    container with the official `redis:7-alpine` image to test the
    health check manually.

-   **Prerequisite checker shows logs** → `scripts/check_prereqs.sh` now
    prints `docker inspect` details and the last twenty log lines when
    the container is missing or unhealthy. Pass `--quiet` to hide this
    output.

-   **`redis-stack` container unhealthy** → the prerequisite checker now
    prints the last health status and recent logs when the container
    doesn't pass its health check. Inspect the logs with
    `docker logs redis-stack` and verify that port `6379` is available.
    Use `scripts/wait_for_redis.sh` to poll `docker inspect` until the
    container reports `healthy`. You can also start a fresh container
    with the official `redis:7-alpine` image to test the health check
    manually.

-   **`grep: /redis.conf: Is a directory`** → Docker mounted a leftover
    volume instead of the local file. `scripts/start_redis_stack.sh` now
    aborts when `REDIS_CONF` points to a directory. Remove the container
    via `docker rm -f redis-stack` and delete the volume with
    `docker volume rm redis.conf` before running the script again.

-   **Local Redis service** → when the container `$REDIS_CONTAINER_NAME`
    isn't found, the prerequisite checker now calls
    `redis-cli PING $REDIS_HOST:$REDIS_PORT`. Only if this ping fails
    does the command abort.

-   **Repository URL unreachable** → verify network access and run
    `git remote -v` to confirm the correct origin.

# # Document index

Refer to [Documentation
Structure](../../Documentation_Structure.md#document-index) when the
pre-commit hook complains about an outdated `docs_index.json`.

# # RediSearch index

`unknown index name` during retrieval means the RediSearch schema was
not created. Start the stack once so Redis is running and then run:

``` bash
go run ./cmd/setup_rs_index
```

Run `scripts/check_rs_index.sh` after the stack is up to confirm the
`emb_idx` schema:

``` bash
scripts/check_rs_index.sh
```

The index contains a `text` field of type `TEXT` and a `content` vector
field (`HNSW`, `FLOAT32`, `DIM 384`). Recreate the schema if your
database uses an older layout.

`devstack` previously attempted this step before Redis was ready,
logging a connection error. Rebuilding the index after startup fixes
empty `[CONTEXT]` blocks.

**Takeaway:** verify the index exists whenever retrieval fails.

# # Retriever not listening

*A silent perch leaves our hummingbird waiting.*

When `grpcurl` or the orchestrator report `connection refused` on port
`9001` the retriever likely failed to start. Check that `RETRIEVER_PORT`
is free:

``` bash
sudo lsof -i :9001
```

If nothing prints, run the binary directly to verify it listens:

``` bash
go run ./cmd/retriever
```

Use `fluxibri dev-up --debug` to capture retriever logs when
troubleshooting repeated failures.

**Takeaway:** ensure the port is unused and the retriever starts cleanly
before investigating other issues.

# # Empty context

The Go context builder performs only substring matches. If your question
uses different wording the retriever returns nothing and the prompt
shows an empty `[CONTEXT]` section. The orchestrator now tries to
translate foreign questions into English before a second lookup, which
is necessary because the index is largely English-based. Disable this
retry via `--translate=false` when calling `fluxibri prompt`. The
translation step uses the gtranslate package and requires network
access; if it fails the original query is used. **Takeaway:** phrase
queries like the source documents until embedding search arrives.

# # Git LFS

-   **Slow clone due to large LFS objects** → clone with
    `GIT_LFS_SKIP_SMUDGE=1` and fetch the required weights later via
    `git lfs fetch -I "models/phi-3*"`.
-   **Many `git-lfs` processes** → editors like VS Code poll
    `git lfs status` in the background. Disable the Git extension
    temporarily to reduce load.
-   **Progress logger errors** → set
    `GIT_LFS_PROGRESS=/tmp/lfs.progress` and watch it with
    `tail -f /tmp/lfs.progress`.
-   **Growing cache** → run `git lfs prune --verify-remote --force` and
    lower CPU usage with
    `git config --global lfs.concurrenttransfers 2`.

See [Git LFS Tips](Git_LFS_Tips.md) for additional commands and
explanations.

# # Reset everything

`fluxibri down` now keeps both the BuildKit cache and existing Docker
volumes. This speeds up future builds but leaves several gigabytes on
disk. Run the following sequence when you truly need a clean slate:

To return to a clean slate run all steps in order:

``` bash
./fluxibri cleanup --force --prune-volumes --prune-builder --verbose
# cleans up and reports errors
rm -rf .venv
git restore third_party/llama.cpp  # optional
bash scripts/reset_repo_keep_models.sh
```

Add `--verbose` or set `VERBOSE=1` to print each git command during
cleanup:

``` bash
bash scripts/reset_repo_keep_models.sh --verbose
```

> **Warning**: `scripts/reset_repo_keep_models.sh` runs
> `git reset --hard` on line 8, reverting tracked files. The script now
> backs up and restores `.env` automatically, but keep your own copy if
> you have local changes.

This sequence removes all containers and build caches, recreates the
Python environment and restores the `llama.cpp` folder. The helper
script cleans untracked files while keeping the `models/` directory so
the next build starts from a pristine checkout. Ensure the submodule is
present with
`git submodule update --init --remote third_party/llama.cpp` before
running the script. If the clone step fails with "local changes would be
overwritten" you may have a stale module in `.git/modules/`. Remove the
leftover state manually and retry. See [Docker
Maintenance](Docker_Maintenance.md) for more background.

After resetting the repository the built Llama binding library remains
in `third_party/llama.cpp/build/` so no rebuild is required. If you
removed the directory manually run:

``` bash
scripts/setup_llama_cpp.sh
```

Running `./fluxibri up` invokes the same setup step automatically when
the archive is missing. See the [Quickstart
section](../../1_tutorials/quickstart_tldr.md) for the complete setup sequence.

Since July 2025 the vendored binding calls
`llama_model_free(ctx->model)`. Whenever you modify
`third_party/llama.cpp/binding.cpp` you must rebuild the native library.
Pass `--rebuild-binding` to `fluxibri devstack --build` or `fluxibri up`
to trigger the step automatically, or run
`scripts/setup_llama_cpp.sh --arch <arch>` manually. If you cloned the
repository before this change remove the old `third_party/llama.cpp`
folder and rerun the script to fetch fresh sources. \## Host OS reset

Perform these steps if you need to completely reinstall Fluxibri
dependencies on a development machine.

# ## Ubuntu

``` bash
sudo systemctl stop docker
sudo apt-get purge -y docker* containerd runc
sudo rm -rf /var/lib/docker /var/lib/containerd
sudo rm -rf /etc/docker /etc/systemd/system/docker.service.d
sudo rm -rf /usr/local/go /usr/local/bin/ko
rm -rf ~/.cache/go-build ~/.config/fluxibri ~/.docker
rm -rf registry-data redis_data logs
rm -rf .venv
```

Run `sudo apt autoremove -y` to clean up packages and then reinstall Go
and Docker as described in [Go and ko Setup](Go_Ko_Setup.md) and [Docker
Maintenance](Docker_Maintenance.md).

# ## macOS

``` bash
# Reset Docker Desktop
osascript -e 'quit app "Docker"'
rm -rf ~/Library/Containers/com.docker.docker
rm -rf ~/Library/Group\ Containers/group.com.docker
rm -rf ~/.docker

# Remove Go and ko
sudo rm -rf /usr/local/go
rm -f $(which ko 2>/dev/null)
rm -rf ~/.cache/go-build ~/.config/fluxibri
rm -rf registry-data redis_data logs
rm -rf .venv
```

Download the latest Docker Desktop and install it fresh, then reinstall
Go via Homebrew or the tarball from <https://go.dev/dl/>. Finally follow
[Go and ko Setup](Go_Ko_Setup.md) to restore the toolchain.
