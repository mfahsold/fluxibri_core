---
title: Quickstart
summary: Minimal commands to build and run Fluxibri.
updated: 2025-12-05
importance: 10
---

# Quickstart

Your first flutter can be swift and light—let's set up Fluxibri without fuss.

This page walks through the minimal setup needed to run Fluxibri.

This guide collects the essential steps to get Fluxibri running on a fresh machine. Review [System Requirements](System_Requirements.md) first to install Docker, Go, and the other prerequisites.
Run `bash scripts/check_prerequisites.sh --strict` to verify your tools and network access before building.

### Build prerequisites
`scripts/setup_llama_cpp.sh` clones **llama.cpp** on demand and checks
`third_party/llama.cpp/build/<arch>/libllama.a` for both `amd64` and
`arm64`. Missing files trigger a hint to rerun `scripts/setup_llama_cpp.sh --verbose`.
The helper stores the git revision in a small stamp file so future runs skip
compilation unless the submodule changed or you explicitly call it with
`--force`.
On an x86 host the ARM archive does not exist until you install the cross toolchain and call:

```bash
sudo apt install gcc-aarch64-linux-gnu g++-aarch64-linux-gnu
scripts/setup_llama_cpp.sh --arch arm64 --verbose
```

The helper now sets `CMAKE_SYSTEM_PROCESSOR=aarch64` automatically so
cross-compiles no longer pick up `-march=native` from the host.

## Build and Run

