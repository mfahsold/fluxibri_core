---
title: Qdrant Backend Plan
summary: Outline a vector search integration using Qdrant for cross-language retrieval.
updated: 2025-07-29
---

*A nimble hum soars toward a new perch.* Our hummingbird seeks a reliable vector store that speaks many tongues. Qdrant offers an open-source solution with a compact footprint and gRPC API. Its Rust core is efficient even on small systems. Work on this integration is on hold while Redis and memvid take priority.

## Why Qdrant?

- Mature project with active community
- gRPC interface fits our existing services
- Supports HNSW indexes and cosine similarity out of the box
- Can run on CPU with modest memory needs

## Planned integration

1. Add a `qdrant` build tag and backend implementation in the retriever.
2. Compute embeddings via the existing Llama service or llama-server.
3. Store vectors in a Qdrant collection named `fluxibri_docs`.
4. Schedule reindexing jobs during *performance* mode so heavy work occurs while solar power is plentiful.

This approach keeps GPU usage optional while enabling fuzzy and cross-language queries. A minimal stub is already present in `pkg/retriever` and will evolve once Qdrant client tests land.

**Takeaway:** Qdrant gives our hummingbird a stable landing zone for embeddings without sacrificing energy efficiency.
