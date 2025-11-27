# # Context

-   Existing HUD + token streaming prototypes (see
    docs/technical/explanation/Worker_Cascade_Architecture.md) rely on
    Redis pub/sub but lose data when the CLI is not wired to the
    orchestrator metadata.
-   Previous plans (Quickstart Build Visibility, Worker Cascade PRDs)
    emphasise incremental rollout, gating features behind flags, and
    rich telemetry for troubleshooting.
-   Current gap: `x-client-id` metadata stops at the CLI, so
    orchestrator does not broadcast HUD events and workers still emit
    chunks unconditionally.

# # Objectives

-   Restore live "ask" telemetry without regressing non-streaming flows.
-   Provide a reusable `--enable-streaming` flag for every worker tier
    so operators can opt in/out per environment.
-   Harden the Redis pub/sub pipeline with graceful degradation and
    observability.

# # Guiding Principles

1.  **Progressive enablement** -- default to the current behaviour
    (streaming off) and roll out per tier once validated.
2.  **Thin overrides** -- reuse existing `simpleworker` infrastructure
    rather than inventing tier-specific logic.
3.  **Observability first** -- reuse status payloads (CASCADE_START,
    CASCADE_CONFIDENCE, CONTEXT) so downstream tooling remains
    consistent.
4.  **Backpressure awareness** -- keep chunk coalescing and bounded
    publish intervals to protect Redis.

# # Phased Workstream

# ## Phase 0 · Foundations (Low Hanging Fruit)

-   Extract `x-client-id` metadata inside
    `pkg/orchestrator/server.go::Ask` and feed it into
    `executeWorkerCascade`.
-   Add unit coverage for metadata propagation (mock
    `metadata.NewIncomingContext`).
-   Manual validation: `./fluxibri ask --no-progress=false "test"`
    should show cascade HUD again.

# ## Phase 1 · Worker Flag Plumbing

-   Extend `simpleworker.Options` with `EnableStreaming bool` and gate
    Redis token publish by this flag (plus env toggle
    `WORKER_ENABLE_STREAMING`).
-   Surface `--enable-streaming` flag in each worker
    (`cmd/worker_micro`, `cmd/worker_small`, `cmd/worker_big`,
    `cmd/worker_pico`). Default false, warn on misconfigured Redis.
-   Update `deploy/compose/*.yml` to allow opt-in via environment
    variables for staging.

# ## Phase 2 · CLI Ergonomics & Docs

-   Expose `fluxibri ask --stream-tokens` to explicitly force streaming,
    independent of TTY detection.
-   Document the interaction (CLI → orchestrator metadata → worker
    publish) and troubleshooting (Redis unreachable, compose profiles).

# ## Phase 3 · Observability & Resilience Enhancements

-   Emit Prometheus counters for active streaming sessions and publish
    failures.
-   Introduce optional durable logging of HUD events (use Redis Streams
    or clickhouse sink for post-mortem).
-   Add integration test using miniredis to assert token flush behaviour
    under cancellation.

# ## Phase 4 · Rollout & Hardening

-   Enable streaming for micro/small tiers in non-production profiles,
    gather metrics on Redis load and CLI UX.
-   If stable, flip defaults to on, leaving opt-out env var for resource
    constrained setups.
-   Incorporate checklist into CHANGELOG `[Unreleased]` entries and
    AGENTS.md to keep future work aligned.

# # Lessons Reused from Prior Strategies

-   **Quickstart build telemetry**: adopt the same incremental gating +
    metrics-in-first-commit approach to avoid silent regressions.
-   **Worker cascade architecture**: retain the existing event taxonomy;
    the CLI already understands it, reducing documentation churn.
-   **Quick smoke tests**: mirror the existing
    `TestSmokeDevstackRoundTrip` pattern for end-to-end validation
    before enabling by default.

# # External Best Practices (Curated)

-   Live inference pipelines in open-source stacks (e.g., BentoML,
    Haystack) emphasise optional streaming plus time-boxed flush
    intervals -- validate our flush logic against a 250ms ceiling.
-   Redis pub/sub guidance recommends per-client channels to avoid noisy
    neighbours; our `status-announce:<clientID>` design already aligns
    with that recommendation.
-   CLI UX patterns suggest explicit flags trump auto-detection;
    providing `--stream-tokens` reduces surprises for non-interactive
    shells.

# # Immediate Next Steps

1.  Land the Phase 0 metadata fix (in progress within this commit
    series).
2.  Prepare design stubs for `EnableStreaming` so subsequent PRs stay
    small.
3.  Capture smoke test instructions inside `tests/README.md` once
    streaming is validated.

# # Risks & Mitigations

-   **Redis unavailable** → CLI already prints warning; ensure workers
    downgrade silently too.
-   **Token flood** → keep `StreamFlushInterval` and `StreamFlushChars`
    tunables; document defaults.
-   **Operator confusion** → update
    `docs/technical/explanation/Worker_Cascade_Architecture.md` with a
    streaming appendix post rollout.

# # Acceptance Criteria

-   Running `./fluxibri ask --stream-tokens "ping"` on a dev stack shows
    CASCADE\_\* HUD entries and token chunks end-to-end.
-   Workers respect the new flag (no pub/sub traffic when disabled).
-   Docs and tests reflect the feature with clear enablement steps.
