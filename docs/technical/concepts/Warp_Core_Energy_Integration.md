# # Scope & Objectives

This note links the Warp-Core rollout to the existing energy budget
controls so that every component keeps reporting reliable telemetry
through gRPC. It extends the staged plan in
`docs/technical/concepts/Warp_Core_v2.md` and
`docs/technical/concepts/Warp_Core_Memvid.md` by embedding
power-awareness into each phase while staying compatible with today's
orchestrator interfaces.

Goals for the prototype:

-   Preserve energy-mode fidelity end to end (energy manager ⇄
    orchestrator ⇄ workers ⇄ retriever ⇄ warpstore) using the gRPC
    surface exposed in `proto/fluxibri/orchestrator/grpc_api.proto`.
-   Ensure Warp-Core storage, retrieval, and KV-cache modules feed
    accurate consumption hints back to schedulers without breaking
    existing eco/balanced/performance semantics.
-   Keep the plan incremental so current Redis/Honey Badger paths remain
    the default until the Warp-Core track is proven.
-   Surface fallback telemetry alongside energy data so operators can
    see when the orchestrator walked the Warp → MemVid → Redis chain.
    The `EnergyHint` now records a structured list of
    `(from → to, reason)` entries and the UI renders this chain directly
    in the job HUD.

# # Baseline Wiring

-   `cmd/energy_manager` already polls sensors and calls `SetEnergyMode`
    on the orchestrator (`cmd/energy_manager/main.go:342`).
-   Workers honour the mode through `ENERGY_MODE` and thread caps in
    `pkg/simpleworker` (`pkg/simpleworker/simpleworker.go:152`) while
    the big worker still needs parity (`cmd/worker_big/main.go:207`).
-   Honey Badger bids carry joule estimates
    (`proto/fluxibri/honeybadger/honey.proto:10`) but that data is not
    yet fed back into Warp-Core decisions.

These hooks remain the backbone; the plan below adds the Warp-Core
layers on top.

Config knobs - `MEMVID_ENERGY_MONITOR=1` enables energy sampling around
Memvid ops. - `MEMVID_ENERGY_SOURCE=auto|rapl|nvml|levelzero` selects
the sensor source; `nvml`/`levelzero` require tagged builds. - Optional:
`MEMVID_ENERGY_FILE=/sys/.../energy_uj` overrides the RAPL path;
`MEMVID_ENERGY_WRAP_UJ` sets the wrap range.

# # Phase 1 -- Memvid Store With Telemetry Hooks

-   Finalise `pkg/warpstore` build/load paths and add lightweight
    timing/energy counters around `persistResidualsToMemvid` so store
    creation reports wall-clock + energy deltas via the energy manager
    client.
-   Extend the warpstore metadata gob to persist average joule cost per
    1k embeddings, enabling post-hoc scheduling comparisons.
-   Surface a `warpstore.BuildMetrics` struct so `cmd/context_builder`
    and offline ingesters can publish metrics on completion; wire this
    into the existing Prometheus exporter.

Deliverables: enriched `pkg/warpstore`, optional `--emit-energy` flag
for any CLI that triggers a build, doc updates describing the
instrumentation.

# # Phase 2 -- Retrieval, Compression, gRPC Envelope

-   Add a `WarpRetrieve` unary RPC behind the `warp_core` build tag that
    reuses `RetrievalRequest` but returns an augmented
    `RetrievalResponse` containing optional `EnergyHint` metadata (mode,
    estimated joules, refinement level).
-   In `pkg/retriever/warp_backend.go`, populate the hint after the
    Y-only pass and update it once Cb/Cr refinement runs.
-   Teach `cmd/energy_manager` to accept streamed `EnergyHint` updates
    so that repeated high-cost queries can immediately tighten the
    budget when needed; keep the canonical mode change flowing through
    `SetEnergyMode`.
-   Implement context summarisation gates with telemetry sampling
    (e.g. log tokens processed vs. joules saved whenever the summariser
    trims history).

Deliverables: proto addition for `EnergyHint`, backend wiring,
documentation describing how the retriever reports cost envelopes.

# # Phase 3 -- KV-Cache Prefill & Prompt Routing

-   Introduce a `KVPreloadRequest`/`KVPreloadReply` RPC on `LLMService`
    for passing token batches flagged with the energy mode that
    triggered them. The worker acknowledges and records the number of
    cached tokens, exposing it via metrics.
