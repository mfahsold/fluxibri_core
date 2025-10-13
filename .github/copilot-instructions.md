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
  - `FLUXIBRI_BACKEND=llama.cpp` (default) → `pkg/llm_service/llama_native.go` (581 lines CGO)
  - Build tags: `//go:build cgo && llama` - must compile with `-tags llama`
  - Direct memory access, no network overhead, 5-10× faster than HTTP
  - Model loading: `/models/*.gguf` files loaded into process memory
- **Future Migration**: vLLM planned for Phase 2 (not yet deployed)
  - worker_pico: ONNX (CPU-only fallback)
  - worker_micro/small/big: vLLM when available
  - Config: `deploy/config/backends.yaml.example` (roadmap only)
- **Common Pitfall**: Don't assume HTTP llama-server is running. Backend selection in `pkg/llm_service/service.go:NewFromEnv()` has explicit `case "llama.cpp", "llama":` that routes to CGO bindings.

**Warp-Core Pipeline** (50-80% token reduction):
1. Embeddings → PCA compression (Y/Cb/Cr color-space analogy)
2. Y-channel indexed via IVF-PQ or learned index (100× query speedup at >10k vectors)
3. Residuals (Cb/Cr) stored as NV12 MP4 frames for GPU-accelerated decode
4. Query: fast Y-search → residual refinement → PQ/AVQ/YCbCr three-stage ranking
5. See `pkg/warpstore/store.go` (4000+ lines, core logic in `BuildWithOptions`)

**Data Flow Critical Path**:
```
User Query → API (8100) → Orchestrator (9000) → Worker (llama.cpp/vLLM/SGLang)
                ↓
        Retriever (9001) → Warp-Core index → Context + Latent steering
                ↓
        Redis (6379) → Job queue, node registry, latent snapshots
```

**Multi-Backend Strategy** (Roadmap - NOT YET DEPLOYED):
- **Current Default**: llama.cpp CGO bindings (in-process)
  - Build: `CGO_ENABLED=1 go build -tags llama`
  - Config: `FLUXIBRI_BACKEND=llama.cpp` (default)
  - Implementation: `pkg/llm_service/llama_native.go` (581 lines)
- **Future Backends** (Phase 2+, configured but not active):
  - **vLLM**: CUDA-only, 71% faster throughput (planned for micro/small/big)
  - **ONNX**: CPU-only for worker_pico
  - **SGLang**: 6.4× throughput for structured outputs (Phase 3)
- **Backend Selection**: `pkg/llm_service/service.go:NewFromEnv()` has explicit cases:
  ```go
  case "llama.cpp", "llama":  // ← DEFAULT, routes to CGO
      return NewLLama(modelPath)
  case "llama-server":        // ← HTTP fallback if needed
      return NewLlamaServer(url)
  case "vllm", "tensorrt":    // ← Future Phase 2
      return NewVLLM(url), nil
  ```
- **Debug Logging**: Recent fix added emoji-tagged logs (🔧 🔴 ✅) for backend selection visibility

## Critical Developer Workflows

**Enduser Test Path (MANDATORY for validation)**:
```bash
# 1. Build everything (CLI + Docker images)
./scripts/quickstart.sh --force-build --prebuild-all

# 2. Launch interactive TUI
./fluxibri up

# 3. Select "Quick Up" from menu (auto-detects missing images, starts stack)

# 4. Test inference
./fluxibri ask "hello world"
```

**NEVER**:
- Use `docker compose` directly (TUI manages orchestration)
- Use `go build` for testing (quickstart.sh is canonical path)
- Hardcode `TAG=latest` in `.env` (use git hash: `$(git rev-parse --short HEAD)`)

**Build System Details**:
- `./scripts/quickstart.sh` handles all dependencies: llama.cpp CMake build → CGO flags in `local_env/llama_env.sh` → Docker Bake with cache layers → Go binaries with `-tags llama`
- CGO linker auto-fixes: `-lstdc++` (C++ stdlib), `-lgomp -fopenmp` (OpenMP) appended via `pkg/config/env.go` if missing from llama.pc
- ARM builds: `LLAMA_ARM_BASELINE=armv8-a` (default), LTO disabled (upstream crash workaround)
- Cross-compile: `QUICKSTART_STACK_PLATFORMS="linux/amd64,linux/arm64"` or `./fluxibri install stack --platform`

