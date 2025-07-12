---
title: Fluxibri

summary: Overview and local preview instructions
updated: 2026-09-27

---

# Fluxibri

Fluxibri orchestrates lightweight language models on everyday hardware.
All documentation lives in [docs/README.md](docs/README.md).
See [docs/technical/guides/README.md](docs/technical/guides/README.md) for in-depth guides.
Automated contributors must read [AGENTS.md](AGENTS.md) before making changes.

## Quickstart

*A swift wingbeat prepares your workspace.*

### First time setup

*Gather your tools as the hummingbird builds its nest.*

Start with the helper script and follow the commands below:

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
go version # ensure Go 1.24 or newer is available
scripts/install_go_local.sh    # installs Go, builds llama.cpp and writes local_env/llama_env.sh
source local_env/llama_env.sh
# see docs/technical/guides/LlamaCPP_Setup.md for troubleshooting
go build -o fluxibri ./cmd/fluxibri
./fluxibri install --yes
sudo apt install pre-commit || \
    pip install --user --break-system-packages pre-commit  # install the hooks helper
pre-commit install        # run once if you want the Git hooks
cp .env.example .env        # edit SMALL_MODEL_REPO to your Hugging Face repo
./fluxibri model env --download
./fluxibri devstack --build   # builds images and starts the stack
# Flutter back here only after code changes—otherwise just run 'fluxibri up'
# or add $PWD to PATH and run 'fluxibri devstack --build'
export CGO_ENABLED=1  # required for cgo-based libraries
go test ./...
```

Your local environment is ready.

### Rebuild after code changes

*The bird refreshes its feathers before the next flight.*

Run `fluxibri devstack --build` whenever you change the code to rebuild images
and start the stack.

Your updates take effect immediately.

### Start without rebuilding

*Let the hummingbird take off without rebuilding the nest.*

If images already exist, start the stack quickly with `fluxibri up`.

You can resume work in seconds.
