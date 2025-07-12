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

Follow these steps to build the CLI, fetch the weights and launch the
development stack:

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
go version # ensure Go 1.24 or newer is available
scripts/setup_llama_cpp.sh --arch $(go env GOARCH)
source <(scripts/setup_llama_cpp.sh --export) # or source local_env/llama_env.sh
# see docs/technical/guides/LlamaCPP_Setup.md for troubleshooting
go build -o fluxibri ./cmd/fluxibri
./fluxibri install --yes
pip install --user pre-commit  # install the hooks helper
pre-commit install        # run once if you want the Git hooks
cp .env.example .env        # edit SMALL_MODEL_REPO to your Hugging Face repo
./fluxibri model env --download
./fluxibri devstack --build   # builds images and starts the stack
# or add $PWD to PATH and run 'fluxibri devstack --build'
export CGO_ENABLED=1  # required for cgo-based libraries
go test ./...
```

Run `scripts/check_redisearch.sh` to verify the RediSearch module loaded once
Redis is running.

Stop the services with `fluxibri down` and restart them later with
`fluxibri up`. The helper verifies required tools and model paths on each run.

See [docs/technical/guides/Precommit_Hooks.md](docs/technical/guides/Precommit_Hooks.md) for
details about the hooks. With all checks passing, the stack stays light on its wings.

## LoRA Mixing

*A nimble flutter merges tiny wings.*

Combine adapters and export them to GGUF:

```go
mixed := lora.MixAdapters([]lora.Adapter{a1, a2}, []float32{0.5, 0.5})
_ = lora.SaveAdapterToGGUF("mixed.gguf", mixed)
```
