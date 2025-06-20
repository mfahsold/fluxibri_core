---
title: Quickstart
summary: Minimal commands to build and run Fluxibri.
updated: 2025-12-05
importance: 10
---

# Quickstart

This page walks through the minimal setup needed to run Fluxibri.

This guide collects the essential steps to get Fluxibri running on a fresh machine. Review [System Requirements](System_Requirements.md) first to install Docker, Go, and the other prerequisites.

### Build prerequisites
Before flapping off, the startup script checks `third_party/go-llama.cpp/build/<arch>/libbinding.a` for both `amd64` and `arm64`. Missing files stop the run with a hint to rerun `scripts/setup_llama_cpp.sh --verbose`.

## Build and Run

1. Clone the repository. `fluxi up` builds the Llama bindings automatically
   when the library is missing:
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   ```
   Run `scripts/setup_llama_cpp.sh` manually to fetch the sources ahead of time
   or to rebuild `libbinding.a` if you change the Go bindings. The helper clones
  [`go-llama.cpp`](https://github.com/mfahsold/go-llama.cpp.git) and pins the
  bundled `llama.cpp` sources to commit `201cc11afa0a1950e1f632390b2ac6c937a0d8f0` from PR #7225.
  When network access is restricted the clone falls back to downloading an
  archive. The script verifies that the checkout includes Phi‑3 support and
  aborts if it cannot fetch the commit. If the download fails entirely, fetch the
  sources manually or use a local mirror at that commit before rerunning the
  script. Any clone errors and the fallback URL end up in `logs/fluxi.log` when
  `LOG_FILE` is set so you can inspect the details later.
  When you already have a mirror checked out at the pinned revision, pass
  `--local-src /path/to/go-llama.cpp` to copy that folder instead of cloning.
2. Copy `.env.example` to `.env` and edit the settings for your models:
   ```bash
   cp .env.example .env
   ```

See [Environment Variables](Environment.md) for details.

````bash
# Edit .env and set SMALL_MODEL_REPO to your Phi-3 repo

# Phi-3 support requires a newer go-llama.cpp checkout. Adjust

# LLAMA_CPP_COMMIT in scripts/setup_llama_cpp.sh when experimenting.

# Until you update, use a supported model such as Phi-2.

# Optionally set BIG_MODEL_REPO for the large worker
3. `fluxi up` downloads the models referenced in `.env` when they are
missing. To fetch them manually ahead of time, run:

```bash
go run ./cmd/download_models_env
go run ./cmd/verify_models --check-architecture   # validates SMALL_MODEL_PATH and BIG_MODEL_PATH
fluxibri model pull microsoft/Phi-3-mini-4k-instruct-gguf  # uses $HF_TOKEN when set
# Private repos require a Hugging Face token
# Add HF_TOKEN="<your token>" to `.env` when prompted
```

See [Model Download](Model_Download.md) for configuration details and
[LFS Performance Tips](Model_Download.md#lfs-performance-tips) if your
network is slow. 4. Build all container images and start the stack with one command:

```bash
bash scripts/fluxi.sh up
```

`fluxi up` wraps `run_everything.sh --build` and cleans up on failure.
Only the flags shown in `fluxi up --help` are accepted. The helper downloads
models referenced in `.env` when they are missing. Private Hugging Face repos
require `HF_TOKEN` in your environment.
`bash scripts/fluxi.sh up` runs in verbose mode by default. It prints each
command and sets `LOG_LEVEL=DEBUG` plus `FLUXIBRI_DEBUG=1` when the variables
are unset.
All output is saved to `logs/fluxi.log` so you can inspect the entire startup later. Set `LOG_FILE` to choose a different location.

The helper script sets up a local registry and configures Buildx. Layers are cached under `${CACHE_DIR:-.buildx-cache}` and the Go test suite runs automatically. Set `RUN_TESTS=0` when you only changed container files. It also verifies that Go 1.24 or newer is installed. Once `fluxi up` prints `[fluxi up] Redis ready` the stack is live on your machine. Compose pings `/health` on `llama_server` until it responds so workers join only when the model is warmed up.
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
cleanup. The helper fetches the pinned `llama.cpp` commit as part of the reset
so builds start from a known revision.

Run `bash scripts/fluxi.sh --help` to see the available commands.

### Collect environment info
When the nest quivers, a quick flutter reveals its secrets.
Run `fluxi env-info` to print Go, Docker and model path details. The command simply wraps `scripts/collect_env_info.sh` so you can capture your setup with one call.
Check the [Troubleshooting guide](Troubleshooting.md#collecting-environment-info) for how to share the output.

### Llama-server backend
Set `FLUXIBRI_BACKEND=llama-server` and adjust `LLAMA_SERVER_ENDPOINT` to point to your GPU host. The endpoint handles completions and embeddings. Add the variable to your `.env` or prefix the command:
`FLUXIBRI_BACKEND=llama-server bash scripts/fluxi.sh up` to start the stack without compiling `go-llama.cpp`.
Environment variables set before running the helper override values from `.env`.
The `.env` file now sets `FLUXIBRI_BACKEND=llama-server` by default. If you prefer the local **llama.cpp** backend, set `FLUXIBRI_BACKEND=llama.cpp` before running the helper or edit the file accordingly.

When `worker_small` joins the flock the build scripts enable CGO automatically, even with the GPU backend. Set `BUILD_WORKER_SMALL=0` to skip the small worker and keep CGO disabled.

To try the experimental web interface, start the stack with `bash scripts/fluxi.sh up --webui`.
See [Web UI](WebUI.md) for a feature overview.


### Web UI service
`fluxi up --webui` serves `webui/static` on `WEBUI_PORT` (default 8080) using **fasthttp**.
The stub exposes `/api/ping`, `/api/start`, `/api/stop` and `/api/status` for quick smoke tests.

 
### Push images to GHCR

Set `KO_DOCKER_REPO=ghcr.io/<user>/fluxibri` and run `ko build --bare` to publish the container images to GitHub Container Registry. See [Local container registry](LocalContainerRegistry.md) for background on how the build pipeline uses a private registry.

If you need to start over, see [Reset everything](Troubleshooting.md#reset-everything).

For detailed explanations of each command see [CLI Quickstart](CLI_Quickstart.md).

For more guides and in-depth explanations, continue with [Guides Overview](README.md).

You're ready to experiment with Fluxibri.
````
