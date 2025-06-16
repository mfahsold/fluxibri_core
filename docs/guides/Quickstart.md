---
title: Quickstart
summary: Minimal commands to build and run Fluxibri.
updated: 2025-07-08
---

# Quickstart

This guide collects the essential steps to get Fluxibri running on a fresh machine. Review [System Requirements](System_Requirements.md) first to install Docker, Go, and the other prerequisites.

## Build and Run

1. Clone the repository and prepare the Llama bindings:
   ```bash
   git clone https://github.com/mfahsold/llm_local.git
   cd llm_local
   scripts/setup_llama_cpp.sh   # clones go-llama.cpp and pins
                                # its bundled llama.cpp to commit
                                # 5dcccb3a7d0a6d1ce5886dd1f055555fd7759568
   # Run "go env -w GOPRIVATE=github.com/mfahsold/*" and
   # "go env -w GONOSUMDB=github.com/mfahsold/*" manually if Go
   # cannot access the repository
# Re-run this script if patches/1902-cuda.patch changes to rebuild libbinding.a
   ```
2. Create a configuration file and install Python packages:
   ```bash
   cp .env.example .env
   # Edit .env and set SMALL_MODEL_REPO to your Phi-3 repo
   # Phi-3 support requires an updated go-llama.cpp checkout.
   # Until you update, use a supported model such as Phi-2.
   # Optionally set BIG_MODEL_REPO for the large worker
   # See [Environment Variables](Environment.md) for details
   # no Python environment required
   ```

3. Fetch your model weights. `dev_startup.sh` runs the download automatically when
   the files are missing. The helper resumes incomplete `git-lfs` transfers. You
   can trigger it manually as well:
   ```bash
   go run ./cmd/download_models_env
   go run ./cmd/verify_models --check-architecture   # validates SMALL_MODEL_PATH and BIG_MODEL_PATH
   # Private repos require a Hugging Face token
   # Add HF_TOKEN="<your token>" to `.env` when prompted

   ```
   See [Model Download](Model_Download.md) for configuration details.
4. Build all container images and start the stack with one command:
   ```bash
   bash scripts/run_everything.sh --build
   ```
   `--build` is an alias for the older `--build-images` flag.
   The helper downloads models referenced in `.env` when they are missing. Private
   Hugging Face repos require `HF_TOKEN` in your environment.

The helper script sets up a local registry, configures Buildx and runs `go test ./...` before compiling the images. It also verifies that Go 1.24 or newer is installed. Once `dev-up` prints `[dev-up] Redis ready` the stack is live on your machine.

If you need to start over, see [Reset everything](Troubleshooting.md#reset-everything).

For detailed explanations of each command see [CLI Quickstart](CLI_Quickstart.md).

