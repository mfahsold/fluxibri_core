---
title: Local Test Runs
summary: Overview of the test setup and results of individual runs.
updated: 2025-07-05
---

# Local test environment

This file describes the container environment used for tests and the outcome of individual runs. Tests now run locally in this environment as required by the expanded policy.

## Node setup

- **OS**: Ubuntu 24.04.2 LTS
- **Kernel**: 6.12.13
- **CPU**: 5 vCPUs (x86_64)
- **GPU**: none (`nvidia-smi` not available)
- **Container**: Docker, Hostname `b0827da93844`

## Test history

| Date | Commit | Command | Result/Notes |
| --- | --- | --- | --- |
| 2025-06-07 | fcfd04a | `go test ./...` | all tests passed |
| 2025-07-05 | 82d447d1 | `go test ./...` | build failed: CGO binding errors |
| 2025-07-07 | 8fbbae1b | `go test ./...` | build failed: go-llama.cpp missing submodule |
| 2026-07-07 | eadccaf7 | `go test ./...` | build failed: binding API mismatches |

