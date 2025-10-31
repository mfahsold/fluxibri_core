---
title: "Phase 1B Workerbase Plan"
summary: Implementation objectives for unifying worker initialization via pkg/workerbase.
updated: 2025-10-30
---

# # Objectives

-   Replace ad-hoc worker initialization code with a unified
    `pkg/workerbase` API that covers TLS, logging, registry
    registration, and model lifecycle hooks.
-   Ensure every worker tier (pico, micro, small, big, latentreasoner,
    embed) starts from the same validated configuration path.
-   Reduce duplicated queue, timeout, and credential checks by at least
    60% compared to the current `worker_*` packages.

# # Scope

-   Consolidate TLS + gRPC credential setup, Redis queue wiring, and
    health endpoint bootstrap in `pkg/workerbase`.
-   Introduce `pkg/workercommon/models` helpers that translate env
    variables from `.env.models` into typed loader structs.
-   Align worker binaries (`cmd/worker_*`) to depend on the base package
    rather than duplicating flag parsing and shutdown handling.
-   Add table-driven, parallel tests that stub Redis and orchestrator
    connections for deterministic startup verification.

# # Work Breakdown

1.  **Audit & Gap Analysis**
    - Inventory initialization paths in `worker_small`,
        `worker_micro`, `worker_pico`, `worker_big`, and
        `worker_small/cmd/main.go`.
    - Catalogue duplicated logic (flag parsing, registry registration,
        model validation) with file/line references.
2.  **Base Package Enhancements**
    - Extend `pkg/workerbase.BaseWorker` with pluggable hooks for:
        model preload, Redis queue subscription, health server mux
        registration, and streaming enablement.
    - Provide composable options (e.g., `WithTLSFromEnv()`,
        `WithHealthEndpoint(port)`).
3.  **Model Helper Extraction**
    - Add `pkg/workercommon/models` with helpers for resolving
        primary/alternate model paths, validating file presence, and
        extracting metadata (context window, quantization).
    - Integrate latent reasoner artifacts and embedding models via
        dedicated helper types.
4.  **Worker Migration**
    - Sequentially update worker binaries to call into the base
        package, starting with `worker_small` as the reference
        implementation.
    - Ensure each migration preserves existing CLI flags and
        environment overrides; deprecate redundant structs.
5.  **Testing & Tooling**
    - Create table-driven tests for `pkg/workerbase` covering TLS
        setups (cert/key/insecure), queue fallbacks, and signal
        handling.
    - Add integration tests under `tests/worker/` that spin up a fake
        orchestrator and verify worker registration behaviour.
    - Update `make test-quick` to include the new packages and ensure
        `t.Parallel()` usage (TS-003 compliance).
6.  **Documentation & Cleanup**
    - Document the new worker pattern in
        `docs/technical/guides/Worker_Initialization.md` (to be
        created).
    - Update existing worker READMEs and remove stale helper functions
        once migration completes.

# # Dependencies & Risks

-   Relies on Phase 1A `.env.*` fragments to keep configuration
    consistent during migrations.
-   CGO builds must continue to respect `FLUXIBRI_BACKEND` overrides;
    ensure defaults propagate via Viper.
-   Pay attention to TLS regression risk---add explicit tests with
    missing cert/key combinations.

# # Exit Criteria

-   All worker binaries compile and run via `./scripts/quickstart.sh`
    without manual edits.
-   `go test ./pkg/workerbase ./pkg/workercommon/...` passes with
    `-race`.
-   Code duplication across worker packages reduced by ≥60% (measured
    via `gocloc` or `dups` script).
-   Documentation and changelog entries updated referencing `AGENTS.md`
    compliance.
