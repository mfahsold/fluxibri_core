---
title: Model Download
summary: Fetch GGUF weights via `fluxibri model setup`.
updated: 2025-07-02
---

# Downloading Models

See [Model Overview](Model_Overview.md) for a comparison of parameters and context sizes.

Fluxibri stores model weights outside the repository. Set `SMALL_MODEL_REPO` and `MICRO_MODEL_REPO` in your `.env` to point to a Hugging Face repository. Define `BIG_MODEL_REPO` only when you want to fetch an additional large model. `fluxi up` and `dev_startup.sh` download missing weights automatically—`ONNX_MODEL_REPO` is handled as well when the onnx backend is selected. The helper command `fluxibri model setup` clones the repos and places the files under `SMALL_MODEL_PATH`, `MICRO_MODEL_PATH` and `BIG_MODEL_PATH` (or their aliases `PHI3_PATH` and `MISTRAL_PATH`) when you prefer to fetch them manually.

Our hummingbird likes a tidy workspace. Keep `.env` read-only and store persistent values in `config.toml` instead:

```toml
# config.toml
SMALL_MODEL_REPO = "my-org/tiny-model"
MICRO_MODEL_REPO = "my-org/micro-model"
```

> **Note**: The [Quickstart](Quickstart.md) runs `fluxibri model setup` automatically when the referenced models are missing. Invoke the helper manually only when you want to prefetch weights or verify your environment.

`fluxibri model setup` uses `git-lfs` when available and creates a symlink to the
first `*.gguf` or `*.onnx` file when the path variable includes a filename.
ONNX models require a separate `.onnx.data` file—the helper links this one as
well when present, even if the `.onnx` file already exists. Ensure `git-lfs` is installed to fetch the actual weights.
If a download is interrupted the command attempts to resume by running
`git lfs pull` in the existing directory. Broken symlinks are removed
automatically so rerunning the command recreates the link when the model file is
missing.
- If the directory is **not** a git repository, the resume step fails with
  "Not in a Git repository". Remove the folder under `${MODEL_CACHE}` and
  rerun the command so it can clone the repo anew.
- If you change `SMALL_MODEL_REPO` or another repository variable after a
  previous download, remove the old directory first. The helper does not yet
  switch remotes automatically and would continue with the existing checkout,
  which results in an error like `no *.gguf file found`.
If a repository requires authentication, set `HF_TOKEN` (or
`HUGGINGFACE_TOKEN`, which defaults to ${HF_TOKEN}) in your environment. `fluxibri model setup` injects this
token into the clone URL as a password (using a placeholder user) to avoid
interactive prompts.

### Data Flow Overview

The command clones each Hugging Face repository with `git`. Large model files
live in the remote `.git/lfs` storage and are pulled locally via `git lfs pull`.
Partial transfers are resumed automatically and stored under
`${MODEL_CACHE}/<repo>`.
No weights are uploaded back to GitHub; the local repository simply keeps the
downloaded objects in `.git/lfs/objects` and links the first `*.gguf` or
`*.onnx` file to the path defined in `.env`.

```bash
cp .env.example .env  # edit the repo variables
source <(scripts/llama_env.sh)    # export CGO flags
go build -o fluxibri ./cmd/fluxibri
./fluxibri model setup
go run ./cmd/verify_models --check-architecture   # validate SMALL_MODEL_PATH, BIG_MODEL_PATH and ONNX_MODEL_PATH
```
If you prefer to build the CLI once, run `go build -o fluxibri ./cmd/fluxibri`
and call `./fluxibri model setup` instead.
Set `SKIP_MODEL_VERIFY=1` when running `dev_startup.sh` if you only
need placeholder weights for local tests. The startup script then
skips the architecture check.
Run the command with `--verbose` to print each git command.

If `SMALL_MODEL_REPO` only contains the repo ID, the helper prefixes it with
`https://huggingface.co/` automatically.

Weights are stored in `./models` by default. Adjust `MODEL_CACHE` and the path variables if you want a custom location. Run this step manually only when you need the files beforehand; `fluxi up` handles the download on demand. Consult [models/README.md](https://github.com/mfahsold/llm_local/blob/main/models/README.md) for RAM and disk size estimates.
Ensure the directory is writable. The helper creates it when missing but cannot
override permissions.
Storing the models outside the repository prevents editors from scanning large `.git/lfs` directories and keeps the repo responsive.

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
`fluxibri model setup` reads the `.env` file. Set the variables directly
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

The helper script `scripts/setup_hf_cli.sh` automates these steps. It now installs `pipx` via `apt` when missing and passwordless `sudo` is available, then ensures the CLI is present and on your `PATH`. Once installed, run `huggingface-cli` to download individual model files or to verify your token.
`fluxibri model setup` now detects the token stored by `huggingface-cli login` when `HF_TOKEN` is not set.


## LFS Performance Tips

Large model repositories can take a long time to clone when every file is downloaded immediately. Clone with smudging disabled to delay the transfer:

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
Re-run `fluxibri model setup` to resume the transfer when an object is missing.
Since **July 2025** the helper automatically performs `git lfs fetch -I` and
`git lfs checkout` when a partial clone lacks the weight files. The manual
commands below remain valid when troubleshooting older runs:

If the helper stops before any `*.gguf` file appears, continue the
download manually:

```bash
git -C /path/to/model lfs fetch -I "*.gguf"
git -C /path/to/model lfs checkout
```
The commands reuse partial data in `.git/lfs/tmp` so nothing is lost.

`fluxi up` and `run_everything.sh` call this helper automatically so broken
weights fail fast during the build.

Takeaway: verify the digest after each download to avoid runtime surprises.

The same rule applies to all other helpers that fetch data. Always store and
check a SHA256 sum so corrupted snapshots are detected instantly.


