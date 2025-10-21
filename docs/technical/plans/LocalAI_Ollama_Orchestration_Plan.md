---
title: "LocalAI + Ollama Orchestration Migration Plan"
summary: Strategy for retiring llama.cpp workers and standardising Fluxibri on LocalAI and Ollama services
updated: 2025-10-21
---

# LocalAI + Ollama Orchestration Migration Plan

## 1. Goals

- Remove reliance on in-process llama.cpp workers and CGO bindings.
- Make LocalAI the primary (Tier-1) inference runtime, with Ollama as the Tier-2 specialty backend.
- Update orchestrator routing, configuration, and tooling to manage LocalAI and Ollama services exclusively.
- Ensure energy-aware policies and monitoring align with containerised backends.

## 2. Scope

| Area | In Scope | Out of Scope |
| --- | --- | --- |
| Backends | Disable llama.cpp adapter, register LocalAI/Ollama | Maintain PowerInfer, SGLang, others as stubs |
| Services | LocalAI + Ollama Docker services, compose defaults | Kubernetes manifests (documented separately) |
| Configuration | Env vars, quickstart scripts, CLI flags | Removing legacy env var references (phase 2 cleanup) |
| Documentation | README, quickstart, PRD, AGENTS, reference guides | Marketing website |
| Testing | Unit + integration tests for LocalAI/Ollama pipeline | Long-running benchmarks (scheduled later) |

## 3. Architecture Changes

### 3.1 Backend Registry

- Remove `llama.cpp` entries from `deploy/config/backends.yaml`.
- Add/expand LocalAI and Ollama entries with energy metrics.

### 3.2 Orchestrator Routing

- `FLUXIBRI_BACKEND` defaults to `localai`; `ollama` available for specialised routes.
- New selection logic:
  - `localai` handles general asks, low-latency tasks.
  - `ollama` for larger models / specialty tasks (GPTQ, enterprise).
- Add energy policy integration:
  - `GREEN`: full throughput on LocalAI + optional parallel Ollama jobs.
  - `BROWN`: postpone Ollama jobs; LocalAI operates in low-power mode (limit concurrency).

### 3.3 Service Layout

```mermaid
flowchart LR
    user(User/TUI) --> orchestrator
    orchestrator --> localai[LocalAI Service]
    orchestrator --> ollama[Ollama Service]
    localai --> models_localai[(Model Cache)]
    ollama --> models_ollama[(Ollama Library)]
    orchestrator --> energy[Energy Policy Engine]
    energy --> orchestrator
```

## 4. Implementation Phases

| Phase | Tasks | Owners |
| --- | --- | --- |
| Phase 0 – Prep | Lock current llama.cpp state, notify stakeholders, gather integration test requirements | Core |
| Phase 1 – Code | Remove llama.cpp adapter references; add Ollama adapter + metrics; update backend selection | Core |
| Phase 2 – Services | Update compose files to include LocalAI & Ollama services by default | DevOps |
| Phase 3 – Config | Adjust env files, quickstart scripts, CLI defaults | Core |
| Phase 4 – Tests | Create integration tests for LocalAI & Ollama; remove llama.cpp-specific tests | Core |
| Phase 5 – Docs | Update README, Quickstart, AGENTS, PRD | Documentation |

## 5. Risk Mitigation

| Risk | Impact | Mitigation |
| --- | --- | --- |
| LocalAI/Ollama downtime | Loss of inference | Provide CLI fallback to remote API (pre-planned); add readiness checks |
| Performance regression | Increased latency | Document tuning (thread counts, quant models); monitor metrics |
| Contributor confusion | Wrong assumptions | Update AGENTS.md, README, LocalAI/Ollama guides |
| Missing features | Some llama.cpp-specific features absent | Document gaps; plan follow-up bridging work |

## 6. Success Criteria

- CI passing without llama.cpp references.
- `./fluxibri up --non-interactive --quick` brings up LocalAI + Ollama by default.
- `FLUXIBRI_BACKEND=localai` default; `--backend` flag supports `ollama`.
- README/Quickstart/PRD consistent with new architecture.
- Tests: `go test ./...` and integration suite verifying both services.

## 7. Next Steps

1. Remove llama.cpp-specific code paths (Phase 1).
2. Introduce Ollama Docker service in main compose file (Phase 2).
3. Update configuration defaults & CLI to reflect new backends (Phase 3).
4. Write integration tests using LocalAI + Ollama containers (Phase 4).
5. Update documentation and changelog (Phase 5).
