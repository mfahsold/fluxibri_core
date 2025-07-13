---
title: Retriever Service
summary: Provide context over gRPC using RediSearch or Memvid.
updated: 2025-07-28
---

*A humble hummingbird ushers us in.*

# Retriever

The **retriever** exposes stored documents via gRPC so the orchestrator can assemble prompts. It chooses a backend based on `CTX_STORE`. Any value other than `memvid` currently maps to the RediSearch backend.

## Environment variables

| Variable | Description |
| -------- | ----------- |
| `RETRIEVER_PORT` | gRPC port to listen on (default `9001`) |
| `CTX_STORE` | Retrieval backend: `memvid` or `redissearch` |
| `CTX_DOC_DIR` | Folder with documents to index |
| `MEMVID_PATH` | MP4 file used by the Memvid backend (default `${CTX_DOC_DIR}/memvid.mp4`) |
| `MEMVID_RS_BIN` | Optional path to the `memvid-rs` binary for encoding and search |
| `RS_INDEX_NAME` | Name of the RediSearch index (default `emb_idx`) |
| `REDIS_RS_HOST` | Host for RediSearch (fallback `REDIS_HOST`) |
| `REDIS_RS_PORT` | Port for RediSearch (fallback `REDIS_PORT`) |

`fluxibri dev-up` looks for Redis modules in `${REDIS_MODULES_DIR:-/usr/lib/redis/modules}` when running a plain `redis-server` binary.
`redis-stack-server` already bundles the module so additional files are optional.
Install `redisearch.so` via `fluxibri install` or run `scripts/setup_redisearch.sh` when you need a standalone `redis-server`.
The helper resolves the downloaded `.deb` automatically and asks for `sudo` only when necessary.
The startup helper verifies the module only when `CTX_STORE=redissearch` and now
aborts with a clear message when it is missing.
Any other value still falls back to RediSearch without additional checks.

`fluxibri dev-up` creates the index after the module loads, so you rarely need
to run `setup_rs_index` manually. Use the command only when you want to rebuild
the schema.

See [Environment.md](Environment.md) for a description of every option.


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
An upcoming `qdrant` backend will switch to real embeddings so fuzzy and
cross-language queries no longer depend on exact wording.

**Takeaway:** phrase questions like the source text until vector search arrives.
