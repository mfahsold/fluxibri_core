---
title: Prompt-to-Answer Pipeline
summary: Multi-node flow from prompt to answer with memvid retrieval.
updated: 2026-11-18
---

*A swift hover links every node in our flock.*

The orchestrator accepts a prompt and turns it into an embedding. A quick memvid search adds the top matches as context. It then looks up idle workers in Redis, filtered by `modelClass`, and dispatches the job via gRPC. Each worker registers itself with fields like:

```bash
HSET nodes:<id> status idle modelClass gemma addr 127.0.0.2
EXPIRE nodes:<id> 30
```

Workers refresh the TTL every few seconds so offline nodes vanish naturally. The chosen worker loads its model, mixes any LoRA adapter and streams tokens back. For offline mode the orchestrator can instead push jobs onto a Redis channel.

## Dispatch and Reliability
*A hummingbird never flies alone.*
The orchestrator reads all registered nodes from Redis and picks an idle worker matching the requested `modelClass`. Each node updates `node:<id>:hb` with a short TTL so stale nodes vanish automatically. Failed calls trigger a retry with a different worker and mark the old entry as faulty.

## Communication Options
*Some flights follow a direct line, others a queue.*
Jobs may travel via gRPC for low latency or be published to Redis Streams when offline mode or batching is desired. Both paths carry the prompt, retrieved context and optional LoRA adapter.

## Robust Channels
*Wings beat strongest when the air is steady.*
Redis Streams let the orchestrator queue requests with consumer groups so every job has a unique ID. Workers acknowledge processed entries with `XACK`, which allows the orchestrator to retry or reassign tasks if a worker crashes. gRPC calls use deadlines and keepalive pings so broken connections surface quickly. Both modes wrap errors with a request ID, and retries apply an exponential backoff capped at a few seconds.

The current codebase stores node addresses in YAML files via `NodeRegistry`. A future patch will enable Redis-backed registration so clusters update instantly. Until then the orchestrator reloads the YAML on changes and reuses the same retry logic when gRPC calls fail.

## Security Notes
*Every flutter stays private.*
All gRPC connections use TLS with optional mutual authentication. Redis can run with ACL-protected TLS channels so model data and prompts remain confidential.

```mermaid
sequenceDiagram
    participant Client
    participant Orchestrator
    participant Redis
    participant Worker
    Client->>Orchestrator: prompt
    Orchestrator->>Redis: search context
    Orchestrator->>Worker: gRPC request
    Worker-->>Redis: heartbeat
    Worker-->>Orchestrator: answer
    Orchestrator-->>Client: reply
```

*Takeaway: heartbeats keep the roster fresh, memvid retrieves context swiftly and TLS guards each hop.*

