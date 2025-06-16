---
title: Model Download
summary: Fetch small and large model weights using the helper command.
updated: 2025-07-08
---

# Model Download

Fluxibri keeps all model weights locally. The helper command
`download_models_env` clones the repositories defined in `.env` and places the
files under `MODEL_CACHE` (default `./models`).

## Steps

1. Copy `.env.example` to `.env` and set `SMALL_MODEL_REPO` and optionally
   `BIG_MODEL_REPO`.
2. Adjust `MODEL_CACHE` or the direct `*_MODEL_PATH` variables if you want a
   different location.
3. Run the command:

   ```bash
   go run ./cmd/download_models_env
   ```

The tool loads `.env` automatically, downloads the repos and prints the result
paths. If the files are missing when `dev_startup.sh` runs, it invokes this
command automatically.
