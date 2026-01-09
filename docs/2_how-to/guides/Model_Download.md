---
title: "Model Download → Model Management Guide"
updated: 2026-01-09
---

# Model Download → Model Management Guide

**This document has been merged into the comprehensive [Model Management
Guide](Model_Management.md).**

# # Quick Links

-   **Full Model Guide**: [Model_Management.md](Model_Management.md)
-   **Downloading Models Section**:
    [Model_Management.md#downloading-models](Model_Management.md#downloading-models)
-   **Configuration Section**:
    [Model_Management.md#configuration](Model_Management.md#configuration)
-   **Troubleshooting**:
    [Model_Management.md#troubleshooting](Model_Management.md#troubleshooting)

Fluxibri stores model weights outside the repository.
`fluxibri devstack --build` and `fluxibri up` fetch any missing files
automatically, including ONNX weights when that backend is selected. Set
`SMALL_MODEL_REPO` and `MICRO_MODEL_REPO` in your `.env` so the commands
know where to pull from. Define `BIG_MODEL_REPO` only when you need the
large model.

Run `./fluxibri model env` mainly when you want to prefetch weights or
after changing the repository IDs. The helper downloads the archives via
HTTPS and places them under `SMALL_MODEL_PATH`, `MICRO_MODEL_PATH` and
`BIG_MODEL_PATH` (with the aliases `PHI3_PATH` and `MISTRAL_PATH`).

Our hummingbird likes a tidy workspace. Keep `.env` read-only and store
persistent values in `config.toml` instead:

``` toml
# config.toml
SMALL_MODEL_REPO = "my-org/tiny-model"
MICRO_MODEL_REPO = "my-org/micro-model"
```

> **Note**: The [Quickstart section](../../1_tutorials/quickstart_tldr.md) now
> relies on `fluxibri devstack --build` to download the weights
> automatically. Run `./fluxibri model env` manually whenever you change
> the repo IDs or want to prefetch weights without rebuilding.

`./fluxibri model env` downloads the referenced weight file via HTTPS
and creates a symlink when the path variable includes a filename. ONNX
models require a separate `.onnx.data` file---the helper links this one
as well when present. Downloads resume automatically using HTTP range
requests, so rerunning the command continues where it left off. If a
repository requires authentication, set `HF_TOKEN` (or
`HUGGINGFACE_TOKEN`, which defaults to \${HF_TOKEN}) in your
environment. `./fluxibri model env` injects this token into the clone
URL as a password (using a placeholder user) to avoid interactive
prompts. Ensure the token has read access to each repository referenced
in `.env` or the pull will fail.

# ## Data Flow Overview

The command downloads each file directly via HTTPS and stores it under
`MODEL_CACHE`. Partial transfers resume automatically. Once complete the
first `*.gguf` or `*.onnx` file is linked to the path defined in `.env`.

Our hummingbird peeks at `${MODEL_CACHE}` before fetching anything.
`fluxibri devstack` uses the file when it already exists and only mounts
`${MODEL_CACHE_SERVER}` or downloads the weights as a last resort.
`BIG_MODEL_PATH` stays commented in `.env.example`; remove the `#` when
you want the large worker to join the swarm.

``` bash
cp .env.example .env  # edit the repo variables
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
mkdir -p local_env
go run ./cmd/llama_flags > local_env/llama_env.sh
source local_env/llama_env.sh
./fluxibri model env
go run ./cmd/verify_models --check-architecture   # validate SMALL_MODEL_PATH, BIG_MODEL_PATH and ONNX_MODEL_PATH
```

`scripts/quickstart.sh` compiles `fluxibri` for you. Consult the
[Onboarding Overview](../../onboarding/README.md) only when you need a
custom build or cross‑compile. Set `SKIP_MODEL_VERIFY=1` when running
`devstack` if you only need placeholder weights for local tests. The
startup script then skips the architecture check. Run the command with
`--verbose` to print the download URL.

If `SMALL_MODEL_REPO` only contains the repo ID, the helper prefixes it
with `https://huggingface.co/` automatically.

Weights are stored in `./models` by default. Adjust `MODEL_CACHE` and
the path variables if you want a custom location. Run this step manually
only when you need the files beforehand; `fluxibri up` handles the
download on demand. Consult [Memory
Requirements](Memory_Requirements.md) for RAM and disk size estimates.
Ensure the directory is writable. The helper creates it when missing but
cannot override permissions. Storing the models outside the repository
prevents editors from scanning large `.git/lfs` directories and keeps
the repo responsive.

# ## Compose Model Path

*Every launch begins at the same perch.*

`deploy/compose/docker-compose.yml` mounts `./models` into the
containers. The variables in `.env.example` align `${MODEL_CACHE}` with
those volume paths so `PHI3_PATH` and friends resolve correctly. Create
`models/` or adjust the volume mapping when using a different location.

# ## Shared Model Directory

*Our hummingbird flits from disk to network before fetching anew.*

When multiple nodes should reuse the same weights, store them on a
network share. `MODEL_CACHE_SERVER` must point to an NFS or SMB export.
`scripts/mount_model_cache.sh` creates the mountpoint and mounts the
share automatically. Both steps fall back to `sudo` when invoked by an
unprivileged user. Run the script during setup so the cache is available
before any download:

``` bash
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models \
bash scripts/mount_model_cache.sh
```

The helper logs each step to `logs/mount_cache.log` and prompts for
`sudo` when required.

`MODEL_CACHE` defaults to `./models` but can be set to
`/mnt/fluxibri-models` when using a shared directory. If the path
contains spaces, wrap the value in quotes:

``` bash
MODEL_CACHE="/mnt/shared models"
```

`fluxibri devstack` follows this order when searching for weights:

1.  Existing files under `${MODEL_CACHE}` are reused.
2.  If `MODEL_CACHE_SERVER` is set the launch script invokes
    `scripts/mount_model_cache.sh`.
3.  Only when the paths remain absent does the CLI offer to download the
    models.

*Fluxibri loads weights from `${MODEL_CACHE}` first. The mount step only
runs when the files are absent, using `scripts/mount_model_cache.sh`
during startup.*

Environment variables like `$HOME` are expanded automatically when
`./fluxibri model env` reads the `.env` file. Set the variables directly
without sourcing `.env` manually.

``` bash
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models
SMALL_MODEL_PATH=$MODEL_CACHE/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
```

Once the share is mounted each worker reads the same file.

This approach lets multiple nodes access the same weights.

*Our nimble bird inspects the cache before fluttering off to download.*

For every launch the script checks whether `SMALL_MODEL_PATH`,
`MICRO_MODEL_PATH` and `BIG_MODEL_PATH` already exist under
`MODEL_CACHE`. If any file is missing it mounts the share via
`MODEL_CACHE_SERVER` and checks again. The model is downloaded only when
the path is still absent. Large model transfers remain disabled unless
both `BIG_MODEL_REPO` and `BIG_MODEL_PATH` are configured.

``` bash
for m in "$SMALL_MODEL_PATH" "$MICRO_MODEL_PATH" "$BIG_MODEL_PATH"; do
  [ -z "$m" ] && continue           # big model optional
  [ -f "$m" ] && continue
  mount_share "$MODEL_CACHE_SERVER"
  fetch_weight "$m"
done
```

# ## Orchestrator Sync

Our hummingbird returns to familiar flowers automatically. The
orchestrator now checks configured repositories in the background and
fetches new weights with `fluxibri pull`. Set `MODEL_SYNC_INTERVAL_SEC`
to control how often the scan runs (default one hour). Ensure `HF_TOKEN`
can access these repositories or the update will fail. A log entry
highlights updates and the `orchestrator_model_sync_total` metric counts
successful pulls.

# # Optional: Hugging Face CLI

Ubuntu 23+ mark the system Python as externally managed (PEP 668).
Prefer a distro package when available, otherwise use pipx:

``` bash
# Debian/Ubuntu (when available)
sudo apt-get update && sudo apt-get install -y python3-huggingface-hub

# Fallback (cross‑platform)
pipx install huggingface_hub
pipx ensurepath  # re-login or open a new shell afterwards
```

You can also run the helper:

``` bash
bash scripts/bootstrap/setup_hf_cli.sh
```

Once installed, authenticate:

``` bash
huggingface-cli login   # or: hf auth login
huggingface-cli whoami  # or: hf auth whoami
```

`./fluxibri model env` also works without the CLI when `HF_TOKEN` is
set. \### Faster Hub Downloads

*A quick flutter shortens the wait for large weights.*

Set `HF_HUB_ENABLE_HF_TRANSFER=1` before running `./fluxibri model env`
to use Hugging Face's Rust backend for improved throughput. The helper
shows progress for each file and resumes interrupted downloads
automatically. This works both with the CLI and when the orchestrator
pulls models in the background. \## LFS Performance Tips

When you still manage models via Git LFS the initial clone can take a
long time. Clone with smudging disabled to delay the transfer:

``` bash
GIT_LFS_SKIP_SMUDGE=1 git clone <repo url>
cd <repo>
```

Fetch only the files you need with `git lfs fetch -I` and checkout the
pointers afterwards:

``` bash
git lfs fetch -I "*.gguf"
git lfs checkout
```

Use `git lfs ls-files` to list available pointers. Set
`GIT_LFS_PROGRESS=-` to monitor the download progress in your terminal.
Old objects can be cleaned up with:

``` bash
git lfs prune --verify-remote --force
```

Tweak `lfs.concurrenttransfers` to control how many files are fetched in
parallel:

``` bash
git config lfs.concurrenttransfers 3
```

# # Verify Model Downloads

Even our nimble hummingbird pauses to taste the nectar twice. Check each
weight after a fetch:

``` bash
go run ./cmd/verify_models --check-architecture
```

The helper prints the SHA256 digest for every path in `.env` and
validates the GGUF header. Set variables like `SMALL_MODEL_SHA256` or
define a `MODELS_FILE` so automated downloads can compare the digest.
The command caches each digest in a `.sha256` file and recomputes it
only when the model timestamp changes. This keeps repeated checks fast
even on a network share. Run `git lfs fsck` inside the model directory
if you suspect a truncated file. Re-run `./fluxibri model env` to resume
the transfer when an object is missing. The commands below remain valid
when troubleshooting older Git LFS clones:

If the helper stops before any `*.gguf` file appears, continue the
download manually:

``` bash
git -C /path/to/model lfs fetch -I "*.gguf"
git -C /path/to/model lfs checkout
```

The commands reuse partial data in `.git/lfs/tmp` so nothing is lost.

`fluxibri up` and `devstack` call this helper automatically so broken
weights fail fast during the build.

Takeaway: verify the digest after each download to avoid runtime
surprises.

The same rule applies to all other helpers that fetch data. Always store
and check a SHA256 sum so corrupted snapshots are detected instantly.

# # Handling timeout errors

When a large file stalls with `context deadline exceeded`, download it
manually with a longer timeout:

``` bash
mkdir -p "$MODEL_CACHE"
curl -L -m 600 \
  -H "Authorization: Bearer $HF_TOKEN" \
  "https://huggingface.co/lm-kit/phi-3.5-mini-3.8b-instruct-gguf/resolve/main/Phi-3.5-mini-Instruct-Q4_K_M.gguf" \
  -o "$MODEL_CACHE/Phi-3.5-mini-Instruct-Q4_K_M.gguf"
```

Or install `hf_transfer` for a resumable fetch:

``` bash
pip install hf_transfer
hf_transfer download lm-kit/phi-3.5-mini-3.8b-instruct-gguf --revision main --local-dir "$MODEL_CACHE"
```

The Hugging Face CLI also supports a custom timeout:

``` bash
export HF_HUB_DOWNLOAD_TIMEOUT=300
huggingface-cli download lm-kit/phi-3.5-mini-3.8b-instruct-gguf --filename Phi-3.5-mini-Instruct-Q4_K_M.gguf
```

Takeaway: increase the timeout or use `hf_transfer` when network hiccups
interrupt large model downloads.
