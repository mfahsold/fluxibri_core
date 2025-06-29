---
title: Open Source AI Trends 2025
summary: Snapshot of popular frameworks and how they compare to Fluxibri's stack.
updated: 2025-12-01
---

_A bright flutter chases the latest buzz._ Fluxibri peers at new projects that rise quickly in the AI community. This table highlights notable contenders and how they differ from our current approach.

## Vector databases

| Project      | Language    | Notes                                                                                                           | License      |
| ------------ | ----------- | --------------------------------------------------------------------------------------------------------------- | ------------ |
| **Qdrant**   | Rust / gRPC | Efficient HNSW search, good CPU performance. Chosen for our prototype.                                          | Apache-2.0   |
| **Chroma**   | Python      | Simple local DB with embeddings stored on disk. Works well for small datasets but lacks gRPC.                   | Apache-2.0   |
| **Weaviate** | Go          | Mature REST and GraphQL APIs, supports hybrid search and distributed clusters. Heavier footprint.               | BSD-3-Clause |
| **Milvus**   | C++ / Go    | Large-scale system with GPU acceleration and many features. Requires more resources than Qdrant.                | Apache-2.0   |
| **PGVector** | C extension | Adds vector search to PostgreSQL. Convenient when a relational DB already exists, but slower for large corpora. | PostgreSQL   |

## Retrieval frameworks

| Project        | Focus                                                                          | Integration style |
| -------------- | ------------------------------------------------------------------------------ | ----------------- |
| **LangChain**  | Chains LLM calls with Python helpers. Huge ecosystem but heavy dependencies.   |
| **LlamaIndex** | Document loaders and query pipelines in Python. Works with many vector stores. |
| **Haystack**   | Modular RAG pipelines, strong Elasticsearch support. Python heavy.             |
| **Jina**       | Multimodal routing framework written in Python. Suited for microservices.      |

Fluxibri currently opts for minimal Go services with Redis Streams for queuing. The Qdrant backend aims to add fuzzy search without adopting a full Python stack. Future experiments may explore the other options when we evaluate distributed setups.

**Takeaway:** Staying lightweight keeps the hummingbird agile, yet these projects provide inspiration and potential building blocks when our needs grow.
