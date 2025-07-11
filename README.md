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

Follow these steps to build the CLI, fetch the weights and launch the
development stack:

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
scripts/setup_llama_cpp.sh   # builds third_party/llama.cpp/build/<arch>/libllama.a
go run ./cmd/loadenv >/dev/null
source local_env/llama_env.sh    # exports CGO flags for Go builds
go build -o fluxibri ./cmd/fluxibri
./fluxibri install --yes
cp .env.example .env        # edit SMALL_MODEL_REPO to your Hugging Face repo
./fluxibri model env --download
./fluxibri devstack --build   # builds images and starts the stack
# or add $PWD to PATH and run 'fluxibri devstack --build'
```

Run `scripts/check_redisearch.sh` to verify the RediSearch module loaded once
Redis is running.

Stop the services with `fluxibri down` and restart them later with
`fluxibri up`. The helper verifies required tools and model paths on each run.
