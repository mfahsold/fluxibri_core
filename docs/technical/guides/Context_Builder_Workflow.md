---
title: Context Builder Workflow
summary: Overview of Fluxibri's retrieval and index building process.
updated: 2026-12-05
---

A curious hummingbird flits from page to page, gathering snippets for the perfect answer.

Fluxibri uses a simple **Context Builder** service to prepare documents for Retrieval-Augmented Generation (RAG). The builder scans `CTX_DOC_DIR` and saves an index to `CTX_PERSIST_PATH`. The `retriever` service then exposes this index via gRPC so the orchestrator can fetch relevant snippets before each prompt.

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

## RAG Flow

When the orchestrator receives a request it calls `Retriever/Retrieve` with the query text. The results are appended to the prompt and sent to the worker.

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
