---
title: Backchannel How-To
summary: Explains the optional backchannel that lets workers fetch extra context while answering.
updated: 2025-07-14
---

# Backchannel How-To

*Tiny wings flutter, carrying whispers of new knowledge to our waiting models.*

This guide explains how the optional **backchannel** works.
It allows workers to fetch additional context snippets while an answer is in progress.
The RPC is part of the orchestrator; see [Orchestrator overview](../guides/Orchestrator.md) for the full list of services. Workers keep a streaming gRPC connection open to the orchestrator on port `9000`.

## Redis-Channel

The orchestrator listens on the Pub/Sub channel configured via `BACKCHANNEL_CHANNEL` (default `backchannel.requests`) where services can send JSON messages such as:

```json
{"job_id": "123", "query_text": "aktueller Kontext", "top_k": 2}
```

Each message contains the job ID, the search text and optionally `top_k`.
The orchestrator processes the request and streams the result back.

## BackchannelService RPC

The service is defined in [grpc_api.proto](https://github.com/mfahsold/fluxibri_core/blob/main/proto/fluxibri/orchestrator/grpc_api.proto):

```proto
service BackchannelService {
  rpc Backchannel(stream BackchannelRequest)
      returns (stream BackchannelResponse);
}
```
### Architecture
```mermaid
sequenceDiagram
    participant W as Worker
    participant Redis as Redis
    participant O as Orchestrator
    participant R as Retriever
    W->>O: "gRPC 9000" open stream
    W->>Redis: publish request
    O->>Redis: subscribe channel
    O->>R: "gRPC 9001" search
    R-->>O: snippets
    O-->>W: stream snippets
```

`BackchannelRequest` and `BackchannelResponse` each include `job_id`, the search text and the documents found.

## Worker-Integration

Workers enable the backchannel through the `ENABLE_BACKCHANNEL` setting.
On startup they open a gRPC stream to `BackchannelService` and wait for incoming context blocks.
Further context requests are published via the Redis channel defined by `BACKCHANNEL_CHANNEL` (default `backchannel.requests`) using `backchannel.SendRequest`.
The orchestrator calls the retriever on port `9001` and streams the snippets back. The worker stores each package under `ctx:<job_id>` in Redis so running prompts can load the snippets dynamically.

Before the first call the worker should run `waitForBackchannel()` to ensure the stream is connected.  Initialisation looks like this:

```go
if os.Getenv("ENABLE_BACKCHANNEL") == "true" {
    stub := pb.NewBackchannelServiceClient(conn)
    bcClient, err = backchannel.StartClient(ctx, stub, rdb, logging.Logger)
    if err != nil {
        log.Printf("backchannel init: %v", err)
    }
    defer bcClient.Close()
}
```

Call `Close()` during shutdown to stop the receive loop and free resources.

Context requests can then be sent via

```go
sendBackchannelRequest(jobID, "relevant code snippet", 2)
```

### Flow
1. The worker starts the gRPC stream on startup.
2. Additional context requests are published via `backchannel.SendRequest` on the configured channel (`BACKCHANNEL_CHANNEL`).
3. `BackchannelService` pulls the request from Redis, performs a retrieval step and streams the documents back.
4. The worker stores the received snippets under `ctx:<job_id>` so the prompt can read them.

### Data channels
```mermaid
flowchart LR
    W(Worker) -- publish --> RDB[(Redis channel)]
    O(Orchestrator) -- subscribe --> RDB
    O -- query --> RT(Retriever)
    RT -- results --> O
    O -- stream --> W
```

### Snippet reranking
The worker evaluates returned snippets with a lightweight cross‑encoder. This scoring step, tracked as **CTX‑16**, helps filter noise when the backchannel fetches many candidates. **CTX‑18** integrates the reranker so low scores trigger a new request until the context is relevant enough.


## Takeaway

The backchannel keeps our hummingbird nimble by fetching extra facts only when needed.
