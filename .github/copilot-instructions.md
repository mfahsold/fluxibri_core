# Copilot & AI Agent Instructions for Fluxibri

## Project Overview
- **Fluxibri** orchestrates lightweight language models (LLMs) across distributed, everyday hardware (PCs, Raspberry Pi, etc.).
- The system is modular: each major function (worker, orchestrator, retriever, context builder, energy manager) is a separate Go binary under `cmd/`.
- Data flows via gRPC, Redis, and file-based model caches. Embeddings and context are managed in custom formats (see "Warp-Core").
- Documentation is extensive and lives in `docs/`—always check for a relevant guide before making changes.

## Key Workflows
- **Build & Setup:**
  - Use `bash scripts/quickstart.sh` for a full local setup (installs tools, fetches submodules, builds, runs tests, launches stack).
  - Manual build: initialize submodules, run `scripts/setup_llama_cpp.sh`, then build with `ko build ./cmd/<component>`.
  - Use `make check-prereqs` to verify environment and dependencies.
  - All Go builds require `CGO_ENABLED=1` and the `llama` build tag.
- **Testing:**
  - Run `go test -tags llama ./...` for unit tests; use `-tags integration` for integration tests.
  - Use `pre-commit` before every commit; hooks are enforced.
- **Running the stack:**
  - Use `docker compose -f deploy/compose/docker-compose.yml up -d` to launch services.
  - Use `.env` for all configuration; see example and comments in that file.
- **Model Management:**
  - Model files are stored in `MODEL_CACHE` (see `.env`). Ensure paths exist and are writable.
  - Use `scripts/setup_llama_cpp.sh` and `scripts/build_llama_examples.sh` for model and binding setup.

## Conventions & Patterns
- **Docs:** All documentation uses a playful, hummingbird-themed style. Start sections with a poetic hook, then technical details, then a clear takeaway.
- **Code:** Go code is organized by service in `cmd/`, with shared logic in `pkg/`. Use idiomatic Go, but follow project-specific patterns (see `AGENTS.md`).
- **AI/LLM Agents:**
  - Always read and follow `AGENTS.md` before making changes.
  - Mention `AGENTS.md` in PRs to confirm compliance.
  - Never bypass `pre-commit`.
- **External Integration:**
  - Redis is required (see `.env` for password and host).
  - Prometheus metrics are exposed on `$PROM_PORT`.
  - Model registry and cache are configurable for local or networked use.

## Key Files & References
- `README.md`: High-level overview, quickstart, and troubleshooting.
- `AGENTS.md`: Canonical agent and contributor rules.
- `.env`: All runtime configuration (models, Redis, ports, etc.).
- `cmd/`: All main services/binaries.
- `docs/`: In-depth guides, troubleshooting, and architecture.
- `scripts/`: Helper scripts for setup, build, and environment checks.

## Examples
- Build a worker: `ko build ./cmd/worker_small`
- Run all tests: `go test -tags llama ./...`
- Start stack: `docker compose -f deploy/compose/docker-compose.yml up -d`
- Check environment: `make check-prereqs`

---
For more, see `docs/technical/guides/Dev_Up_Workflow.md` and always check for updated instructions in `README.md` and `AGENTS.md`.
