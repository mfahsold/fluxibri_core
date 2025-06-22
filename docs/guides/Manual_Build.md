---
title: Manual Build Guide
summary: How to compile Fluxibri with local llama bindings and run tests on the CPU.
updated: 2025-07-31
---

# Manual Build Guide

*A hummingbird darts across your terminal, eager to see Fluxibri take flight.*

This page collects all steps to build the project without Docker. The commands assume a Unix-like system with Go 1.24 and `cmake` installed.

## 1. Fetch the sources

```bash
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
git submodule update --init --depth=1 third_party/go-llama.cpp third_party/llama.cpp
```

## 2. Build `libbinding.a`

```bash
bash scripts/setup_llama_cpp.sh --verbose
source <(scripts/setup_llama_cpp.sh --export)
```

The helper copies a CUDA patch into the submodule when needed and stores the static library under `third_party/go-llama.cpp/build/<arch>/libbinding.a`.

## 3. Configure the environment

Create `.env` from the template and set `SMALL_MODEL_REPO` or `SMALL_MODEL_PATH` to a local model file.

```bash
cp .env.example .env
# edit the file with your paths
```

For CPU inference leave `BUILD_TYPE` empty. The exported CGO flags link the library automatically.

## 4. Run the tests

```bash
go test ./...
```

All packages should build now that the binding is available. Use `pre-commit run --files <changed files>` before committing changes.

## 5. Start the stack

```bash
bash scripts/dev_startup.sh
```

Workers load their models from the paths defined in `.env`. Send a prompt with:

```bash
go run ./cmd/fluxibri prompt "hello"
```

## Takeaway

Once the library is built and CGO flags are exported, Fluxibri can run entirely from source on a single machine. Future automation may wrap these steps inside Docker, but verifying a manual build helps track down environment issues early.

