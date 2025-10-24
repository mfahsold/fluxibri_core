---
title: "Fluxibri Core Architecture Summary"
summary: "Architecture overview for Claude Code and AI contributors - core packages, CLI, build system, testing, data flow, and configuration"
updated: 2025-10-21
---

# Fluxibri Core Architecture Summary

This document provides a high-level architecture overview for Claude Code and AI contributors.

## 1. Core Package Organization

Fluxibri's 75+ packages in `pkg/` are organized by functional domain:

**Orchestration & Query Processing**: `orchestrator/` (query classification, latent reasoning, worker cascade), `backendselector/` (backend selection logic), `worker/` (worker lifecycle and operations), `workerregistry/` (distributed worker registration)

**Inference & LLM Services**: `llm_service/` (multi-backend abstraction for llama.cpp/vLLM/SGLang), `backends/` (backend implementations), `latentreasoner/` (latent space reasoning for 50-80% token reduction)

**Retrieval & Search**: `retriever/` (document retrieval with multi-backend fallback), `warpstore/` (Warp-Core high-performance vector indexing with SIMD/GPU), `embedding/` (vector embeddings with automatic backend selection), `webresearch/` (web search pipeline)

**Infrastructure**: `config/` (type-safe configuration with env vars, .env files, validation), `redis/`, `redisstream/` (Redis state management), `grpcutil/` (gRPC utilities, TLS, credentials), `logging/` (structured logging), `metrics/` (observability)

**Specialized Features**: `voice/` (WebRTC audio), `voicesvc/` (voice processing service), `honeybadger/` (energy-aware load balancing), `deepresearch/` (complex reasoning), `memvid/` (video-based document storage)

## 2. Command-line Interface

The main CLI entry point is `/cmd/fluxibri/main.go` using Cobra framework. The `fluxibri` command provides:

**Query Interface**: `ask` (interactive RAG queries), `prompt` (direct LLM), `voice` (speech-to-text/text-to-speech)
**Infrastructure**: `up/down` (TUI-based stack orchestration), `check` (environment validation), `logs` (service monitoring), `energy` (power mode management)
**Worker Management**: `model` (model operations), `nodes` (cluster status), `monitor` (real-time dashboard)
**Subcommands in `commands/`**: `status.go`, `version.go`, `cleanup.go`, `monitor.go`, `logs.go` for operational workflows

## 3. Build System

The Makefile orchestrates a multi-stage build with intelligent change detection:

**Go Build**: `make build` compiles CLI and services; `make build-only` skips dependency checks; `make build-dev` includes debug symbols
**CGO & llama.cpp**: `make llama` builds llama.cpp C++ bindings; CGO-gated packages auto-skip if llama unavailable
**Docker**: `make docker` builds images for orchestrator, workers (micro/small/big), retriever, voice services
**Testing**: `make test` (full suite with CGO), `make test-quick` (fast library tests, change-detection via `.qs_*_stamp` files), `make test-quick-cgo` (CGO-specific packages)
**Pre-commit**: `make precommit` runs formatting, linting, static checks; enforces Markdown front matter

## 4. Testing Strategy

Tests follow a hierarchical pattern organized by concern:

**Unit Tests** (`./pkg/...`): Table-driven tests in `*_test.go` files; fast, CGO-optional, change-tracked
**Integration Tests** (`./tests/`): Docker-based contract tests (API, multi-worker), SIFT1M benchmarks, LLM service link tests
**Test Patterns**: Harness-based (e.g., `tests/latentreasoner/harness.go`), stub backends for fast iteration, mock Redis/gRPC services
**Change Detection**: `make test-quick` runs only changed packages; stamp files (`logs/.qs_quicktests_stamp`) track modification times
**Core Fast Loop**: `QUICKSTART_TEST_MODE=core make test-quick-core` tests `pkg/config`, `pkg/orchestrator`, `pkg/voice`, `pkg/voicesvc`, `tests`

## 5. Data Flow

User input flows through a sophisticated multi-stage pipeline:

1. **Query Intake**: CLI or gRPC receives query → `cmd/fluxibri/commands/common.go` parses, `orchestrator/` classifies complexity
2. **Query Classification**: Determines type (math, code, factual, reasoning, creative) → adaptive retrieval strategy (Self-RAG bypass for context-free queries)
3. **Retrieval Stage**: `retriever/` fetches documents via Warp-Core vector search → evidence gating filters low-quality results
4. **Latent Reasoning**: For complex queries, `latentreasoner/` applies latent space transformations (50-80% token reduction)
5. **Worker Selection**: `backendselector/` routes to optimal tier (micro/small/big) based on complexity, energy policy, resource availability
6. **LLM Generation**: `llm_service/` abstracts backend (llama.cpp/vLLM/SGLang) → stream response to user
7. **Post-Processing**: Optional self-verification, retry logic, energy tracking via `honeybadger/` orchestration

## 6. Key Technologies & Dependencies

**Core Runtime**: Go 1.21+, gRPC (service discovery, worker communication), Redis (state, queues, distributed locks)
**LLM Backends**: llama.cpp (GGUF models, CPU/GPU), vLLM (fast inference), SGLang (structured generation)
**Inference Optimization**: Warp-Core (vector indexing with SIMD), latent space computing, min-P sampling, chain-of-thought
**Audio/Voice**: WebRTC, STT/TTS, sub-1.5s latency pipelines
**Containerization**: Docker, docker-compose with multi-node orchestration, HAProxy load balancing
**Observability**: Structured JSON logging, OpenTelemetry hooks, metrics export
**External Integrations**: Hugging Face (model downloads), SearxNG (web search), OpenAI-compatible API bridge

## 7. Configuration Management

Configuration uses a hierarchical, DRY design with eight modular `.env.*` fragments:

**Sources** (precedence: env vars > .env files > defaults): Environment variables override; `.env` tracked in git (shared defaults); `.env.local` gitignored (machine-specific, secrets)
**Fragments**: `.env.system` (paths, build), `.env.redis` (topology, queues), `.env.grpc` (TLS, endpoints), `.env.warp` (retrieval tuning), `.env.workers` (tier routing), `.env.timeouts` (event-based rails), `.env.energy` (scheduling), `.env.models` (cache paths)
**Type-Safe Loading** (`pkg/config/config.go`): `LoadStructured()` unmarshals into `FluxibriConfig` with validation; helpers like `RedisAddr()`, `JobTimeout()` provide type-safe access
**Validation**: `pkg/config/validation.go` enforces required fields, valid ranges, helpful error messages
**Docker Integration**: `docker-compose.yml` via `--env-file` flag (auto-expanded by `install_stack.go`); containers use `/models` mount overriding `MODEL_CACHE`

---

**For Contributors**: See `AGENTS.md` for repo rules, `docs/technical/guides/Script_Atlas.md` for build workflows, and `README.md` for operational guides. Run `make precommit` before commits; use `make test-quick` for fast feedback loops.
