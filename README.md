---
title: Fluxibri

summary: Overview and local preview instructions
updated: 2026-09-27

---

# Fluxibri

Fluxibri orchestrates lightweight language models on everyday hardware.
All documentation lives in [docs/README.md](docs/README.md).
Browse the [Backlog Overview](docs/general/backlog.md#backlog-overview) to see what's next
and consult the [Troubleshooting guide](docs/technical/guides/Troubleshooting.md)
when you run into issues.
See [docs/technical/guides/README.md](docs/technical/guides/README.md) for in-depth guides.
Automated contributors must read [AGENTS.md](AGENTS.md) before making changes.

## Quickstart

*A swift wingbeat prepares your workspace.*

Follow this sequence to set up the stack and run the tests:

1. Clone the repository and ensure Go 1.24 or newer is available.
2. Run `scripts/install_go_local.sh` and source `local_env/llama_env.sh`.
3. Build the CLI and install it: `go build -o fluxibri ./cmd/fluxibri && ./fluxibri install --yes`.
4. Install `pre-commit` and run `pre-commit install` once.
5. Copy `.env.example` to `.env` and download the models via `./fluxibri model env --download`.
6. Start the stack with `./fluxibri devstack --build`; use `fluxibri up` for quick restarts.
7. Export `CGO_ENABLED=1` and run `go test ./...` to verify your setup.

Your local environment is ready for development.

Detailed commands for copy & paste:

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
# rebuild the stack only after code changes; otherwise use 'fluxibri up'
# or add $PWD to PATH and run 'fluxibri devstack --build'
export CGO_ENABLED=1  # required for cgo-based libraries
go test ./...
```
