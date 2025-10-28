# DRY Worker Consolidation --- Design & Implementation Notes

Updated: 2025-10-19

# # Purpose (short)

Propose a pragmatic, incremental consolidation of worker implementations
to remove duplication, make configuration authoritative and testable,
and preserve operational ergonomics. The goal is not a risky big-bang
rewrite but a sequence of small, verifiable steps that enforce DRY and
KISS while keeping observability and backward compatibility.

# # Scope and constraints

-   A single, configurable worker binary is desirable, but the migration
    must preserve existing runtime behaviour and deployment signals
    (service names, env vars, metrics) during rollout.
-   Follow DRY: extract repeated initialization and config code into
    small, well-tested packages.
-   Follow KISS: prefer simple packages and small interfaces; avoid
    building a heavy plugin system unless justified.
-   Non-functional constraints: minimal startup latency regression,
    identical Prometheus metrics (names & labels) where possible, and no
    changes to existing public environment variable names unless
    documented.

# # Contract --- what the unified worker must provide

-   Inputs: env-based configuration, command-line flags (e.g. `--tier`),
    and viper-backed defaults.
-   Outputs: same RPC endpoints, same Prometheus metrics,
    health/readiness on the same ports (or clearly mapped), logs at the
    same semantic levels.
-   Error modes: fail fast on missing critical config; continue and
    downgrade when optional features (e.g., ONNX export) are
    unavailable.
-   Success: test-suite parity with previous workers (functional +
    integration + basic perf checks).

# # Key findings (problems to solve)

1.  Initialization duplication (TLS, logging, signal handling, gRPC
    clients) --- move to `pkg/worker/init`.
2.  Environment parsing repeated across mains --- introduce a small
    `pkg/config` helper for worker-specific env wiring (not a full
    rewrite of the existing config system).
3.  Specialized job processing logic is orthogonal to initialization ---
    expose it via a small `WorkerOperations` interface and keep concrete
    implementations for micro/standard/etc.

# # Principles to follow (DRY/KISS & team practices)

-   Extract the minimal common surface ---
    init/config/metrics/logging/health only.
-   Keep specialized runtime logic (model specifics, onnx/perceiver
    calls) in isolated packages with narrow public APIs.
-   Prefer small, explicit types over large ambient maps (avoid a
    sprawling map\[string\]interface{} registry).
-   Ensure testability: small packages, table-driven unit tests, and an
    integration harness to run `fluxibri-worker --tier=...` under CI.
-   Preserve existing env var names (backwards-compatible read) and
    provide opt-in mapping if renames are needed.

# # Contract / API suggestion (minimal)

1)  pkg/worker/run.go --- builds runtime from WorkerConfig and
    Operations and exposes Run(ctx).

2)  type WorkerConfig struct { Tier string // micro\|small\|big\|pico
    ModelEnv string // e.g. "MICRO_MODEL_PATH" Queue string HealthPort
    int Backends \[\]string }

3)  type WorkerOperations interface { Setup(ctx context.Context, cfg
    WorkerConfig) error ProcessJob(ctx context.Context, job Job)
    (\*Result, error) Shutdown(ctx context.Context) error }

This is intentionally small: a single `Setup` step, a single
`ProcessJob` callsite used by the generic worker loop, and `Shutdown`
for cleanup.

# # Edge cases and pitfalls

-   Avoid large 'registry' maps that hide validation failures; validate
    configs at startup and fail fast with clear messages.
-   Metric/label drift: ensure new binary emits same metric names/labels
    (or provide a metrics-compat shim).
-   OS-specific behavior (file paths, user privileges) --- preserve
    `.env.local` semantics and compose volume mounts.
-   Binary size: combining code may increase the binary; keep per-tier
    code in small packages and rely on build tags only if necessary.

# # Incremental migration plan (conservative, safer than big-bang)

Step 0 --- Tests & Baseline (day 0) - Add a tiny integration harness
(shell or Go test) that runs existing worker binaries with a canned job
and records outputs. This harness becomes the migration acceptance test.

