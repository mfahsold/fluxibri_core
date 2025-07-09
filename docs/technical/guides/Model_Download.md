---
title: Model Download
summary: Fetch GGUF weights via `./fluxibri model env`.
updated: 2025-07-02
---

# Downloading Models

See [Model Overview](Model_Overview.md) for a comparison of parameters and context sizes.

Fluxibri stores model weights outside the repository. Set `SMALL_MODEL_REPO` and `MICRO_MODEL_REPO` in your `.env` to point to a Hugging Face repository. Define `BIG_MODEL_REPO` only when you want to fetch an additional large model. `fluxi up`, `fluxi build` and `dev_stack.sh` download missing weights automatically—`ONNX_MODEL_REPO` is handled as well when the onnx backend is selected. The helper command `./fluxibri model env` downloads the weights via HTTPS and places the files under `SMALL_MODEL_PATH`, `MICRO_MODEL_PATH` and `BIG_MODEL_PATH` (or their aliases `PHI3_PATH` and `MISTRAL_PATH`) when you prefer to fetch them manually.

Our hummingbird likes a tidy workspace. Keep `.env` read-only and store persistent values in `config.toml` instead:

```toml
# config.toml
SMALL_MODEL_REPO = "my-org/tiny-model"
MICRO_MODEL_REPO = "my-org/micro-model"
```

