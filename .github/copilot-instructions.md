---
title: "Copilot & AI Agent Instructions"
summary: Canonical editor hints for AI assistants; see AGENTS.md for rules
updated: 2025-10-03
---

## Copilot & AI Agent Instructions for Fluxibri

Use this as a concise, project-specific cheat sheet. The canonical rules live in `AGENTS.md`.

### Architecture (big picture)
- Modular Go services under `cmd/`: orchestrator, retriever, workers (micro/small/voice), API, chat TUI.
- Retrieval uses Warp‑Core: embeddings split + residuals stored as MP4 frames for GPU decoding (see `docs/technical/concepts/*Warp_Core*`).
- Data flow: gRPC between services, Redis as the backbone, local file caches for models.
- **NEW**: Web research via `pkg/web/searxng` (SearxNG client) + `pkg/web/extract` (content extraction).
- **NEW**: Advanced reranking: RRF (Reciprocal Rank Fusion) in `pkg/retriever`, ONNX cross-encoder in `pkg/rerank`.
- **NEW**: Latent reasoning system with activation steering hooks in `internal/llama/hooks/` and policy in `pkg/orchestrator/latent_reasoner.go`.

### Core workflows (ENDUSER PATH)

**ALWAYS test like the enduser does:**
1. **Build**: `./scripts/quickstart.sh --force-build --prebuild-all`
2. **Launch**: `./fluxibri up` (interactive TUI with menu)
3. **Select "Quick Up"** from TUI menu to start stack
4. **Test**: Use TUI Monitor/Logs or `./fluxibri ask "test"`

**Other workflows:**
- **Preferred build method**: Always use `./scripts/quickstart.sh` for builds. This is the canonical, tested build path.
- Setup (one-shot): `bash scripts/quickstart.sh` (installs tools, builds `llama.cpp`, runs tests).
- Full rebuild (on linker errors): `./scripts/quickstart.sh --force-build --prebuild-all` (rebuilds llama libraries and all artefacts)
- Build llama backend: `scripts/setup_llama_cpp.sh` → sources `local_env/llama_env.sh` with CGO/pkg-config flags.
- Build Go (local): `CGO_ENABLED=1 go build -tags llama ./cmd/fluxibri` (only after quickstart build, NOT for testing)
- Tests: fast `make test-quick`; full CGO+llama `make test`; smoke `make smoke`. Always run `make precommit` before commits.
- Start dev stack: **NEVER use `docker compose` directly** - always use `./fluxibri up` (interactive TUI)
- Environment: configure `.env` (models, ports, Redis). Many scripts honor `.env.local` for machine overrides.

**TUI modes:**
- Interactive (default): `./fluxibri up` - shows menu, requires terminal
- Quick: `./fluxibri up --quick` - starts stack immediately
- Non-interactive: `./fluxibri up --non-interactive` - headless for automation

### Integration specifics
- **Environment Configuration (MANDATORY)**: **Always use Viper** for config access. Call `config.LoadAll()` once at program start. Use `viper.GetString()`, `viper.GetInt()`, `viper.GetBool()` for type-safe access—**never** `os.Getenv()` for application config. Hierarchy: ENV vars > `.env.local` > `config.toml` > `.env` > defaults. See `docs/technical/guides/Config_Pattern_Comparison.md`.
- **Build Configuration**: **Never hardcode build parallelism**. Use Viper-based config: `config.MakeJobs()` or `config.CMakeBuildParallelLevel()` in Go; `go run ./cmd/config_helper make_jobs` in shell scripts. Default: `0` (auto-detect). Override via `.env.local`, `config.toml`, or env vars. See `docs/technical/guides/Build_Configuration.md`.
- Hugging Face: set `HF_TOKEN` (optionally `HUGGINGFACE_TOKEN`) in `.env` AND run `huggingface-cli login`. If 401 occurs, `huggingface-cli whoami` then re‑login.
- TLS in dev: pass `--insecure` to workers or configure `GRPC_CERT_FILE`/`GRPC_KEY_FILE` (see `scripts/setup_tls.sh`).
- Third‑party code: never modify `third_party/`; patch upstream instead.
- **Web Research**: Configure `SEARXNG_ENDPOINT` (default: https://searx.be/search) or `BRAVE_API_KEY`. Set `WEB_RESEARCH_ENABLED=1` and `WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng` for fallback chain. Archive backends: `WEB_RESEARCH_ARCHIVE_BACKENDS=redis,warp`.
- **Reranking**: Use `RERANK_PROVIDER` env var: `overlap` (lightweight token overlap), `rrf` (Reciprocal Rank Fusion), `onnx` (cross-encoder), or `llama-server` (default, uses llama.cpp rerank endpoint). Enable with `RERANK_ENABLE=1`. Configure model: `RANKER_MODEL_NAME=cross-encoder/ms-marco-MiniLM-L-6-v2`.
- **Latent Reasoning**: Enable with `LATENT_REASONER_ENABLED=1` (default). Steering vectors loaded from `/models/cot_steering_vector.bin` when available. Configure ONNX runtime: `LATENT_MODEL_PROVIDER=cpu|cuda|tensorrt`. Hooks live in `internal/llama/hooks/`, policy in `pkg/orchestrator/latent_reasoner.go`. **ONNX Export**: Quickstart auto-exports PyTorch Perceiver to ONNX via `scripts/export_perceiver_onnx.py` if PyTorch available (first-time ~2-3 min), else uses PerceiverLite CPU fallback. Manual export: `make export-latent-model`. Configure: `LATENT_MODEL_EXPORT_ENABLED=1` (default).

### Project conventions
- Markdown front matter is mandatory: `title`, `summary`, `updated` (YYYY-MM-DD). The `check-front-matter` pre‑commit hook enforces this.
- Use `CGO_ENABLED=1` and `-tags llama` for any code touching Llama; static checks may skip CGO‑gated packages if llama isn’t present (`make static`).
- Add a `[Unreleased]` note to `CHANGELOG.md` for substantive changes; mention `AGENTS.md` in PRs.

### Pointers & examples
- Health/preflight: `make check-prereqs` and `go run ./cmd/check_llama_env`.
- Run TUI quickly: `./fluxibri up --preflight --quick` (or `go run ./cmd/fluxibri up --preflight --quick`).
- Key dirs: `cmd/` (binaries), `pkg/` (libraries), `scripts/` (setup/tests), `deploy/compose/` (compose), `third_party/llama.cpp/` (C++ backend), `docs/`.

If something here seems off or missing for your task, check `AGENTS.md` and `README.md`, then file a short doc fix PR.
- **Run all tests**: `go test -tags llama,integration ./...`
- **Check environment**: `make check-prereqs`
- **Start the stack**: `fluxibri up` or `docker compose -f deploy/compose/docker-compose.yml up`
