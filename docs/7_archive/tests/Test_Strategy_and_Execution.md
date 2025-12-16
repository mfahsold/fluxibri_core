---
title: "Test Strategy and Execution (Archive)"
summary: Consolidated strategy, execution matrix, and commands for archived test workflows.
updated: 2025-12-16
---

# Test Strategy and Execution (Archive)

A single perch for the legacy Fluxibri test approach—kept for reference while the active stack lives in Open WebUI/n8n/ComfyUI.

## Test pyramid

- **Unit**: `<1s/test`, goal 80% coverage on critical packages, tags `unit`.
- **Integration**: `<10s/test`, key interactions, tags `integration`.
- **Smoke**: critical paths, may run longer, tags `smoke`.

## Execution matrix

| Category     | Local command           | CI cadence         | Tags (historic)          |
|--------------|-------------------------|--------------------|--------------------------|
| Unit         | `make test-quick`       | Every PR           | `unit`                   |
| Integration  | `make test-integration` | `ci:full` / main   | `integration`            |
| Smoke        | `make test-smoke`       | Main branch merge  | `smoke`, `memvid_integration` |

## Commands and environment

- Fast loop: `make test-quick` (or `go test ./...`) for communication sanity.
- Full chain: `make verify` (runs quick + CGO quick + smoke).
- CGO paths (legacy llama/bitnet) sat behind tags; use `QUICK_TEST_FORCE=1` to bypass stamp-based skipping.
- Logs: `logs/test_*.log`; long tests should emit progress.

> Note: Historic instructions referenced llama.cpp CGO setup; those components are retired. Use this document only as an archive of the prior workflow.

## Migration guide (historical)

- Covered how to move legacy test workflows and environments forward; keep current guidance in active docs, not here.

## Test suite update plan (historical)

- Outlined planned refinements to the test matrix; superseded by the current AGENTS.md test rules and Make targets.
