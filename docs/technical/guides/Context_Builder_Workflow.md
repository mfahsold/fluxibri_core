---
title: Context Builder Workflow
summary: Overview of Fluxibri's retrieval and index building process.
updated: 2025-09-29
---

A curious hummingbird flits from page to page, gathering snippets for the perfect answer.

Fluxibri uses a simple **Context Builder** service to prepare documents for Retrieval-Augmented Generation (RAG). The command `cmd/context_builder` scans `CTX_DOC_DIR` and writes a JSON index to `CTX_PERSIST_PATH`. The `retriever` service then exposes this index via gRPC so the orchestrator can fetch relevant snippets before each prompt.

```
  Docs (*.md)
       |
       v
 +-------------+
 |ContextBuilder|
 +------+------+
        |
        v
    [ Index ]
        |
     gRPC Query
        v
  +-----+-----+
  | Retriever |
  +-----+-----+
        |
      gRPC
        v
  Orchestrator -> Worker
```

## Steps

1. Place Markdown or text files in the folder defined by `CTX_DOC_DIR`.
2. Build the index once:
   ```bash
   go run ./cmd/context_builder
   ```
   To immediately load the snippets into RediSearch run with `--redis` or set
   `CTX_INDEX_REDIS=1`.
   Pass `--warp` or set `CTX_BUILD_WARP=1` to emit a Warp-Core index alongside the
   JSON snapshot. The builder requests embeddings via `PHI_MINI_ENDPOINT` and
   saves the metadata (default `<CTX_PERSIST_PATH>.warp.gob`). If the embedding
   endpoint is unreachable (`ECONNREFUSED`, timeouts, etc.) the builder now logs a
   friendly info message (`embedding service unavailable`) and continues without
   Warp-Core output; start the phi-mini service or rerun once the endpoint is
   reachable. When Memvid encoding is unavailable the build also continues and the
   retriever falls back to the existing RedisSearch path.

   A lightweight stub is available under `cmd/phi_mini_embed_server` for local
   development. Launch it in a separate terminal and point the context builder at
   the emitted endpoint:

   ```bash
   go run ./cmd/phi_mini_embed_server --addr :9002
   export PHI_MINI_ENDPOINT=http://localhost:9002
   ```

   Quickstart (`scripts/bootstrap/quickstart.sh`) and `fluxibri up` start this
   stub automatically whenever `CTX_STORE=warp` and `PHI_MINI_ENDPOINT` is unset.
   Override the behaviour with `PHI_MINI_ENDPOINT=<https://phi-mini.example.com>`
   to point at a production embedding service or set `PHI_MINI_STUB_DISABLE=1`
   when you want to manage the endpoint yourself.
   Enable `MEMVID_PREVIEW=1` (or set `MEMVID_PREVIEW_PATH`) to emit an additional
   playback-friendly `*.preview.mp4` beside the lossless Memvid archive. The
   preview transcode makes spot-checks via VLC or mpv straightforward while the
   primary file remains byte-for-byte compatible with Warp-Core.
3. Start the retriever service:
   ```bash
   go run ./cmd/retriever
   ```

   The service uses `CTX_STORE` to prioritise backends. Without overrides it
   attempts the Warp-Core store first, then Memvid, and finally RedisSearch.
   To enable the optional HNSW index compile with:
   ```bash
   go build -tags memvid_hnsw ./cmd/retriever
   ```
   Set `PHI_MINI_ENDPOINT` or `FLUXIBRI_BACKEND=llama-server` so `memvid` fetches embeddings
   from an external service.


4. Build the container from the repository root so `pkg/` and `proto/` are present in the context:
   ```bash
   docker build -t fluxi-retriever .
   ```
   The Dockerfile copies these folders directly:
   ```Dockerfile
   COPY ./pkg ./pkg
   COPY ./proto ./proto
   ```

## Storage Backends

Fluxibri keeps the index minimal so even tiny devices can store it. By default
the retriever now prefers the **Warp-Core** metadata emitted by `--warp`, falls
back to **Memvid** when Warp-Core is unavailable, and finally reverts to
**RedisSearch**. Set `CTX_STORE=redissearch` if you want to skip the experimental
stack for a rollout or incident. To force the MP4 path, keep `CTX_STORE=memvid`.
With the `--warp` flag the context builder prepares the Warp-Core index
automatically; if the metadata is missing or fails to load, the service logs a
warning and keeps serving via RedisSearch so the stack stays operational. A
**Qdrant** backend will soon provide full embedding search without external scripts.

When `CTX_STORE=warp`, the CLI now builds long-running services (retriever,
orchestrator, workers) with the `warp_core` tag automatically. Override the
behaviour via `WARP_CORE_FORCE=1` to keep the tag enabled regardless of the
active profile or `WARP_CORE_DISABLE=1` when you need to debug legacy fallbacks.

For multi-node setups, host `CTX_PERSIST_PATH`, its derived `.warp.gob` metadata,
and the Memvid MP4 directory on shared storage (FluxShare, NFS, SMB). Every worker
then mounts the same artefacts and produces consistent retrieval results. The
optional preview file provides a quick replication check without altering the
lossless source video.

## RAG Flow

When the orchestrator receives a request it calls `Retriever/Retrieve` via the generated `pb.RetrieverClient`. The helper `assemblePrompt` in `pkg/orchestrator/server.go` merges these snippets with the original question before dispatching the job to a worker.

```go
func answerWithContext(q string) (string, error) {
    docs, _ := retrieverClient.Retrieve(ctx, &pb.RetrievalRequest{QueryText: q, TopK: 5})
    prompt := systemPrompt + joinDocs(docs.Results) + q
    return llm.Generate(prompt)
}
```

This pipeline keeps answers grounded in your local documents while remaining lightweight.

## Takeaway

The context builder and retriever form a tiny hummingbird nest of knowledge, always ready to supply Fluxibri with fresh context.
