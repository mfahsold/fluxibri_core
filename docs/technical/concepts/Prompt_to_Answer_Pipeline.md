---
title: Prompt-to-Answer Pipeline
summary: Implementation overview of the distributed RPC and queue based design.
updated: 2026-10-08
---

*A brief flutter directs every request.*

This document outlines the planned distributed pipeline named **Fluxibri**. The orchestrator receives prompts, fetches context from the MP4 vector store **memvid** and dispatches the job to an available worker. Workers keep a heartbeat in Redis and load the required LLM plus optional LoRA adapters.

```go
func handlePrompt(p string) (string, error) {
    emb := embedModel.Encode(p)
    hits := memvid.Search(emb, 5)
    ctx := joinChunks(hits)
    node := chooseWorker(redisPool, "gemma")
    return callWorkerRPC(node.Addr, p, ctx)
}
```

Workers expose a gRPC `Generate` method and update a TTL key `node:<id>:hb` every few seconds.

## Takeaway

Heartbeats keep the flock alive while memvid supplies sub‑second context. The orchestrator picks an idle node and the worker streams the answer back.
