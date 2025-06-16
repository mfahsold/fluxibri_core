---
title: Model Download
summary: Fetch GGUF weights via download_models_env.
updated: 2025-06-16
---

# Downloading Models

Fluxibri stores model weights outside the repository. Set `SMALL_MODEL_REPO` and `BIG_MODEL_REPO` in your `.env` to point to Hugging Face repositories. The helper command `download_models_env` clones these repos and places the files under `SMALL_MODEL_PATH` and `BIG_MODEL_PATH` (or their aliases `PHI3_PATH` and `MISTRAL_PATH`).

`download_models_env` uses `git-lfs` when available and creates a symlink to the
first `*.gguf` file if the path variable includes a filename. Ensure `git-lfs`
is installed to fetch the actual weights. If a download is interrupted the
command attempts to resume by running `git lfs pull` in the existing directory.
If the repository requires authentication, set `HF_TOKEN` (or
`HUGGINGFACE_TOKEN`) in your environment. The helper injects this token into
the clone URL automatically.

```bash
cp .env.example .env  # edit the repo variables
go run ./cmd/download_models_env
go run ./cmd/verify_models
```

If `SMALL_MODEL_REPO` only contains the repo ID, the helper prefixes it with
`https://huggingface.co/` automatically.

Weights are stored in `./models` by default. Adjust `MODEL_CACHE` and the path variables if you want a custom location. Run this step before `dev_startup.sh` or the build scripts so missing model files do not abort the startup.

After the download, check that `SMALL_MODEL_PATH` (or `BIG_MODEL_PATH`) points to a `.gguf` file. If the directory remains empty, verify your network access and Hugging Face token. Log in once via `huggingface-cli login` or set `HF_TOKEN` in `.env`. You can also download the file manually with `huggingface-cli`.

## Optional: Hugging Face CLI via pipx

Ubuntu 23 and newer mark the system Python as "externally managed" (PEP 668). Installing packages with `pip` directly can therefore fail. Use [pipx](https://pypa.github.io/pipx/) to keep the `huggingface-cli` isolated:

```bash
sudo apt install pipx python3-venv
pipx ensurepath
pipx install "huggingface_hub[cli]"
```

The helper script `scripts/setup_hf_cli.sh` automates these steps (including `pipx ensurepath`). Once installed, run `huggingface-cli` to download individual model files or to verify your token.