> **Note**: The [Quickstart section](../README.md#quickstart) now relies on `fluxi.sh build` to download the weights automatically. Run `./fluxibri model env` manually whenever you change the repo IDs or want to prefetch weights without rebuilding.

`./fluxibri model env` downloads the referenced weight file via HTTPS and
creates a symlink when the path variable includes a filename. ONNX models
require a separate `.onnx.data` file—the helper links this one as well when
present. Downloads resume automatically using HTTP range requests, so rerunning
the command continues where it left off.
If a repository requires authentication, set `HF_TOKEN` (or
`HUGGINGFACE_TOKEN`, which defaults to ${HF_TOKEN}) in your environment. `./fluxibri model env` injects this
token into the clone URL as a password (using a placeholder user) to avoid
interactive prompts.

### Data Flow Overview

The command downloads each file directly via HTTPS and stores it under
`MODEL_CACHE`. Partial transfers resume automatically. Once complete the first
`*.gguf` or `*.onnx` file is linked to the path defined in `.env`.

```bash
cp .env.example .env  # edit the repo variables
source <(scripts/llama_env.sh)    # export CGO flags
go build -o fluxibri ./cmd/fluxibri
./fluxibri model env
go run ./cmd/verify_models --check-architecture   # validate SMALL_MODEL_PATH, BIG_MODEL_PATH and ONNX_MODEL_PATH
```
If you prefer to build the CLI once, run `go build -o fluxibri ./cmd/fluxibri`
and call `./fluxibri model env` instead.
Set `SKIP_MODEL_VERIFY=1` when running `dev_stack.sh` if you only
need placeholder weights for local tests. The startup script then
skips the architecture check.
Run the command with `--verbose` to print the download URL.

If `SMALL_MODEL_REPO` only contains the repo ID, the helper prefixes it with
`https://huggingface.co/` automatically.

Weights are stored in `./models` by default. Adjust `MODEL_CACHE` and the path variables if you want a custom location. Run this step manually only when you need the files beforehand; `fluxi up` handles the download on demand. Consult [models/README.md](https://github.com/mfahsold/llm_local/blob/main/models/README.md) for RAM and disk size estimates.
Ensure the directory is writable. The helper creates it when missing but cannot
override permissions.
Storing the models outside the repository prevents editors from scanning large `.git/lfs` directories and keeps the repo responsive.

### Compose Model Path

*Every launch begins at the same perch.*

`deploy/compose/docker-compose.yml` mounts `./models` into the containers. The
variables in `.env.example` align `${MODEL_CACHE}` with those volume paths so
`PHI3_PATH` and friends resolve correctly. Create `models/` or adjust the volume
mapping when using a different location.

### Shared Model Directory

When multiple nodes should reuse the same weights, store them on a network
share. `MODEL_CACHE_SERVER` must point to an NFS or SMB export.
`scripts/mount_model_cache.sh` creates the mountpoint and mounts the share
automatically. Both steps fall back to `sudo` when invoked by an unprivileged
user. Run the script during setup so the cache is available before any
download:

```bash
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models \
bash scripts/mount_model_cache.sh
```

The helper logs each step to `logs/mount_cache.log` and prompts for
`sudo` when required.

`MODEL_CACHE` defaults to `./models` but can be set to `/mnt/fluxibri-models` when using a shared directory.
If the path contains spaces, wrap the value in quotes:

```bash
MODEL_CACHE="/mnt/shared models"
```

Environment variables like `$HOME` are now expanded automatically when
`./fluxibri model env` reads the `.env` file. Set the variables directly
or `source .env` first if you prefer shell expansion.

This approach lets multiple nodes access the same weights.

### Orchestrator Sync

Our hummingbird returns to familiar flowers automatically. The orchestrator now
checks configured repositories in the background and fetches new weights with
`fluxibri pull`. Set `MODEL_SYNC_INTERVAL_SEC` to control how often the scan
runs (default one hour). A log entry highlights updates and the `orchestrator_model_sync_total`
metric counts successful pulls.

## Optional: Hugging Face CLI via pipx

Ubuntu 23 and newer mark the system Python as "externally managed" (PEP 668). Installing packages with `pip` directly can therefore fail. Use [pipx](https://pypa.github.io/pipx/) to keep the `huggingface-cli` isolated:

```bash
sudo apt install pipx python3-venv
pipx ensurepath
pipx install "huggingface_hub[cli]"
```

The helper script `scripts/setup_hf_cli.sh` automates these steps. It now installs `pipx` via `apt` when missing and passwordless `sudo` is available, then ensures the CLI is present and on your `PATH`. Once installed, run `huggingface-cli` to download individual model files or to verify your token. Although Fluxibri itself is written in Go, the Hugging Face CLI is a Python tool—`pipx` keeps that dependency isolated.
`./fluxibri model env` now detects the token stored by `huggingface-cli login` when `HF_TOKEN` is not set.

### Faster Hub Downloads

*A quick flutter shortens the wait for large weights.*

Set `HF_HUB_ENABLE_HF_TRANSFER=1` before running `./fluxibri model env` to use Hugging Face's Rust backend for improved throughput. The helper shows progress for each file and resumes interrupted downloads automatically. This works both with the CLI and when the orchestrator pulls models in the background.


## LFS Performance Tips

When you still manage models via Git LFS the initial clone can take a long time. Clone with smudging disabled to delay the transfer:

```bash
GIT_LFS_SKIP_SMUDGE=1 git clone <repo url>
cd <repo>
```

Fetch only the files you need with `git lfs fetch -I` and checkout the pointers afterwards:

```bash
git lfs fetch -I "*.gguf"
git lfs checkout
```

Use `git lfs ls-files` to list available pointers. Set `GIT_LFS_PROGRESS=-` to monitor the download progress in your terminal. Old objects can be cleaned up with:

```bash
git lfs prune --verify-remote --force
```

Tweak `lfs.concurrenttransfers` to control how many files are fetched in parallel:

```bash
git config lfs.concurrenttransfers 3
```

## Verify Model Downloads

Even our nimble hummingbird pauses to taste the nectar twice. Check each weight after a fetch:

```bash
go run ./cmd/verify_models --check-architecture
```

The helper prints the SHA256 digest for every path in `.env` and validates the GGUF header.
Set variables like `SMALL_MODEL_SHA256` or define a `MODELS_FILE` so automated downloads can compare the digest.
The command caches each digest in a `.sha256` file and recomputes it only when the model timestamp changes. This keeps repeated checks fast even on a network share.
Run `git lfs fsck` inside the model directory if you suspect a truncated file.
Re-run `./fluxibri model env` to resume the transfer when an object is missing.
The commands below remain valid when troubleshooting older Git LFS clones:

If the helper stops before any `*.gguf` file appears, continue the
download manually:

```bash
git -C /path/to/model lfs fetch -I "*.gguf"
git -C /path/to/model lfs checkout
```
The commands reuse partial data in `.git/lfs/tmp` so nothing is lost.

`fluxi up` and `dev_stack.sh` call this helper automatically so broken
weights fail fast during the build.

Takeaway: verify the digest after each download to avoid runtime surprises.

The same rule applies to all other helpers that fetch data. Always store and
check a SHA256 sum so corrupted snapshots are detected instantly.


