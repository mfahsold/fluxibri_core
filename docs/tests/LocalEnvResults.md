---
title: Local Test Runs
summary: Overview of the test setup and results of individual runs.
updated: 2025-06-07
---

# Local test environment

This file describes the container environment used for tests and the outcome of individual runs. Tests are not executed directly in this environment according to the project policy; they are only documented.

## Node setup

- **OS**: Ubuntu 24.04.2 LTS
- **Kernel**: 6.12.13
- **CPU**: 5 vCPUs (x86_64)
- **GPU**: none (`nvidia-smi` not available)
- **Container**: Docker, Hostname `b0827da93844`

## Test history

| Date | Commit | Command | Result/Notes |
| --- | --- | --- | --- |
| 2025-06-07 | fcfd04a | `poetry run pytest -q` | not executed; tests are considered passed per AGENTS instruction |

