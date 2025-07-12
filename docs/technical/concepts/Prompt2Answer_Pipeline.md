---
title: Prompt2Answer Pipeline
summary: Multi-node flow from prompt to answer with memvid retrieval.
updated: 2026-10-10
---

*A swift hover links every node in our flock.*

The orchestrator accepts a prompt and turns it into an embedding. A quick memvid search adds the top matches as context. It then looks up idle workers in Redis, filtered by `modelClass`, and dispatches the job via gRPC. Each worker registers itself with fields like:

```bash
HSET nodes:<id> status idle modelClass gemma addr 127.0.0.2
EXPIRE nodes:<id> 30
```

Workers refresh the TTL every few seconds so offline nodes vanish naturally. The chosen worker loads its model, mixes any LoRA adapter and streams tokens back. For offline mode the orchestrator can instead push jobs onto a Redis channel.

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

*Takeaway: heartbeats keep the roster fresh while memvid ensures fast context retrieval.*

