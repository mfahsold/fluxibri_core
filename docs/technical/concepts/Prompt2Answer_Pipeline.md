---
title: Prompt-to-Answer Pipeline
summary: End-to-end request flow across orchestrator, retrieval, schedulers, and workers.
updated: 2025-09-25
---

*A swift hover now covers retrieval, policy checks, and worker coordination in one rhythm.*

The orchestrator accepts prompts over gRPC/HTTP, retrieves context, asks the scheduler for a target node, and hands work to Redis streams. Workers pop jobs, stream partial tokens, and push the final answer back to the orchestrator.

## End-to-End Flow

```mermaid
sequenceDiagram
    participant C as Client (CLI/TUI/Kiosk)
    participant O as Orchestrator
    participant R as Retriever
    participant N as NodeRegistry
    participant H as Honey Badger
    participant Q as Redis Streams & Registry
    participant W as Worker

    C->>O: Generate / Ask request
    O->>R: Retrieve(query, topK)
    R-->>O: Context documents (Warp/Memvid/Redis/Qdrant)
    O->>N: ActiveSince(60s)
    N-->>O: Live node metadata (tier, warm cache, models)
    O->>Q: HGET nodes:* for active job counts
    opt Energy budget enforced
        O->>H: SubmitBid(quality, energy, latency)
        H-->>O: Decision(granted?)
    end
    O->>Q: XADD jobs.micro|small|big (prompt payload)
    Note over Q,W: Workers consume via XREAD/XREADGROUP and update `nodes:<id>`
    W-->>Q: Publish stream:<jobID> token batches
    W-->>Q: RPUSH result:<jobID> final JSON
    Q-->>O: BRPOP result:<jobID>
    O-->>C: Stream tokens & send final answer
```

## Dispatch and Scheduling

- The orchestrator merges retrieval results into a canonical prompt and scores workers through `SelectWorker`, which combines NodeRegistry heartbeats, hardware profiles, and Redis worker registry counters.
- Policies match use cases: voice jobs require warm caches and voice-capable tiers, whereas exploratory roles favour GPU-equipped nodes when performance mode is active.
- Energy-aware operation is optional today. When Honey Badger is running, the orchestrator submits a bid before enqueuing jobs that might exceed the configured watt budget.

## Queues, Streaming, and Reliability

- Jobs land on `jobs.micro`, `jobs.small`, or `jobs.big` Redis streams based on the selected node. Voice requests use a dedicated queue so Whisper/Piper workloads stay isolated.
- Workers acknowledge entries with `XACK` after pushing the final result; if a worker dies, the orchestrator (or another consumer) can claim pending entries and retry.
- Partial tokens flow over Redis pub/sub (`stream:<jobID>`). The orchestrator relays them to streaming clients and stores the full reply under `result:<jobID>` so non-streaming clients can read once.
- Worker registry hashes (`nodes:<id>`) track status, tier, active jobs, and last update timestamps. Workers refresh TTLs with `Heartbeat` RPCs and background cronjobs.

## Retrieval Sources

- Warp-Core Y-index is the default backend, backed by Memvid and RediSearch fallbacks. If `CTX_STORE=qdrant` the retriever calls the Qdrant adapter.
- Each backend returns document IDs, text, and metadata. The orchestrator forwards snippets to clients alongside the final answer when `--with-context` is requested.

## Security Notes

- gRPC channels support TLS (and mTLS when configured). Redis credentials flow through `.env` and can enable TLS/ACLs in production clusters.
- Workers never read `.env` directly; `fluxibri up` exports sanitized environment files under `local_env/` so secrets are scoped tightly.

## Takeaway

Heartbeats, Redis streams, and optional energy bids keep the flock coordinated: every prompt grabs fresh context, lands on the right node, and streams tokens back without losing track of the job state.
