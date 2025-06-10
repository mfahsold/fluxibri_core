---
title: Backchannel How-To
summary: Explains the optional backchannel that lets workers fetch extra context while answering.
updated: 2025-06-07
---

# Backchannel How-To

This guide explains how the optional **backchannel** works.
It allows workers to fetch additional context snippets while an answer is in progress.

## Redis-Channel

The orchestrator listens on the Pub/Sub channel `backchannel.requests` where services can send JSON messages such as:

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

A worker enables the backchannel through the `ENABLE_BACKCHANNEL` setting.
On startup it opens a gRPC stream, sends an "init" message and waits for replies.
Further context requests are published via the Redis channel `backchannel.requests` (see `send_backchannel_request`).
The orchestrator invokes the retriever, streams the hits back and the worker stores each package under `ctx:<job_id>` in Redis so running prompts can load the snippets dynamically.

Before the first call the worker should run `wait_for_backchannel()` to check that the background thread is ready.

### Flow
1. The worker starts the gRPC stream and sends `init`.
2. Additional context requests are published via `send_backchannel_request` on `backchannel.requests`.
3. `BackchannelService` pulls the request from Redis, performs a retrieval step and streams the documents back.
4. The worker stores the received snippets under `ctx:<job_id>` so the prompt can read them.

