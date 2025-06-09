---
title: MP4 Vector Store
summary: Experimental approach for storing document embeddings in an MP4 file and searching them quickly.
updated: 2025-06-07
---

# MP4 Vector Store (Memvid)

This approach stores all text embeddings in a single MP4 file. The Python library [**memvid**](https://github.com/Olow304/memvid) handles the encoding and provides a simple retriever.

## Motivation
- Persistent storage without a separate database
- Sequential reads promise fast search times
- Works even on low-powered hardware like the Raspberry Pi 5

## Funktionsweise
1. Dokumente werden mit Docling eingelesen und in Chunks aufgeteilt.
2. `MemvidEncoder` berechnet Embeddings und schreibt sie in ein MP4-Video.
3. `MemvidRetriever` liest die Datei sequenziell aus und findet ähnliche Chunks.

```mermaid
flowchart TD
    D[Docling] --> E[MemvidEncoder]
    E --> V[(MP4-Video)]
    subgraph Memvid
        V --> I[Index]
    end
    I --> R[Retriever]
    R --> C((Context Builder))
```

## Nutzung

Enable the store via `CTX_STORE=memvid` in the `.env`. If the library or video is missing, Fluxibri automatically falls back to the classic LlamaIndex. In the experimental hybrid mode (`CTX_STORE=hybrid`) Memvid and LlamaIndex are queried in parallel. The MP4 file is stored next to `llama_index.json` by default.

## Ausblick

The approach is experimental. Initial tests suggest sub-second retrieval times with millions of chunks. This could allow Fluxibri to operate without a separate vector database in the long run.

### Open tasks

- **CTX-20** – Reindex only when the energy manager reports "performance" mode.
- **CTX-21** – Embed new or changed documents incrementally instead of re-encoding everything.
- **CTX-22** – The HybridRetriever will query Memvid and LlamaIndex in parallel to reduce latency.
- **CTX-23** – If the ``memvid`` package is missing, Fluxibri will log a clear hint in the future.
