# # Current Scope

-   `make verify` (alias: `make test`) --- runs the new verification
    chain (`test-quick`, `test-quick-cgo`, `test-smoke`) so CGO
    codepaths and the smoke harness execute before success is reported.
-   `make test-unit` --- runs pure-Go unit tests
    (`go test ./pkg/... ./cmd/...`) with `TEST_PROFILE=pure` by default.
    No Docker, GPU, or external services required.
-   `make test-race` --- executes the Go race detector over the changed
    packages detected by `scripts/checks/go_changed_packages.sh`.
    Override `RACE_TEST_PACKAGES=./...` for full-suite sweeps.
-   `make test-shuffle` --- reorders test execution (`go test -shuffle`)
    to expose order-sensitive failures. Tweak `SHUFFLE_MODE` for
    deterministic reproduction.
-   `make test-integration` --- launches the stack via
    `./fluxibri up --non-interactive --quick`, runs all
    `-tags integration` tests, then tears the stack down (override
    behaviour with `FLUXIBRI_TEST_KEEP_STACK=1` during debugging).

# # Notes

-   Quickstart (`scripts/bootstrap/quickstart.sh`) now defaults to the
    pure test profile during the "quick tests" phase and picks up the
    same CPU-concurrency logic used by the Makefile targets.
-   The Fluxibri TUI exposes **Run Unit Tests** and now delegates to
    `make test-quick` (changed-only profile) so you can trigger the
    incremental suite from the menu.
-   Keep an eye on `docs/archive/strategic/FUTURE_IDEAS.md` for the full testing roadmap
    (GPU profile, metrics assertions, benchmark deltas).

# # Integration Harness (`make test-integration`)

The integration harness lives in `scripts/tests/run_integration.sh`. It
enforces the canonical user journey:

-   Spins up the stack via
    `./fluxibri up --non-interactive --quick --verbose`.
-   Waits for the API server to accept requests (`/v1/chat/completions`
    probe).
-   Executes
    `go test -tags integration ${GO_TEST_PACKAGES:-./tests/...}` with
    CGO enabled.
-   Stops the stack with `./fluxibri down` (skip via
    `FLUXIBRI_TEST_KEEP_STACK=1`).

All stdout/stderr is tee'd into `logs/integration_*`. Customise
behaviour with:

-   `GO_TEST_FLAGS` / `GO_TEST_PACKAGES` --- pass through to the Go
    invocation.
-   `FLUXIBRI_TEST_API_TIMEOUT` --- seconds to wait for the API (default
    90).
-   `FLUXIBRI_TEST_SKIP_UP=1` --- run tests against an already running
    stack.
-   `WARP_BENCH_RESULTS=/path/to/results` --- enable benchmark
    regression guard (expects `warp_query_results.csv` in that path or
    directory).
-   `FLUXIBRI_TEST_CHAOS=redis-bounce` --- restart Redis mid-run via
    `scripts/tests/chaos_redis_bounce.sh` to simulate transient outages.

Add this target to CI to re-use the same developer workflow.

# ## Benchmark Regression Guard

`tests/benchmarks/guard_test.go` compares fresh Warp-Core benchmark
output with the canonical baselines in
`docs/3_reference/benchmarks/warp_query_results.csv`. Export
`WARP_BENCH_RESULTS` to point at either a directory containing
`warp_query_results.csv` or the file itself before running
`make test-integration`. The guard enforces:

-   ≤10 % increase in `Query_p95_us`
-   ≤15 % increase in `Energy_mJ`
-   ≤2 % drop in `Recall_at_10_pct` (never below 90 %)

CI pipelines can upload freshly generated CSV artefacts and feed their
path into the harness to fail fast on regressions.

# # Recent reliability improvements

The October 2025 pass addressed long-running or hung tests observed on
partially configured developer machines:

-   **Prerequisite handling** -- `cmd/devstack` tests no longer reuse
    the CLI binary when `CGO_CFLAGS`/`CGO_LDFLAGS` are unset. Instead
    they flip `DEVSTACK_SKIP_PREREQS` and fail fast with a pointer to
    `scripts/setup_llama_cpp.sh --force`. This eliminated the hanging
    prompt that previously waited for interactive confirmation.
-   **Consistent concurrency** -- both Quickstart and the Makefile
    compute concurrency from `QUICKSTART_CPU_COUNT`, `nproc`, or
    `sysctl`, with a minimum of one worker. CI and local runs therefore
    stay aligned even on macOS/WSL hosts that lack `nproc`.
-   **Service test stubs** -- `cmd/worker_big` uses a context-aware stub
    that matches the production interface. Build regressions that used
    to stall the long worker test are now caught at compile time.
-   **Environment overrides** -- The energy manager's configuration
    loads through Viper helpers, so env overrides are respected
    immediately and the control loop no longer spins when
    prices/threshholds are unset.
-   **Timeouts** -- Quickstart accepts `QUICKSTART_TEST_TIMEOUT` to
    control the guard timer for the quick suite (default: 600 s). You
    can also pass `QUICK_TEST_FLAGS="-timeout=4m"` to `make test-quick`
    or `make verify` when a shorter budget is desired. This keeps hung
    packages from idling for ten minutes before Go's default timeout
    fires.

With these guardrails in place the verification chain (`make verify`)
completes within tens of seconds on a warmed cache and avoids spurious
rebuilds when optional tooling such as `ffmpeg` or `docker` is
unavailable.

"""
