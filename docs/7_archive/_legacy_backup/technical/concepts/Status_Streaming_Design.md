# Status Streaming Plan

# # Goals

-   Show live progress in `fluxibri ask` (queue, worker, tokens, elapsed
    time).
-   Support multi-worker MoE runs by aggregating per-node metrics.
-   Provide structured status events (CLI HUD, future SSE dashboards).

# # Event Schema

-   Extend `jobstatus.Publish` payloads with:
    - `state`: `QUEUED`, `CLAIMED`, `GENERATING`, `STREAMING`,
        `COMPLETED`, `FAILED`.
    - `node_id` and `queue`.
    - `tokens_total`, `tokens_delta`, `elapsed_ms`, `throughput_tps`.
    - Optional `speculative` (bool) and `backend` (`llama`, `bitnet`,
        etc.).
-   Emit summary events when MoE fan-out begins and when all shards
    finish.

# # Worker Changes

-   Capture per-interval token counts inside `pkg/simpleworker.Generate`
    and publish `GENERATING` updates every 500 ms.
-   After final token, publish a `COMPLETED` event with totals and
    energy stats when available.
-   Guard the publisher behind `JOBSTATUS_ENABLE_PROGRESS=1` so
    deployments can opt out.

# # Orchestrator Hooks

-   Mirror worker events on `jobstatus` channel for tasks handled by
    non-streaming backends.
-   Aggregate MoE shard info to broadcast combined totals.

# # CLI HUD (`fluxibri ask`)

-   Subscribe to `jobstatus:<job_id>` when stdout is a TTY or
    `--progress` is passed.
-   Render a single-line HUD with spinner, elapsed time, token totals,
    and shard list; fall back to plain text when not interactive or
    Redis unavailable.
-   Allow `--no-progress` to disable.

# # APIs and Dashboards

-   Expose status feed via HTTP SSE: `/v1/jobs/{id}/status` streaming
    JSON events.
-   TUI integrates the same feed to populate a progress sidebar.

# # HTTP SSE Endpoint

-   Endpoint: `GET /v1/jobs/{job_id}/status`
-   Returns Server-Sent Events with the same JSON payloads published on
    `status:<job_id>`.
-   Initial snapshot: the API emits the current Redis hash
    (`job_status:<job_id>`) before streaming live events.
-   Clients subscribe by holding the connection open; each event is
    delivered as `data: { ... }\n\n` with
    `Content-Type: text/event-stream`.
-   Error handling: `503` when Redis is unavailable, `400` for invalid
    job IDs, graceful connection close on timeout or publish failure.

# # Next Steps

1.  Implement worker event enrichment and publish cadence.
2.  Update `cmd/fluxibri/ask.go` with Redis subscription and HUD
    renderer.
3.  Document flag and SSE endpoint in CLI/API guides.
4.  Add smoke test that runs `fluxibri ask --progress` against a stub
    worker and asserts HUD output.
5.  Extend integration tests to cover multi-worker MoE fan-outs (two
    workers emitting shard metrics) and verify HUD aggregation.

# # Testing Strategy

-   Unit test HUD renderer with synthetic `jobstatus` events to ensure
    formatting and opt-out flags behave.
-   Add integration test that launches a fake worker publishing
    incremental events and confirms CLI output updates until completion.
-   Benchmark Redis event rate to verify the 500 ms publish cadence does
    not overload single-node deployments; adjust cadence via config if
    needed.
