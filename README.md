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

## Building llama.cpp

The Go bindings rely on the static library from [llama.cpp](https://github.com/ggerganov/llama.cpp).
Run `scripts/setup_llama_cpp.sh` once and export the printed `CGO_CFLAGS` and `CGO_LDFLAGS`
before compiling or running tests.

---