1. Clone the repository and start the stack. `bash scripts/fluxi.sh up` builds the Llama bindings automatically
   when the library is missing:
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   # llama.cpp sources live under third_party/llama.cpp
   ```
   See [Fluxi Process](Fluxi_Process.md) for a peek behind the scenes.
Use `bash scripts/fluxi.sh build --rebuild-binding` whenever you edit
`third_party/llama.cpp/binding.cpp`. The flag rebuilds `libllama.a`
before starting the stack. You can still run `scripts/setup_llama_cpp.sh`
directly to compile the library by hand.
2. Copy `.env.example` to `.env`. The defaults store weights in `$HOME/fluxibri-models`
This directory lives outside the repository so you can wipe the git tree without losing the models.
   ```bash
   cp .env.example .env
   # or use a network share
   # MODEL_CACHE=/mnt/fluxibri-models
   # MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models
   ```


   Then run `fluxi model setup` to review these defaults. The short wizard
   lets you adjust the repositories and optionally enable `AI_OFFLINE_MODE` so
   later builds run without internet access once the weights are cached.
   The example now comments out `FFMPEG_BIN`. Set this variable to the path of
   your `ffmpeg` binary if you plan to use the Memvid store or run
   `dev_startup.sh` directly.

   See [Environment Variables](Environment.md) for details.

The example points `SMALL_MODEL_REPO` to `microsoft/phi-1_5` and
`MICRO_MODEL_REPO` to `TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF`. Both
variants are under 2 GB once quantised so a single CPU host can run the
stack without a dedicated GPU.

3. Build the CLI so the `fluxibri` command becomes available. Load the
   environment variables printed by `setup_llama_cpp.sh` before compiling:
   ```bash
   source <(scripts/llama_env.sh)    # exports CGO flags
   # the helper prints lines like
   # export CGO_CFLAGS="-I..."
   # export CGO_CXXFLAGS="$CGO_CFLAGS"
   # export CGO_LDFLAGS="-L.../build/${GOARCH} -lllama -pthread -lstdc++"
   # export CGO_ENABLED=1
   go build -o fluxibri ./cmd/fluxibri
   # or run commands directly via
   # go run ./cmd/fluxibri <subcommand>
   ```
   Fluxibri wraps all CGO calls in the `llm_service` package. Example code
   should use `llm_service.Load` to open a model and `llm_service.Free` to
   release it instead of importing the C header directly:

   ```go
  ctx, err := llm_service.Load("models/mistral.gguf", 4096)
  if err != nil { panic(err) }
  defer llm_service.Free(ctx)
  ```

  The helper also exposes `NewModel` for a reusable wrapper:

  ```go
  model, err := llm_service.NewModel("models/mistral.gguf", 4096)
  if err != nil { panic(err) }
  defer model.Close()
  svc := llm_service.NewWithModel(model)
  _ = svc
  ```

Even the smallest worker can flutter on its own. With a loaded model you can
queue prompts asynchronously:

```go
wk := llm_service.NewWorker(svc)
wk.Start()
answer := wk.Submit("hello")
fmt.Println(answer)
wk.Stop()
```

### Building the binding manually
To rebuild the static library after updating llama.cpp or when cross-compiling, run:
```bash
cd third_party/llama.cpp
make libbinding.a            # amd64
make CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ libllama.arm64
```
Then load the environment variables:
```bash
source scripts/llama_env.sh
```

If `go build` fails with an error like `could not determine what C.llama_free refers to`,
update the vendored sources and rebuild the binding:

```bash
git -C third_party/llama.cpp pull --ff-only
scripts/setup_llama_cpp.sh --verbose
```
The new llama.cpp API splits `llama_init_from_file` into
`llama_load_model_from_file` and `llama_new_context_with_model`, so
old archives may break until rebuilt.
Need an ARM build from your x86 laptop? Skim
[Xgo Cross Compile](Xgo_Cross_Compile.md) before moving on.

### Static CGO Binding
*Even a single wingbeat can carry the library across architectures.*

Run the helper with `libllama.arm64` to cross-compile a stand-alone archive:

```bash
scripts/setup_llama_cpp.sh libllama.arm64
source <(scripts/setup_llama_cpp.sh --export)
```

The command drops `build/arm64/libbinding.a` into `third_party/llama.cpp`.
Use `libllama.amd64` or `--arch amd64` for x86 targets.


### Shared Model Cache
*Even a hummingbird shares the sweetest nectar with its flock.*

Set `MODEL_CACHE_SERVER=<host>:/srv/fluxshare/models` in your `.env` to reuse weights across
machines. `fluxi.sh up` and `dev_startup.sh` call
`scripts/mount_model_cache.sh` automatically when this variable is present.
Run the script manually only if you want to test the mount separately.

For tuning options see [FluxShare Best Practices](FluxShare_Best_Practices.md).

Mounts can go stale when WiFi hiccups.  Enable the `nfs-heal.timer`
to remount shares automatically:

```bash
sudo systemctl enable --now nfs-heal.timer
```

4. For a quick offline preview of the documentation run the internal doc server:
   ```bash
   scripts/run_internal_doc_server.sh
   ```

Fluttering around with several workers on one host? Each bird needs its own
perch. Assign a unique IP per worker by setting `NODE_IP`, for example
`NODE_IP=127.0.0.2` for the first worker and `NODE_IP=127.0.0.3` for the next.
Mirror those addresses in `infra/nodes.yaml` so the orchestrator can tell them
apart.


````bash
# Edit .env and set SMALL_MODEL_REPO to a compact model like Phi-1.5
# MICRO_MODEL_REPO can point to TinyLlama for the micro worker

# Optionally set BIG_MODEL_REPO for the large worker
````

Before running any `go run` commands you must prepare the Go binding once.
Fetch the sources and build the archive with:

```bash
scripts/setup_llama_cpp.sh --arch $(uname -m)
```

The helper accepts `x86_64` as an alias for `amd64` so the above command works on common PCs.

`bash scripts/fluxi.sh up` performs the same check automatically and calls
`setup_llama_cpp.sh` behind the scenes when the library is missing.
Run the script manually only when cross-compiling or tweaking the
bindings.
The helper stores the generated export lines in `local_env/llama_env.sh` and,
when using the ONNX backend, in `local_env/onnx_env.sh`. Source these files to
build Go binaries outside the wrapper.
Avoid running multiple `fluxi` commands at once, otherwise these files could be
overwritten and lead to mismatched CGO flags.

4. `bash scripts/fluxi.sh up` downloads the models referenced in `.env` when they are
missing. During `fluxi build` you will be asked to confirm the
download after seeing the available disk space. The helper then sets
`SKIP_MODEL_DOWNLOAD=1` so `fluxi up` continues without another prompt.
If the `fluxibri`
binary is not on your `PATH`, compile it once with
`go build -o fluxibri ./cmd/fluxibri` or prefix the
command with `go run`.
To fetch the weights manually ahead of time, run:

```bash
./fluxibri model setup
go run ./cmd/verify_models --check-architecture   # validates SMALL_MODEL_PATH, BIG_MODEL_PATH and ONNX_MODEL_PATH
# The helper also links the required .onnx.data file even when the .onnx file already exists
# Example for Phi-1.5 ONNX
fluxibri model pull TKDKid1000/phi-1_5-onnx  # uses $HF_TOKEN when set
# Private repos require a Hugging Face token
# Add HF_TOKEN="<your token>" to `.env` when prompted
```

See [Model Download](Model_Download.md) for configuration details and
[LFS Performance Tips](Model_Download.md#lfs-performance-tips) if your
network is slow.
5. Build all container images and start the stack with one command:

```bash
bash scripts/fluxi.sh build
```
Run the command from the repository root so the internal `exec` calls work properly. The helper relies on `docker compose`, so ensure the Compose plugin is installed. When you see `docker: 'compose' is not a docker command.`, install the `docker-compose-plugin` package or update Docker Desktop. Set `RUN_TESTS=1` before the call to execute the Go tests as part of the build:

```bash
RUN_TESTS=1 bash scripts/fluxi.sh build
```
Leaving the variable unset or `0` skips the suite.

`fluxi build` now starts with a short setup helper. It shows the model repositories
configured in `.env` and lets you change them before the build continues. The helper
also asks whether to enable `AI_OFFLINE_MODE` so later builds run without network
access once all images and weights are cached. When enabled, the wizard can fetch the
weights immediately and compiles the `llama.cpp` binding if the library is missing.

`fluxi up` wraps `run_everything.sh --build` and cleans up on failure.
Only the flags shown in `fluxi up --help` are accepted. The helper downloads
models referenced in `.env` when they are missing. Private Hugging Face repos
require `HF_TOKEN` in your environment.
Run `bash scripts/fluxi.sh up -v` for developer logs or add `--trace` to store every command in `logs/fluxi.log`. Without flags the helper prints short English messages only. Set `LOG_FILE` to choose a different location.


The helper script sets up a local registry and configures Buildx. Layers are cached under `${CACHE_DIR:-.buildx-cache}/<target>`. By default `build_everything.sh` defines `RUN_TESTS=0`, so only `go vet` and `staticcheck` run. Set `RUN_TESTS=1` to execute the Go test suite before building the containers. The expanded policy expects these checks to run even for container-only changes. It also verifies that Go 1.24.3 or newer is installed. Once `fluxi up` prints `[fluxi up] Redis ready` the stack brings up Redis and the GPU backend automatically. Wait for `/health` on `llama_server` to report ready before the workers connect.

Stop the stack with `bash scripts/fluxi.sh down` once you are done. The command
now preserves BuildKit caches and Docker volumes so later builds finish faster.
Pass `--prune-builder` to drop cached layers and `--prune-volumes` for a
complete reset. Add `--reset-repo` when you also want to revert tracked files.
See [Reset everything](Troubleshooting.md#reset-everything) for
full cleanup steps.
Use `bash scripts/fluxi.sh deinstall` when you want to wipe Docker completely,
including BuildKit caches and volumes, but keep your downloaded models.
Run `bash scripts/fluxi.sh down -v` to keep verbose output for cleanup commands.
The flag forwards `--verbose` to `cleanup_env` so Docker operations are shown.
`scripts/reset_repo_keep_models.sh` also honors `--verbose` so you can run
`bash scripts/reset_repo_keep_models.sh --verbose` to see every git command during
cleanup. The helper refreshes `llama.cpp` as part of the reset and uses the
current sources without manual cloning.

Run `bash scripts/fluxi.sh --help` to see the available commands.

### Collect environment info
When the nest quivers, a quick flutter reveals its secrets.
Run `fluxi env-info` to print Go, Docker and model path details. The command simply wraps `scripts/collect_env_info.sh` so you can capture your setup with one call.
Check the [Troubleshooting guide](Troubleshooting.md#collecting-environment-info) for how to share the output.

### Llama-server backend
Set `FLUXIBRI_BACKEND=llama-server` and adjust `LLAMA_SERVER_ENDPOINT` to point to your GPU host. The endpoint handles completions and embeddings. Add the variable to your `.env` or prefix the command:
`FLUXIBRI_BACKEND=llama-server bash scripts/fluxi.sh build` to start the stack without compiling `llama.cpp`.
Environment variables set before running the helper override values from `.env`.
The sample `.env` already uses `FLUXIBRI_BACKEND=llama.cpp`. Switch to `llama-server` or `onnx` when testing alternative runtimes.
You can also override the backend per worker via `--backend`. For example:
```bash
./worker_small --backend=onnx
```
This flag sets `FLUXIBRI_BACKEND` for that process only.

When launching the Go services via `fluxibri dev-up` the GPU backend is **not** started automatically. Spin up the container yourself with `docker compose -f deploy/compose/docker-compose.yml up -d llama_server` (or run `fluxi up`) so `LLAMA_SERVER_ENDPOINT` resolves and the workers can connect.

Once the GPU server hums, build the document index with `go run ./cmd/context_builder`. Without this quick pass the retriever will complain that `emb_idx` does not exist.

When `worker_small` joins the flock the build scripts enable CGO automatically, even with the GPU backend. Set `BUILD_WORKER_SMALL=0` to skip the small worker and keep CGO disabled.

To try the experimental web interface, start the stack with `bash scripts/fluxi.sh build --webui`.
See [Web UI](WebUI.md) for a feature overview.


### Web UI service
`bash scripts/fluxi.sh up --webui` serves `webui/static` on `WEBUI_PORT` (default 8080) using **fasthttp**.
The stub exposes `/api/ping`, `/api/start`, `/api/stop` and `/api/status` for quick smoke tests.

 
### Container registry

`fluxi up` starts a local registry on `${REGISTRY_HOST}:${REGISTRY_PORT}` and defaults to `REGISTRY=localhost:5000`. All compose files pull from this local address so you can work offline.

To publish images to GitHub Packages set `KO_DOCKER_REPO=ghcr.io/<user>/fluxibri` and export `REGISTRY=ghcr.io/<user>` before running `ko build --bare`.

If you need to start over, see [Reset everything](Troubleshooting.md#reset-everything).

For detailed explanations of each command see [CLI Quickstart](CLI_Quickstart.md).

For more guides and in-depth explanations, continue with [Guides Overview](README.md).

You're ready to experiment with Fluxibri.
````
