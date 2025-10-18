---
description: "Canonical editor hints for AI assistants; see AGENTS.md for rules"
applyTo: "**/*.{go,py,sh}"
---

## Copilot & AI Agent Instructions for Fluxibri

Use this as a concise, project-specific cheat sheet. The canonical rules live in `AGENTS.md`.

## Architecture (Essential Mental Model)

**Service Topology**: Orchestrator (job routing) ← Workers (inference, 4 tiers: pico/micro/small/big) → Retriever (Warp-Core index) ← Latent Reasoner (activation steering) + Redis (state backbone) + SearxNG (web research).

**CRITICAL: Backend Architecture Reality Check** (October 2025):
- **ACTUAL STATE**: Workers currently use **llama.cpp CGO bindings** (in-process, no HTTP)
  - `FLUXIBRI_BACKEND=llama.cpp` (default) → `pkg/llm_service/llama_native.go`
  - Build tags: `//go:build cgo && llama` - must compile with `-tags llama`
- **Common Pitfall**: Don't assume HTTP llama-server is running. The default backend routes to CGO bindings. See `pkg/llm_service/service.go:NewFromEnv()`.

**Warp-Core Pipeline** (50-80% token reduction):
- Embeddings are compressed and indexed for fast retrieval. Residuals are stored as MP4 frames for GPU-accelerated decoding.
- See `pkg/warpstore/store.go` for the core logic.

**Data Flow Critical Path**:
`User Query → API (8100) → Orchestrator (9000) → Worker (llama.cpp)`
`Orchestrator → Retriever (9001) → Warp-Core index`
`Orchestrator → Redis (6379) → Job queue, node registry`

## Critical Developer Workflows

**Enduser Test Path (MANDATORY for validation)**:
```bash
# 1. Build everything (CLI + Docker images)
./scripts/quickstart.sh --force-build --prebuild-all

# 2. Launch interactive TUI
./fluxibri up

# 3. Select "Quick Up" from menu (starts the full stack)

# 4. Test inference
./fluxibri ask "hello world"
```

**NEVER**:
- Use `docker compose` directly. The `./fluxibri up` TUI manages orchestration.
- Use `go build` for testing. `./scripts/quickstart.sh` is the canonical path.
- Hardcode `TAG=latest` in `.env`. It should be a git hash.

**Test Infrastructure**:
- Fast tests (no CGO): `make test-quick`
- Full tests (with CGO/llama): `make test`
- Pre-commit checks: `make precommit`

## Project-Specific Conventions

**Code Quality Standards (MANDATORY)**:
- **Implementation Rules**: See `.clinerules/go-code-quality-implementation-rules.md` for concrete enforceable patterns
- **Quality Standards**: See `.clinerules/go-code-quality-standards.md` for high-level guidelines
- **Error Handling**: Always use `fmt.Errorf("context: %w", err)` pattern (Rule EH-001)
- **Interface Segregation**: Maximum 5 methods per interface (Rule IF-001) - **AVOID god interfaces!**
- **Testing Standards**: 80%+ coverage, table-driven tests, parallel execution (Rule TS-001-003)
- **Configuration**: Viper-only access, never `os.Getenv()` (Rule CF-001)

**Configuration (MANDATORY Viper pattern)**:
- **Init**: `config.LoadAll()` once in `main()`.
- **Access**: `viper.GetString()`, `viper.GetInt()`, etc. **NEVER** use `os.Getenv()` for application config.
- **Hierarchy**: ENV vars > `.env.local` > `config.toml` > `.env` > defaults.
- **Reference**: `docs/technical/guides/Config_Pattern_Comparison.md`

**Markdown Documentation**:
- Front matter is required: `title`, `summary`, `updated` (YYYY-MM-DD).
- The `check-front-matter` pre-commit hook enforces this.

## Integration Points

- **gRPC Service Communication**: Orchestrator (9000), Retriever (9001), Workers (ephemeral ports).
- **TLS**: Quickstart auto-generates self-signed certs in `certs/`. Use `--insecure` for local dev if needed. See `pkg/grpcutil/credentials.go`.
- **Redis Backbone** (port 6379): Job queues (`fluxibri:jobs:*`), node registry (`fluxibri:nodes:*`).
- **Models/Files**: Models are in `/models/`, Warp-Core index files are in `context_builder/`.

## Debugging & Troubleshooting

- **CGO linker errors**: Rerun `./scripts/quickstart.sh --force-build`. The script auto-fixes common linker flags (`-lgomp`, `-lstdc++`).
- **Docker image not updating**: Force a rebuild and restart: `docker compose -f deploy/compose/docker-compose.yml build --no-cache <service_name>` followed by `docker compose -p compose restart <service_name>`.
- **Health Checks**: Use `./fluxibri self-check` or `make check-prereqs`.
- **Live Debugging**: Use the Logs panel in the `./fluxibri up` TUI or `docker logs <container_name>`.

## Key Directories

- `cmd/`: All service binaries.
- `pkg/`: Core libraries (`warpstore`, `orchestrator`, `config`).
- `scripts/`: Build, test, and setup scripts.
- `deploy/compose/`: Docker Compose stack definitions.
- `third_party/llama.cpp/`: C++ inference backend (submodule).

If something here seems off or missing for your task, check `AGENTS.md` and `README.md`, then file a short doc fix PR.
