---
title: "Testing Archive Summary"
summary: Consolidated legacy test plans, reports, and manual guides.
updated: 2025-12-16
---

# Testing Archive Summary

Canonical commands (still relevant):

- `make verify` (alias `make test`): runs quick + CGO quick + smoke.
- `make test-quick`, `make test-unit`, `make test-race`, `make test-shuffle`, `make test-integration` (stack up/down via `scripts/tests/run_integration.sh`; override with `FLUXIBRI_TEST_KEEP_STACK=1`, `GO_TEST_PACKAGES`, etc.).

Historic coverage rolled up here (see git history for full details):

- Multi-backend integration quick starts and test plans.
- Resilience, crash, and streaming test reports (cluster resilience, worker crash investigations, manual gRPC streaming).
- Performance/stress results (2025-10-15 series), complex prompt examples, NPU/manual guides.
- Phase 2/3 testing summaries, handshake/smoke reports, CLINE quickstart/setup guides.

Use this as the single entry point for archived test material. For current expectations, prefer `AGENTS.md` and the Make targets above.
