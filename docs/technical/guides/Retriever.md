---
title: Retriever Service
summary: Provide context over gRPC using RediSearch, Memvid or Warp.
updated: 2025-10-05
---

*A humble hummingbird ushers us in.*

# Retriever

The **retriever** exposes stored documents via gRPC so the orchestrator can assemble prompts. It chooses a backend based on `CTX_STORE`. Without overrides the service now tries Warp-Core first, falls back to Memvid when available, and finally reverts to RediSearch so requests never fail.

## Environment variables

| Variable | Description |
| -------- | ----------- |
| `RETRIEVER_PORT` | gRPC port to listen on (default `9001`) |
| `CTX_STORE` | Retrieval backend: `memvid`, `warp` or `redissearch` |
| `CTX_DOC_DIR` | Folder with documents to index |
| `MEMVID_PATH` | MP4 file used by the Memvid backend (default `${CTX_DOC_DIR}/memvid.mp4`) |
| `WARP_PATH` | Warp metadata file used by the Warp backend (default `<CTX_PERSIST_PATH without extension>.warp.gob`) |
| `MEMVID_RS_BIN` | Optional path to the `memvid-rs` binary for encoding and search |
| `RS_INDEX_NAME` | Name of the RediSearch index (default `emb_idx`) |
| `REDIS_RS_HOST` | Host for RediSearch (fallback `REDIS_HOST`) |
| `REDIS_RS_PORT` | Port for RediSearch (fallback `REDIS_PORT`) |

`fluxibri up` requires the Redis Stack container. Start it with `scripts/start_redis_stack.sh` (or `docker compose up redis`) before running the retriever. No local `redis-server` fallback is supported. The helper script resolves `REDIS_CONF` to an absolute path so Docker mounts the file correctly.
Redis Stack already bundles the RediSearch module, so no extra files are needed. The startup helper verifies the container whenever you pin the backend to `redissearch`.
With the default preference (`CTX_STORE=warp`) the service attempts to load the Warp-Core metadata when the binary was compiled with the `warp_core` build tag; if that fails it defers to Memvid, and finally to RediSearch. Set `CTX_STORE=memvid` to prioritise the MP4 artefacts or `CTX_STORE=redissearch` to bypass the experimental pipeline entirely. Unknown values log a warning and follow the warp → memvid → redis order.

`fluxibri up` creates the index after the module loads, so you rarely need
to run `setup_rs_index` manually. Use the command only when you want to rebuild
the schema.

See [Environment.md](Environment.md) for a description of every option.

For connection errors see [Troubleshooting](Troubleshooting.md#retriever-not-listening).


For background on the `MEMVID_*` variables see [Memvid Vector Store](../concepts/MemvidVectorStore.md).


## Example call

```bash
grpcurl -plaintext -d '{"queryText":"test","topK":3}' \
  localhost:${RETRIEVER_PORT:-9001} fluxibri.orchestrator.Retriever/Retrieve
```

## How search works

Our tiny hummingbird currently relies on a case-insensitive substring match.
Questions must contain the same words as the indexed snippets or the retriever
returns an empty set. When no match is found the orchestrator attempts an
automatic translation step so German or French queries may still hit English
documents. Set `--translate=false` on the CLI when you want to skip this step.
This fallback works best for short phrases.
The LLM models can generate responses in many languages; translation merely aligns the search with our English index.
 The translator needs network access; offline queries skip this step.
Work to add a `qdrant` backend is paused, so the stub simply returns `nil`. See [Qdrant Backend Plan](../concepts/Qdrant_Backend_Plan.md) for the proposed design.
Vector search development will resume once Redis and memvid prove stable.

**Takeaway:** phrase questions like the source text until vector search arrives.

## Metrics

Prometheus exposes `retriever_zero_results_total{backend}` whenever a request returns no documents, `retriever_latency_seconds{backend}` for end-to-end lookup latency, and `retriever_translation_fallback_total` counting language translation retries. Watch these to catch recall regressions, slow backends, or overuse of the translation fallback (consider multilingual embeddings when the counter grows).
