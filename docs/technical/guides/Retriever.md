---
title: Retriever Service
summary: Provide context over gRPC using RediSearch or Memvid.
updated: 2025-07-27
---

# Retriever

The **retriever** exposes stored documents via gRPC so the orchestrator can assemble prompts. It chooses a backend based on `CTX_STORE`. Any value other than `memvid` currently maps to the RediSearch backend.

## Environment variables

| Variable | Description |
| -------- | ----------- |
| `RETRIEVER_PORT` | gRPC port to listen on (default `9001`) |
| `CTX_STORE` | Retrieval backend: `memvid`, `redissearch`, `hybrid`/`parallel` |
| `CTX_DOC_DIR` | Folder with documents to index |
| `MEMVID_PATH` | MP4 file used by the Memvid backend (default `${CTX_DOC_DIR}/memvid.mp4`) |
| `MEMVID_RS_BIN` | Optional path to the `memvid-rs` binary for encoding and search |
| `RS_INDEX_NAME` | Name of the RediSearch index (default `emb_idx`) |
| `REDIS_RS_HOST` | Host for RediSearch (fallback `REDIS_HOST`) |
| `REDIS_RS_PORT` | Port for RediSearch (fallback `REDIS_PORT`) |

`fluxibri dev-up` looks for Redis modules in `${REDIS_MODULES_DIR:-/usr/lib/redis/modules}`.
Ensure `redisearch.so` is available there. You can still install `redis-redisearch` via apt
or simply run `scripts/setup_redisearch.sh`. The helper handles the downloaded `.deb` path
and works without root privileges.
Container deployments rely on the `redis/redis-stack-server` image which already bundles the module.
The startup helper only verifies the module when `CTX_STORE` is set to `redissearch`,
`hybrid` or `parallel`. The default `CTX_STORE=llama` therefore expects the module to be present without any check.

See [Environment.md](Environment.md) for a description of every option.


For background on the `MEMVID_*` variables see [Memvid Vector Store](../concepts/MemvidVectorStore.md).


## Example call

```bash
grpcurl -plaintext -d '{"queryText":"test","topK":3}' \
  localhost:${RETRIEVER_PORT:-9001} fluxibri.orchestrator.Retriever/Retrieve
```
