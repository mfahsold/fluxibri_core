---
title: Test Suite Update Plan
summary: Roadmap to align tests with current code
---
*A hummingbird hovers, eyeing each branch before the next leap.*

The existing Go tests no longer reflect recent refactors. `go test ./...` shows failures in the orchestrator's scheduler and worker utilities. Coverage now reaches **32.1%** according to `coverage.xml` but key paths remain untested.

## Action items
 - [x] Investigate failing scheduler tests in `pkg/orchestrator` and update expectations.
- [ ] Fix `workerutil` heartbeat log checks to match the new logging format.
- [ ] Adjust devstack integration tests so they no longer require a local `libllama.a` build.
- [ ] Update `cmd/download_models_env` tests to correctly surface permission errors.
- [ ] Review `test_llama.go` usage of `llm_service` bindings; remove or update as needed.
- [ ] Raise the documented coverage baseline to **32%** and aim for incremental improvements.
- [ ] Re-enable `go test` in CI once the suite passes locally.

**Takeaway:** Refreshing the tests keeps our wings beating in sync with the evolving codebase.