**Test Infrastructure**:
- Fast tests: `make test-quick` (no CGO, unit tags, <1s enforcement with `ENFORCE_TIMING=1`)
- Full tests: `make test` (CGO+llama, integration, requires quickstart build)
- Precommit: `make precommit` (front-matter hook validates Markdown YAML, runs static checks)
- Global fixtures: `TestMain` pattern for shared Redis/miniredis (6000× speedup example: `pkg/orchestrator/server_test.go`)
- Isolation: `cleanRedisForTest(t, keys...)`, `t.TempDir()`, `t.Setenv()` (never `NO_DOTENV`)

## Project-Specific Conventions

**Configuration (MANDATORY Viper pattern)**:
- Init: `config.LoadAll()` once in `main()` (loads `.env`, `.env.local`, `config.toml`, sets defaults)
- Access: `viper.GetString()`, `viper.GetInt()`, `viper.GetBool()` (NEVER `os.Getenv()` for app config)
- Hierarchy: ENV vars > `.env.local` > `config.toml` > `.env` > `viper.SetDefault()`
- Helpers: `config.GetStringWithFallback()`, `config.MustGetString()`, `config.MakeJobs()`, `config.CMakeBuildParallelLevel()`
- Tests: `viper.Reset()` + `t.Setenv()` for isolation
- Ref: `docs/technical/guides/Config_Pattern_Comparison.md`

**Markdown Documentation**:
- Front matter required: `title`, `summary`, `updated` (YYYY-MM-DD format)
- Exception: `docs/technical/reference/generated/**` (auto-generated, hook skips)
- Hook: `check-front-matter` enforces during precommit
- Example:
  ```yaml
  ---
  title: "Feature Name"
  summary: One-sentence purpose
  updated: 2025-10-11
  ---
  ```

**Changelog/Commit Discipline**:
- Add `[Unreleased]` entry to `CHANGELOG.md` for all substantive changes
- Group by New/Changed/Fixed, reference ticket IDs (e.g., `RET-03`, `ORC-10`)
- Commit messages: scoped, imperative, include ticket ID
- PR description: mention `AGENTS.md` to confirm you followed rules

**Third-Party Code**:
- NEVER modify `third_party/` directly (propose upstream patches)
- llama.cpp updates: `./scripts/update_third_parties.sh --dependency llama.cpp` (auto-rollback on test failures)
- Version tracking: `.third_party_versions.json`, update log: `logs/third_party_updates.log`

## Integration Points

**gRPC Service Communication**:
- Orchestrator (9000), Retriever (9001), Workers (ephemeral ports registered in Redis)
- TLS: self-signed certs auto-generated in `certs/` by quickstart, or `--insecure` for dev
- Credentials helper: `pkg/grpcutil/credentials.go` (reused by API bridge, CLI, workers)
- Health checks: `grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check`

**Redis Backbone** (port 6379):
- Job queue: `fluxibri:jobs:pending` (stream), `fluxibri:jobs:status:<id>` (hash)
- Node registry: `fluxibri:nodes:<id>` (hash with heartbeat TTL, supported backends list)
- Latent snapshots: `*.latent.json` metadata cached with checksums
- Context cache: optional `fluxibri:warp:ctx` (prefix configurable via `WARP_CONTEXT_CACHE_PREFIX`)

**Model/File Paths** (convention):
- Models: `/models/` (mounted read-only in workers)
- Embeddings: `/models/embeddings/all-MiniLM-L6-v2_quantized.onnx` (ONNX)
- Warp index: `context_builder/*.warp.gob` (metadata), `*.warp.mp4` (residuals), `*.warp.raw` (optional exact vectors)
- Latent steering: `/models/cot_steering_vector.bin` (loaded if present)

**Web Research**:
- SearxNG: port 8888 (compose service), env: `SEARXNG_ENDPOINT`, `WEB_RESEARCH_ENABLED=1`
- Fallback chain: `WEB_RESEARCH_PROVIDER_PRIORITY=brave,searxng` (brave requires `BRAVE_API_KEY`)
- Archive: `WEB_RESEARCH_ARCHIVE_BACKENDS=redis,warp`

**Energy-Aware Scheduling**:
- Modes: eco/balanced/performance (env: `ENERGY_MODE`, CLI: `./fluxibri energy mode eco`)
- Honey Badger: `pkg/honeybadger` reads grid pricing signals (future: battery/solar integration)
- GPU gating: `pkg/warpstore/energy` gates decode by mode + live telemetry (NVML/ROCm-SMI)

## Debugging & Troubleshooting

