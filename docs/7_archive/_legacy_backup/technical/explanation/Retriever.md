*A humble hummingbird ushers us in.*

# Retriever

The **retriever** exposes stored documents via gRPC so the orchestrator
can assemble prompts. It chooses a backend based on `CTX_STORE`. Without
overrides the service tries Warp-Core first, then Memvid, and finally
RediSearch so requests never fail. The service attempts each backend in
configured priority order, skipping any that fail health checks, and
continues through all backends even if one returns zero results before
falling back to empty results only as a last resort.

# # Environment variables

  --------------------------------------------------------------------------------
  Variable                      Description
  ----------------------------- --------------------------------------------------
  `RETRIEVER_PORT`              gRPC port to listen on (default `9001`)

  `CTX_STORE`                   Retrieval backend: `memvid`, `warp` or
                                `redissearch`

  `CTX_DOC_DIR`                 Folder with documents to index

  `MEMVID_PATH`                 MP4 file used by the Memvid backend (default
                                `${CTX_DOC_DIR}/memvid.mp4`)

  `WARP_PATH`                   Warp metadata file used by the Warp backend
                                (default
                                `<CTX_PERSIST_PATH without extension>.warp.gob`)

  `MEMVID_RS_BIN`               Optional path to the `memvid-rs` binary for
                                encoding and search

  `RS_INDEX_NAME`               Name of the RediSearch index (default `emb_idx`)

  `REDIS_RS_HOST`               Host for RediSearch (fallback `REDIS_HOST`)

  `REDIS_RS_PORT`               Port for RediSearch (fallback `REDIS_PORT`)
  --------------------------------------------------------------------------------

`fluxibri up` requires the Redis Stack container. Let the TUI launch it
automatically or run `scripts/start_redis_stack.sh` before starting the
retriever. No local `redis-server` fallback is supported. The helper
script resolves `REDIS_CONF` to an absolute path so Docker mounts the
file correctly and waits for the container health check, so manual
`docker compose` invocations are no longer necessary. Redis Stack
already bundles the RediSearch module, so no extra files are needed. The
startup helper verifies the container whenever you pin the backend to
`redissearch`. With the default preference (`CTX_STORE=warp`) the
service attempts to load the Warp-Core metadata when the binary was
compiled with the `warp_core` build tag; if that fails it defers to
Memvid, and finally to RediSearch. Set `CTX_STORE=memvid` to prioritise
the MP4 artefacts or `CTX_STORE=redissearch` to bypass the experimental
pipeline entirely. Unknown values log a warning and follow the warp →
memvid → redis order.

`fluxibri up` creates the index after the module loads, so you rarely
need to run `setup_rs_index` manually. Use the command only when you
want to rebuild the schema.

See [Environment.md](Environment.md) for a description of every option.

For connection errors see
[Troubleshooting](Troubleshooting.md#retriever-not-listening). For
background on the `MEMVID_*` variables see [Memvid Vector
Store](../concepts/MemvidVectorStore.md). \## Example call

``` bash
grpcurl -plaintext -d '{"queryText":"test","topK":3}' \
  localhost:${RETRIEVER_PORT:-9001} fluxibri.orchestrator.Retriever/Retrieve
```

# # How search works

The retriever service uses sophisticated vector similarity search, not
substring matching. It performs: - **Warp-Core ANNS**: SIMD-optimized
similarity search with YCbCr compressed embeddings - **Product
Quantization (PQ)**: Product quantization for efficient distance
computation - **Multi-stage refinement**: IVF indexing → PQ reranking →
AVQ refinement → YCbCr decoding as needed

The service prioritizes backends in configurable order (`CTX_STORE=warp`
by default): 1. Warp-Core (GPU-accelerated, highest accuracy) 2. Memvid
(video-encoded residual storage) 3. RedisSearch (fallback vector HNSW)

When no matches are found within the similarity threshold (default
τ=0.5), the service attempts automatic query translation for
multilingual users. Set `--translate=false` or disable
`WEB_RESEARCH_ENABLED=false` to skip network-dependent operations.
Vector search provides semantic matching rather than exact keyword
matching, and the PQ compression maintains high recall even at
storage/ingestion compression ratios.

**Takeaway:** Ask natural questions in any language; semantic similarity
finds relevant context, not just clippy matches.

# # Metrics

Prometheus exposes `retriever_zero_results_total{backend}` whenever a
request returns no documents, `retriever_latency_seconds{backend}` for
end-to-end lookup latency, and `retriever_translation_fallback_total`
counting language translation retries. Watch these to catch recall
regressions, slow backends, or overuse of the translation fallback
(consider multilingual embeddings when the counter grows).
