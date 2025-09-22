---
title: "Copilot & AI Agent Instructions"
summary: Canonical editor hints for AI assistants; see AGENTS.md for rules
updated: 2025-09-22
---

## Copilot & AI Agent Instructions for Fluxibri

> Canonical rules for automated contributors live in `AGENTS.md`. This file mirrors key points for editor assistants and is not exhaustive.

## Project Overview
- **Fluxibri** orchestrates lightweight language models (LLMs) across distributed, everyday hardware (PCs, Raspberry Pi, etc.).
- The system is modular: each major function (worker, orchestrator, retriever, context builder) is a separate Go binary under `cmd/`.
- **Warp-Core Architecture**: Embeddings are stored in a compressed format called "Warp-Core," where vectors are split and residuals are stored as MP4 frames for GPU decoding. This is a key concept for data retrieval.
- Data flows via gRPC, Redis, and file-based model caches.

## Key Workflows
- **Initial Setup:**
  - The primary method for a full local setup is `bash scripts/quickstart.sh`. This script installs tools, fetches submodules, builds `llama.cpp`, runs tests, and launches the Docker Compose stack.
- **Building `llama.cpp` (Crucial Prerequisite):**
  - The C++ backend must be built before any Go commands will work. This is handled by `scripts/setup_llama_cpp.sh`.
  - This script creates `local_env/llama_env.sh`. **You must `source local_env/llama_env.sh`** for the Go compiler to find the necessary CGO flags.
- **Building Go Binaries:**
  - All Go builds require `CGO_ENABLED=1` and the `llama` build tag.
  - Example: `CGO_ENABLED=1 go build -tags llama ./cmd/fluxibri`
- **Testing:**
  - Docs-only or nocgo checks: `make test-quick`
  - Full suite (with CGO + llama): `make test`
  - Always run pre-commit: `make precommit` (or `pre-commit run --all-files`)
- **Running the Stack:**
  - Use `docker compose -f deploy/compose/docker-compose.yml up -d` to launch services.
  - Alternatively, use the project's CLI: `fluxibri up`.
  - All runtime configuration is managed in `.env`.

## Conventions & Patterns
- **Documentation Style:** Technical docs are concise and direct; marketing pages may open with a short hummingbird hook. See `docs/technical/guides/Writing_Style_Guide.md`.
- **Front matter:** Every Markdown file must start with YAML front matter containing `title`, `summary`, and `updated` (YYYY-MM-DD). Update `updated` on edits. The `check-front-matter` hook enforces this and requires English text.
- **Changelog:** For any substantive change, add an entry to `CHANGELOG.md` under `[Unreleased]`.
- **AI/LLM Agents:**
  - Always read and follow `AGENTS.md` before making changes.
  - Mention `AGENTS.md` in PR descriptions to confirm compliance.
  - Supplemental machine-readable context: `docs/AGENT_README.xml`.

## Key Files & References
- `README.md`: High-level overview and quickstart.
- `AGENTS.md`: Canonical rules for all contributors (human and AI).
- `.env`: All runtime configuration (models, Redis, ports, etc.).
- `cmd/`: Main Go services/binaries.
- `scripts/`: Helper scripts for setup, build, and environment checks.
- `docs/`: In-depth guides, architecture, and troubleshooting.
- `third_party/llama.cpp/`: The core C++ submodule for LLM operations.

## Examples
- **Full local setup**: `bash scripts/quickstart.sh`
- **Build the main CLI**: `CGO_ENABLED=1 go build -tags llama ./cmd/fluxibri`
- **Run all tests**: `go test -tags llama,integration ./...`
- **Check environment**: `make check-prereqs`
- **Start the stack**: `fluxibri up` or `docker compose -f deploy/compose/docker-compose.yml up`