**Common Build Failures**:
- `401 Unauthorized` on model download → verify `HF_TOKEN` in `.env`, run `huggingface-cli whoami`, re-login
- CGO linker errors (`undefined reference to GOMP_*`, `operator new`) → rerun `./scripts/quickstart.sh --force-build` (auto-fixes missing `-lgomp`/`-lstdc++`)
- `TAG` mismatch → check `curl http://localhost:5000/v2/<service>/tags/list` shows git hash, not "latest"
- Missing `up` subcommand → rebuild CLI: `./scripts/quickstart.sh --build-only` (legacy `bin/` copies don't auto-update)
- **Docker image not updating with code changes** → Docker may cache layers even with `--no-cache`
  - Check running container image: `docker inspect compose-worker_small-1 | grep Image`
  - Verify new image exists: `docker images | grep worker_small` (check timestamp)
  - Force rebuild: `docker compose -f deploy/compose/docker-compose.yml build --no-cache worker_small`
  - **Critical**: After rebuild, MUST restart container: `docker compose -p compose restart worker_small`
  - Verify new code loaded: Check logs for recent diagnostic messages (e.g., emoji-tagged logs)

**Health/Preflight**:
- `make check-prereqs` (validates Go, Docker, llama.cpp build deps)
- `./fluxibri up --preflight` (checks artefacts, writes logs to `logs/tui_preflight_*.log`)
- `go run ./cmd/check_llama_env` (verifies CGO flags, pkg-config output)

**Live Debugging**:
- Logs: `./fluxibri up` TUI shows Monitor/Logs panel (or `docker logs compose-orchestrator-1`)
- Metrics: Prometheus (port 9090, profile: monitoring), Grafana (port 3000)
- Redis CLI: `docker exec -it compose-redis-1 redis-cli` (inspect `KEYS fluxibri:*`, `XLEN fluxibri:jobs:pending`)
- gRPC introspection: `grpcurl -plaintext localhost:9000 list` (requires reflection, enabled in dev)

**Debugging Worker Inference Issues** (Real Example - October 2025):
- **Symptom**: Queries return "unable to derive an answer" with confidence=0
- **Wrong Hypothesis**: Orchestrator validation too strict (❌ time sink!)
- **Actual Root Cause**: Worker backend misconfiguration (HTTP connection refused)
- **Debug Pattern**:
  1. Add temporary logging to `pkg/orchestrator/worker_cascade.go` to inspect Redis job results:
     ```go
     logging.Logger.Sugar().Infow("🔍 RAW_RESULT_JSON",
         "job_id", j.JobID,
         "json_preview", truncateString(resultStr, 200),
     )
     ```
  2. Check worker logs for backend selection: `docker logs compose-worker_small-1 | grep -i backend`
  3. Verify actual service initialization: Look for `LLM_BACKEND_SELECTION` logs with backend type
  4. Test backend directly: `docker exec compose-worker_small-1 ls /models/` (verify model accessible)
- **Key Insight**: Empty worker output is usually backend failure, NOT validation failure
- **Quick Test**: Simple query should work if backend is healthy: `./fluxibri ask "What is 2+2?"`

## Key Directories

- `cmd/`: 60+ binaries (orchestrator, retriever, workers, CLI, context_builder, tooling)
- `pkg/`: Core libraries (warpstore, orchestrator, backends, config, latent, web)
- `scripts/`: Quickstart, setup, tests (`scripts/quickstart/`, `scripts/bootstrap/`, `scripts/tests/`)
- `deploy/compose/`: Docker Compose stack, .env templates, service configs
- `third_party/llama.cpp/`: C++ inference backend (submodule, never modify directly)
- `docs/`: Markdown docs (front-matter enforced, autogen exempt: `docs/technical/reference/generated/**`)

**Critical Files**:
- `pkg/warpstore/store.go`: 4000+ lines, Warp-Core index build/query logic
- `pkg/orchestrator/server.go`: Job routing, worker cascade, energy-aware selection
- `pkg/config/env.go`: Auto-fixes CGO linker flags, Viper initialization
- `docker-bake.hcl`: Multi-stage build definitions, cache layers
- `AGENTS.md`: Canonical rules (this file mirrors key points for in-editor agents)

**Pointers**:
- Run TUI quickly: `./fluxibri up --preflight --quick`
- Check errors: `./fluxibri self-check`, `make check-prereqs`
- Validate config: `go run ./cmd/config_helper make_jobs` (queries Viper from bash)

If something here seems off or missing for your task, check `AGENTS.md` and `README.md`, then file a short doc fix PR.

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
