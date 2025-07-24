# Test Helpers

A collection of small helpers keeps the test suite humming.

## Package `testhelpers`

- `EnsureTool(t, name)` &ndash; skip the test if an executable is missing.
- `LoadConfig(t)` &ndash; load configuration with defaults for tests.
- `UnsetAliases(t)` &ndash; clear path alias environment variables.
- `SkipIfCI(t)` &ndash; skip when the `CI` variable is set.

## Package `tests/testhelpers`

- `EnsureTool(t, name)` &ndash; version used within the `tests` module.
- `UseTestMetrics(t)` &ndash; start the metrics exporter on an ephemeral port.
- `WaitForMetricsAddr(t)` &ndash; block until the metrics address is available.

Additional helpers like `RequireLlamaLib` and `RequireLlamaEnv` live in
`tests/llama_env.go` and validate the LlamaCPP setup.
