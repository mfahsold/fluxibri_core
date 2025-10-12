---
title: "Stack Resilience Automation Plan"
summary: High-level plan for hardening quickstart and Fluxibri CLI stack automation against environment drift.
updated: 2025-10-12
---

## Objectives
- Detect and remediate host conditions that break `fluxibri up`, notably stale containers holding required ports and missing runtime configuration files.
- Harmonise `scripts/quickstart.sh`, TUI preflight, and `fluxibri up` so end users get the same health checks regardless of entry point.
- Document phased implementation to keep changes incremental and verifiable.

## Phase 1 — Foundations (in progress)
- **Port Health Checks**: Extend preflight tooling to scan required ports (`6379`, `9000`, `9001`, etc.), automatically stop Fluxibri-owned containers that block them, and emit actionable warnings for unknown processes.
- **Runtime Env Regeneration**: Ensure `.env.runtime` exists before Compose runs by regenerating it when missing (leveraging existing `scripts/generate_runtime_env.sh`).
- **Shared Logging**: Route quickstart and CLI preflight logs to a common location (`logs/stack_preflight_*.log`) for consistent troubleshooting.

## Phase 2 — Automated Mitigation
- **Port Guardian Helper**: Promote the port check into a reusable helper script so both quickstart and CLI preflight can invoke it with the same policy switches.
- **Env Drift Detection**: Add checksum tracking for `.env`, `.env.local`, and `.env.runtime` to highlight divergence and prompt regeneration when inputs change.
- **Telemetry Counters**: Emit Prometheus-style counters (e.g. `stack_port_kills_total`) from CLI runs to track recurring drift scenarios.

## Phase 3 — Continuous Validation
- **Integration Tests**: Expand `scripts/tests/run_integration.sh` to simulate stale container and missing env scenarios, ensuring the automation resolves them end-to-end.
- **Docs & Developer Onboarding**: Update quickstart documentation and AGENTS guidance to reflect the self-healing workflow and the new troubleshooting artefacts.
- **Release Readiness**: Gate stack releases on a clean preflight report and absence of port conflicts, preventing regressions before tagging images.

## Immediate Actions
1. Document plan (this file) and socialise with maintainers.
2. Add port-conflict detection with auto-stop for known Fluxibri containers to TUI preflight.
3. Teach quickstart to regenerate `.env.runtime` automatically when absent.

Progress on Phase 1 is tracked in the repository changelog under `[Unreleased]`.
