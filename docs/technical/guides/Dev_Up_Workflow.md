---
title: Dev Up Workflow
summary: Robust steps to compile the CLI and launch the development stack.
updated: 2026-12-12
---

*A humble hummingbird ushers us in.*

# Dev Up Workflow

*A bold hummingbird charts the first flight.*

This guide summarises the initial build process for the Go stack and how to start
the services reliably. The commands are pulled from a shared snippet so every
guide stays in sync. Copy the block below or run it step by step.

--8<-- "../snippets/quickstart_commands.md"

*A quick chirp before takeoff.* The repository now ships with a `.mise.toml` that enables idiomatic version files for Python. Run `mise trust` once after cloning so the setting takes effect. Older mise versions still support `mise settings add idiomatic_version_file_enable_tools python` when the file is missing.

## Steps explained

1. **Fetch dependencies** – `scripts/install_go_local.sh` installs Go and builds
   `llama.cpp`. Run `go mod tidy` and `scripts/setup_llama_cpp.sh` to prepare the
   environment. When the `third_party/llama.cpp` directory is missing,
   `setup_llama_cpp.sh` now fetches the submodule automatically so a fresh clone
   compiles without extra steps.
2. **Build the CLI** – `scripts/quickstart.sh` compiles the binary before calling
   `fluxibri devstack --build`. Use `go build -tags llama -o fluxibri ./cmd/fluxibri`
   only for custom builds or cross‑compilation. Afterwards run
   `./fluxibri install --yes -v` and then `scripts/setup_redisearch.sh` to fetch
   Docker, Redis and the RediSearch module when needed.
3. **Install hooks and download models** – enable pre-commit, copy `.env` and
   fetch the sample model via `./fluxibri model env --download`.
   *Our hummingbird consults the cache before fetching anew.* `fluxibri devstack`
   first uses files under `${MODEL_CACHE}`. When `MODEL_CACHE_SERVER` is defined
   it mounts the share with `scripts/mount_model_cache.sh` and only offers to
   download weights when the paths remain empty.
4. **Build and start the stack** – `./fluxibri devstack --build -v` verifies
   prerequisites and launches the services. Subsequent runs can reuse the images
   with `./fluxibri up`.
5. **Run tests** – `CGO_ENABLED=1 go test -tags llama ./...` ensures the
   bindings work.

Failures often indicate that `llama.cpp` was not built or `CGO_LDFLAGS` are missing.
Re-run `scripts/setup_llama_cpp.sh` and `source local_env/llama_env.sh` if you
encounter linker errors.

**Takeaway:** Install Go once, build the CLI, fetch the models and then run
`fluxibri devstack --build -v` to start developing.
