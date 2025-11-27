# # Why this plan exists

-   Document the current failure mode where `pkg/orchestrator/server.go`
    is stubbed and breaks orchestration
-   Capture the facts gathered so far so we can iterate without
    re-reading the codebase
-   Track remediation steps, dependencies, and validation so we can spin
    the stack up confidently

# # Current status snapshot

-   Build: service compiles but fails integration tests that rely on
    real orchestrator logic; stack startup blocked while server methods
    return placeholders
-   Tests: `pkg/orchestrator` smoke and micro tests expect Redis job
    flows that no longer exist; plan to re-enable once implementation
    returns
-   Runtime: orchestration pipeline disabled, so CLI/TUI flows abort
    when trying to schedule workers or retrieve context

# # Key findings so far

-   `pkg/orchestrator/server.go` was replaced with a stub; previous
    production logic lives in `pkg/orchestrator/server.go.bak`
-   Supporting subsystems (`scheduler.go`, `worker_cascade.go`, session
    memory, verification state, latent reasoning, prompt tuning) remain
    intact and ready for reintegration
-   Redis helpers and tests (e.g., `smoke_helpers.go`,
    `orchestrator_micro_test.go`) still target the full pipeline,
    confirming expected behavior
-   Latent reasoning, web research, and backend selector clients rely on
    configuration set via Viper; we must keep the wiring consistent
    while restoring the server

# # Remediation plan

1.  **Reinstate core server implementation**
    - Port functional logic from `server.go.bak` into `server.go`,
        updating imports and interfaces to match current packages
    - Ensure Ask/Generate/GenerateStream share common execution paths
        with proper context propagation and cancellation handling
2.  **Reconnect Redis job lifecycle**
    - Restore enqueue/await helpers, error wrapping
        (`fmt.Errorf("context: %w", err)`), and consumer group
        initialization
    - Verify queue names, job payload shapes, and telemetry emissions
        align with existing workers and metrics
3.  **Wire worker cascade and latent reasoning**
    - Re-enable cascade execution, latent advice injection, and prompt
        assembly with guardrails, session memory, and verification
        states
    - Confirm backend selector hints (energy budgets, preferred tiers)
        integrate with scheduler metadata
4.  **Re-enable retrieval stack**
    - Hook adaptive retrieval, evidence gating, and translated
        fallback paths back into Ask flow
    - Double-check reranker HTTP client guardrails and error handling
5.  **Hardening and cleanup**
    - Audit feature-flag reads, configuration defaults, and logging
        for parity with current standards
    - Remove obsolete stub logic and dead code paths introduced during
        the fallback

# # Validation and spin-up checklist

-   gofmt / golangci-lint pass locally
-   `make test-quick` executes successfully (fast path without CGO)
-   Targeted orchestrator tests run:
    `go test ./pkg/orchestrator -run TestServer` (expand as needed)
-   Full stack build via `./scripts/quickstart.sh`
-   Launch stack headless (`./fluxibri up --quick --non-interactive`)
    and verify `./fluxibri ask "sanity check"`
-   Optional: run `make test` if CGO/llama toolchain available to catch
    regressions

# # Outstanding questions and risks

-   Need to confirm whether any RPC signatures evolved since
    `server.go.bak` was captured; adjust when reintegrating
-   Latent reasoning service endpoints may have changed; validate
    against `pkg/latent/client.go`
-   Ensure Redis schema or stream names were not altered elsewhere
    (cross-check recent commits)
-   Confirm tests cover multi-backend selection edge cases; add
    scenarios if gaps exist

# # Next actions

-   [ ] Draft restored `server.go` implementation (owner: Copilot agent)
-   [ ] gofmt and lint the updated file(s)
-   [ ] Run orchestrator unit/micro tests to confirm queue lifecycle
    works
-   [ ] Execute quickstart build and bring stack online for manual
    verification
-   [ ] Update this plan with outcomes, test results, and follow-up
    tasks