Step 1 --- Extract common init (Week 1) - Create `pkg/worker/init`
containing: logging init, TLS loading helper, signal handling, viper
registration helpers, health server helper. - Replace the duplicated
init code in each `cmd/worker_*` with calls to that package. Keep the
existing binaries running. - Quality gate: unit tests for init helpers;
existing worker integration harness should pass unchanged.

Step 2 --- Introduce WorkerOperations interface + micro implementation
(Week 1--2) - Define `WorkerOperations` and move `micro` specific code
into `pkg/worker/ops/micro` with tests. - Keep the existing
`cmd/worker_micro` pointing at the new implementation. No behavior
change.

Step 3 --- Add lightweight runner and registry (Week 2) - Implement
`cmd/worker/main.go` that accepts `--tier`. It must be feature
equivalent to the single-tier worker. Add `--dry-run` and
`--validate-config` flags to exercise startup without processing jobs. -
Do not remove old binaries yet; build the new runner and smoke test for
parity.

Step 4 --- Replace one tier (Week 3) - Route one non-critical tier
(e.g., `worker_small`) to the unified runner in a staging environment.
Confirm metrics and logs match.

Step 5 --- Migrate remaining tiers + cleanup (Week 3--4) - After parity
verification, progressively switch more tiers and remove a duplicated
main. Keep symlinks and packaging scripts updated to avoid deployment
surprises.

# # Quality gates and acceptance tests

-   Local: `go test ./pkg/worker/...` + unit tests for op
    implementations.
-   Integration harness: run
    `worker_small (old) vs fluxibri-worker --tier=small (new)` with the
    same job and compare outputs + metrics.
-   Performance smoke: simple p95 latency check for a small fixed job
    (accept 5% headroom during rollout). If higher, revert or optimize.
-   CI: add `make test-worker` that runs unit tests and the harness
    against a trivial job (mocked services). Fail the PR if harness
    regressions appear.

# # Minimal code-level examples (kept small to remain KISS)

Example runner (sketch):

``` go
cfg := config.LoadWorkerConfig(tier)
ops := opsfactory.NewForTier(cfg.Tier)
runner := worker.New(cfg, ops)
runner.Run(ctx)
```

Keep the implementations tiny and focused --- do not build a
dependency-injection framework unless the team needs it later.

# # Rollout & monitoring notes

-   Preserve Prometheus metric names. If new labels are added, map them
    to previous values for the first rollout phase.
-   Keep health/readiness endpoints backward compatible (or supported
    via a compatibility layer).
-   Update docs and runbooks before enabling the new binary in
    production.

# # Small checklist for PRs that change workers

-   [ ] Add/extend unit tests for any extracted helper.
-   [ ] Add integration harness case that proves parity for the changed
    tier.
-   [ ] Update packaging scripts to include the new binary and preserve
    symlinked names.
-   [ ] Update docs (`docs/`) and CHANGELOG with a short migration note.

# # References & research (practical, authoritative)

-   "Refactoring" --- Martin Fowler (refactoring patterns and why
    extract helpers helps).
    https://martinfowler.com/books/refactoring.html
-   "The Pragmatic Programmer" --- DRY & orthogonality (classic
    guidance).
-   The Twelve-Factor App (config and processes): https://12factor.net/
-   "KISS and YAGNI" practical notes --- multiple engineering blogs
    (e.g., Joel Spolsky, tech leadership posts) reinforce starting
    small.
-   CI/Testing guidance: GitHub Actions / GitLab CI minimal integration
    harness patterns (search "integration test harness containerized"
    for templates).

(If you want, I can add a short bib with direct paper links --- I
focused here on practical, well-known engineering resources used across
industry teams.)

# # Recommendation (concise)

Follow the incremental plan above. Start by extracting common
init/config logic and creating a minimal `WorkerOperations` interface.
Build the unified runner as a non-disruptive candidate, test it in
staging for parity, then progressively migrate tiers. This preserves DRY
and KISS while minimizing operational risk.

------------------------------------------------------------------------

If you'd like, I can now: - (A) Open a small PR that extracts
`pkg/worker/init` and replaces duplicated init code in the existing
`cmd/worker_*` mains, or - (B) Add the CI integration harness and a
`make test-worker` target to the repo.

Which action should I take next?