-   The prompt router uses deterministic rules (query class, mode, cache
    occupancy) to decide whether to engage Warp-Core; every decision is
    logged with the corresponding energy hint so RL agents have a clean
    training dataset later.
-   Guard rails: if no energy telemetry is available for a segment, fall
    back to today's prompt assembly and queue the request for
    redis-based retrieval.

# # Phase 4 -- Adaptive Offloading Loop

-   Reuse the energy manager's gRPC endpoint to transmit per-request
    energy envelopes from Honey Badger. A new `ReportEnergyWindow` RPC
    lets schedulers push rolling averages that the manager can reconcile
    with external sensors (NVML, battery SoC).
-   Implement conservative heuristics first: e.g. throttle GPU
    refinement when `energy_j` crosses a per-mode ceiling; only after
    the logs prove stable do we allow PebbleScheduler to suggest
    offloading.
-   Collect datasets for RL by storing
    `(mode, request type, energy hint, outcome)` tuples in the existing
    flight recorder so we can train policies without touching live
    inference.

# # Phase 5 -- Tooling & Agent Interfaces

-   Document an environment toggle (`CTX_STORE=warp`,
    `WARP_ENERGY_STRICT=1`) that forces clients to respect energy-aware
    hints when querying the warpstore.
-   Provide adapters (LangChain, LlamaIndex) that expose the energy
    hints as part of the retriever metadata, allowing external agents to
    decide when to spend refinement budget.
-   Ensure the orchestrator keeps forwarding the hints through the
    backchannel stream so mid-job retrieval steps never lose the energy
    context.

# # Phase 6 -- Validation & Rollout Gates

-   Expand the benchmark harness to record tokens-per-joule for baseline
    vs. Warp-Core paths; use HotpotQA/NQ scripts with energy sampling
    enabled.
-   CI additions: a `make warpcore-telemetry` target that runs proto
    lint, ensures `SetEnergyMode` + new RPCs stay backward compatible,
    and verifies docs mention the energy hooks.
-   Rollout criteria: no increase in p95 latency, \<=2% Recall@K loss,
    measurable joule savings in eco mode, and zero regressions in
    existing energy manager tests.

# # gRPC Schema Changes (Draft)

-   Extend `RetrievalResponse` with `map<string,string> annotations` so
    energy hints ship without breaking old clients; reserve
    `annotations["energy_hint"]` for JSON payloads.
-   Add
    `message EnergyHint { string mode = 1; double joules = 2; string detail = 3; }`
    and a streaming `ReportEnergyWindow` RPC on the energy manager
    surface (bidirectional optional once schedulers can react
    immediately).
-   Add `KVPreloadRequest` including `string energy_mode` and
    `uint32 cached_tokens` to `LLMService`.
-   Maintain API compatibility by guarding new RPCs with build
    tags/config flags until the orchestrator and worker binaries adopt
    them.

# # Testing & Observability Checklist

-   Unit tests for proto helpers and warpstore metrics.
-   Integration test: spin up energy manager + orchestrator + small
    worker, run Warp-Core retrieval in eco vs. performance modes, assert
    that `SetEnergyMode` switches and that hints propagate to the worker
    logs.
-   Telemetry dashboards: extend the existing Prometheus scrape to
    export `warp_energy_joules_total`, `warp_refinements_total`, and
    cache hit/miss ratios by energy mode.

# # Open Questions

-   Should `EnergyHint` also encode carbon-intensity data when available
    from external APIs?
-   How do we reconcile multiple concurrent hints (e.g. summariser,
    retriever, worker) without double-counting energy debt?
-   What is the fallback if energy manager is unreachable? Proposed
    answer: retain last-known mode and mark hints as stale so schedulers
    skip aggressive offloading.

# # Next Actions

1.  Prototype the proto changes and ensure backwards compatibility via
    `buf` lint + generated docs.
2.  Implement telemetry hooks in `pkg/warpstore` and
    `pkg/retriever/warp_backend.go` behind feature flags.
3.  Update `cmd/energy_manager` to accept and log `ReportEnergyWindow`;
    extend docs for configuration.

Once those tasks land, we can iterate on the rest of the phases with
confidence that energy data stays embedded in every gRPC hop.
