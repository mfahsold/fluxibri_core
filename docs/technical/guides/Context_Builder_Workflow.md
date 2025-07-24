---
title: Context Builder Workflow
summary: Overview of Fluxibri's retrieval and index building process.
updated: 2026-12-16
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

   Systemd setups can trigger `context-builder.service` instead of running the
   command manually. The unit mounts `CTX_DOC_DIR`, sets `CTX_ONESHOT=1` and
   stops after the new index is written.
3. Start the retriever service:
   ```bash
   go run ./cmd/retriever
   ```

   The service uses `CTX_STORE` to pick `redissearch` or the experimental `memvid` backend.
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
the retriever relies on **RediSearch**. Set `CTX_STORE=memvid` to encode snippets
into a compressed MP4 file and load them directly from memory. A **Qdrant**
backend will soon provide full embedding search without external scripts.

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
