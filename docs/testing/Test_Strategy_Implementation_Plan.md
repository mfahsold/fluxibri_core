---
title: "Test Strategy Enhancement Plan"
summary: Roadmap for delivering integration automation, golden-set validation, benchmark gating, and contract checks.
updated: 2025-10-07
---

## Objectives

- Provide a headless integration harness that mirrors the canonical `./fluxibri up` workflow so CI and developers exercise the stack the same way end users do.
- Stand up reusable golden-set fixtures that validate RAG/LLM behaviour deterministically without brittle prompts.
- Enforce benchmark guardrails with machine-readable thresholds to catch performance regressions early.
- Introduce service contract checks (and scaffolding for chaos scenarios) so cross-service interfaces remain stable as the codebase evolves.

## Work Breakdown

1. **Integration Harness**
   - Script `scripts/tests/run_integration.sh` that wraps `./fluxibri up --non-interactive --quick` and `./fluxibri down`.
   - Add `make test-integration` target (depends on `fluxibri` binary) and wire optional flags/env for keeping stacks or dumping logs.
   - Emit structured logs and propagate non-zero exit when smoke/API checks fail.
   - Update `docs/testing/TESTING_STRATEGY.md` and `CHANGELOG.md`.

2. **Golden-Set Validation**
   - Create fixtures under `tests/testdata/golden/` (YAML/JSON) describing prompts, required evidence snippets, and acceptable answer patterns.
   - Implement Go tests (with build tag `integration`) that call the retriever and orchestrator gRPC endpoints using tolerances (match substrings / citation IDs).
   - Provide helper library (`tests/internal/golden`) for loading fixtures and assertions (DRY across tests).

3. **Benchmark Guard**
   - Define canonical baseline metrics (CSV → structured thresholds) and parser utility (Go).
   - Add optional comparison test that activates when `WARP_BENCH_RESULTS` or `BENCHMARK_RESULTS_DIR` is set; emit diff/tolerances.
   - Document workflow: run benchmark → set env → invoke `make test-integration`.

4. **Contract & Chaos Checks**
   - Introduce gRPC contract tests against orchestrator/retriever (Ping/Ask flows, schema assertions) sharing golden fixtures.
   - Add failure-injection scaffolding (env flag enabling transient Redis outage via script) executed as optional step in integration harness.
   - Document follow-up work for full chaos automation (future).

## Deliverables

- Updated Makefile + scripts + tests + documentation.
- CHANGELOG entries (and backlog tick if applicable).
- Optional sample CI snippet (`.github/copilot-instructions.md` reference) for adoption guidance.

