---
title: Dev Up Workflow
summary: Robust steps to compile the CLI and launch the development stack.
updated: 2026-12-12
---

# Dev Up Workflow

*A bold hummingbird charts the first flight.*

This guide summarises the initial build process for the Go stack and how to start the services reliably.

All other guides reference this document so the steps remain in sync. Update this page first whenever build or startup commands change.

## 1. Fetch dependencies
*Our hummingbird gathers the tools.*

```bash
# Clone and prepare Go modules
git clone https://github.com/mfahsold/llm_local.git
cd llm_local
go mod tidy
scripts/install_go_local.sh
scripts/setup_llama_cpp.sh --arch $(uname -m)
source local_env/llama_env.sh
```

Run `go version` to verify Go 1.24 or newer. When Go is missing the
helper `scripts/install_go_local.sh` installs the toolchain and compiles
`llama.cpp` automatically.

## 2. Build the CLI
*With wings ready, the build begins.*

```bash
go build -o fluxibri ./cmd/fluxibri
./fluxibri install --yes -v
```

The command produces the `fluxibri` binary in the repository root. Add `$PWD` to
your `PATH` so subsequent steps can call it directly. The installer fetches
Docker, Redis and other prerequisites automatically.

## 3. Install hooks and download models
*Hooks secure the nest.*

```bash
sudo apt install pre-commit || pip install --user --break-system-packages pre-commit
pre-commit install
cp .env.example .env
./fluxibri model env --download
```

`fluxibri install` already installs `pre-commit` when needed. The commands above
activate the hook, copy `.env` and fetch the small model defined there. The
weights end up under `$MODEL_CACHE`.

## 4. Build and start the stack
*The stack takes flight.*

```bash
./fluxibri devstack --build -v
```

This builds the container images, verifies prerequisites via `fluxibri check --strict` and launches the orchestrator, workers and Redis. Subsequent runs can reuse the images with `./fluxibri up`.

## 5. Run tests
*A final flutter checks stability.*

```bash
CGO_ENABLED=1 go test ./...
```

Failures often indicate that `llama.cpp` was not built or `CGO_LDFLAGS` are missing. Re-run `scripts/setup_llama_cpp.sh` and `source local_env/llama_env.sh` if you encounter linker errors.

**Takeaway:** Install Go once, build the CLI, fetch the models and then run `fluxibri devstack --build -v` to start developing.
