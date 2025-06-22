---
title: Manual Build Steps
summary: How to compile libbinding.a and run Fluxibri locally on CPU.
updated: 2025-12-06
---

*A hummingbird flits around your terminal, eager to see the stack take flight.*

This guide explains how to build Fluxibri without Docker. It prepares the `go-llama.cpp` bindings, sets the required CGO flags and runs the test suite.

## 1. Clone and init submodules

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
git submodule update --init --depth=1 third_party/go-llama.cpp
git submodule update --init --depth=1 --recursive third_party/go-llama.cpp
```

## 2. Build libbinding.a

```bash
bash scripts/setup_llama_cpp.sh --verbose
```

The archive appears under `third_party/go-llama.cpp/build/<arch>/libbinding.a`.

Export the CGO flags:

```bash
source <(scripts/setup_llama_cpp.sh --export)
```

## 3. Configure the environment

Copy `.env.example` to `.env` and set `FLUXIBRI_BACKEND=llama.cpp`. Provide a small model path via `SMALL_MODEL_PATH`.

## 4. Run tests

```bash
go test ./...
```

Some integration tests may fail if services are unreachable. The core packages should pass.

## Takeaway

After these steps you can run `go build ./cmd/fluxibri` and start the stack with `./fluxibri dev-up` for CPU inference.
