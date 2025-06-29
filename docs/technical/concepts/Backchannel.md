---
title: Backchannel How-To
summary: Explains the optional backchannel that lets workers fetch extra context while answering.
updated: 2025-07-07
---

# Backchannel How-To

This guide explains how the optional **backchannel** works.
It allows workers to fetch additional context snippets while an answer is in progress.
The RPC is part of the orchestrator; see [Orchestrator overview](../guides/Orchestrator.md) for the full list of services.

## Redis-Channel

The orchestrator listens on the Pub/Sub channel configured via `BACKCHANNEL_CHANNEL` (default `backchannel.requests`) where services can send JSON messages such as:

```json
{"job_id": "123", "query_text": "aktueller Kontext", "top_k": 2}
```

Each message contains the job ID, the search text and optionally `top_k`.
The orchestrator processes the request and streams the result back.

## BackchannelService RPC

The service is defined in [grpc_api.proto](https://github.com/mfahsold/llm_local/blob/main/proto/fluxibri/orchestrator/grpc_api.proto):

```proto
service BackchannelService {
  rpc Backchannel(stream BackchannelRequest)
      returns (stream BackchannelResponse);
}
```

`BackchannelRequest` and `BackchannelResponse` each include `job_id`, the search text and the documents found.

## Worker-Integration

Workers enable the backchannel through the `ENABLE_BACKCHANNEL` setting.
On startup they open a gRPC stream to `BackchannelService` and wait for incoming context blocks.
Further context requests are published via the Redis channel defined by `BACKCHANNEL_CHANNEL` (default `backchannel.requests`) using `backchannel.SendRequest`.
The orchestrator calls the retriever and streams the snippets back. The worker stores each package under `ctx:<job_id>` in Redis so running prompts can load the snippets dynamically.

Before the first call the worker should run `waitForBackchannel()` to ensure the stream is connected.  Initialisation looks like this:

```go
if os.Getenv("ENABLE_BACKCHANNEL") == "true" {
    stub := pb.NewBackchannelServiceClient(conn)
    bcClient, err = backchannel.StartClient(ctx, stub, rdb)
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

### Snippet reranking
The worker evaluates returned snippets with a lightweight cross‑encoder. This scoring step, tracked as **CTX‑16**, helps filter noise when the backchannel fetches many candidates. **CTX‑18** integrates the reranker so low scores trigger a new request until the context is relevant enough.

