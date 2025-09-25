---
title: Test Helpers
summary: Overview of helper utilities used across the test suite.
updated: 2025-09-26
---

# Test Helpers

A collection of small helpers keeps the test suite humming.

## Package `testhelpers`

- `EnsureTool(t, name)` – skip the test if an executable is missing.
- `LoadConfig(t)` – load configuration with defaults for tests.
- `UnsetAliases(t)` – clear path alias environment variables.
- `SkipIfCI(t)` – skip when the `CI` variable is set.

## Package `tests/testhelpers`

- `EnsureTool(t, name)` – version used within the `tests` module.
- `UseTestMetrics(t)` – start the metrics exporter on an ephemeral port.
- `WaitForMetricsAddr(t)` – block until the metrics address is available.

Additional helpers like `RequireLlamaLib` and `RequireLlamaEnv` live in
`tests/llama_env.go` and validate the LlamaCPP setup.
