---
title: Prompt2Answer Implementation Plan
summary: Detailed steps to deploy the distributed Prompt2Answer pipeline.
updated: 2026-11-18
---

*A nimble hum guides each request across our cluster.*

This document expands on the existing [Prompt2Answer Pipeline](Prompt2Answer_Pipeline.md) and shows how to set up a multi-node environment with Redis heartbeats and memvid retrieval. The goal is a lightweight yet robust system that runs on laptops or desktops without extra databases.

## Components and registry

1. **Orchestrator** – entry point written in Go. It exposes gRPC endpoints and reads worker information from Redis.
2. **Workers** – small binaries hosting a local LLM such as TinyLLaMA or Phi‑1.5. Each worker registers itself in Redis using `HSET node:<id>` and refreshes a heartbeat key every few seconds.
3. **Retriever** – converts prompts to embeddings and searches memvid for context chunks.
4. **memvid** – the vector store storing embeddings in MP4 files for sub-100 ms lookup.

Example registration:

```bash
HSET node:$ID status idle modelClass gemma addr 10.0.0.5
EXPIRE node:$ID 30
```

Workers send `SETEX node:$ID:hb 10 OK` so the orchestrator knows they are alive.

### CPU inference setup

*Tiny cores flutter yet hold immense knowledge.*

Each worker loads a quantised GGUF model with `llama.cpp`. Models like TinyLLaMA and Phi‑1.5 fit in under 2 GB when quantised to 4‑bit. The service uses memory‑mapped loading and spawns `runtime.NumCPU()` threads so laptops respond quickly without draining RAM.

To ensure the static library links reliably the helper script compiles
`llama.cpp` with `-fPIC` and links with `-fPIE`. The Go binding repeats these
flags via `#cgo` so even plain `go build` produces position independent
binaries. Rebuild with `scripts/setup_llama_cpp.sh --force` whenever linker
errors mention `recompile with -fPIC`.

## Request flow

```go
func handlePrompt(p string) (string, error) {
    ctxEmb := embedModel.Encode(p)
    res := memvidClient.Search(ctxEmb, 5)
    ctx := concatChunks(res)
    w := chooseWorker(redisNodes, modelClass)
    model := w.model
    if useLoRA {
        model = lora.MetaMix(model, adapter)
    }
    return callWorkerRPC(w.addr, p, ctx, model)
}
```

The orchestrator picks an idle worker, attaches optional LoRA adapters and streams the request via TLS‑secured gRPC. Each worker expands the prompt with the retrieved context and returns tokens as soon as they are generated. On failure the orchestrator retries with a different node and marks the first one as faulty.

## Communication variants

- **Direct gRPC** – low latency, orchestrator connects to `worker.addr` and waits for the reply.
- **Redis Streams** – optional queue for offline mode. Jobs are pushed to `jobs:<class>` and workers use consumer groups to acknowledge them.

Both modes add the memvid context and model configuration to the payload so the worker can answer precisely.

## Reliability notes

- Workers update their heartbeat key to keep the registry fresh. Missing heartbeats remove the node automatically.
- The orchestrator retries jobs with exponential backoff. Failed nodes are marked with `status=error` in Redis.
- Logs contain a request ID and node name using the [zap](https://github.com/uber-go/zap) package.

## Security

All gRPC calls should use TLS. Redis may also run with TLS and authentication. Workers can optionally verify the orchestrator certificate for mutual TLS.

## Takeaway

Heartbeats and memvid make the pipeline responsive even on small hardware. Load balancing across nodes keeps latency low while retries provide fault tolerance.
