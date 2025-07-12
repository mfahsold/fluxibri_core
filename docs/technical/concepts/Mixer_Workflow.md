---
title: Mixer Workflow
summary: How Memvid guides LoRA adapters into a single tune.
updated: 2026-11-20
---

# Mixer Workflow

*A hummingbird darts between flowers, blending each taste into a richer nectar.*

The mixer combines several LoRA adapters on the CPU to craft a temporary model that answers a specific query. Before merging, it searches for related training snippets stored in a Memvid MP4 file. The location of that file is set via the environment variable `MEMVID_PATH`. To enable the store, set `CTX_STORE=memvid` as explained in the [Environment guide](../guides/Environment.md#ctx_store).

```mermaid
flowchart TD
    Q(Query) --> S[Memvid Search]
    S -->|results| M[LoRA Mixer]
    A1[Adapter A] --> M
    A2[Adapter B] --> M
    M --> P((Prompt Encoder))
```

The Memvid retriever returns the most relevant dataset descriptors. The mixer then selects matching LoRA adapters and stitches their weights together using CPU instructions.

## Pseudocode

```go
vid := memvid.Open(os.Getenv("MEMVID_PATH"))
frames := vid.Search(query) // top matches
adapters := LoadAdapters(frames)
combo := Mix(adapters)
reply := combo.Generate(prompt)
```

Adapters remain untouched on disk. The combined result is discarded after serving the response, keeping memory usage predictable.

**Takeaway:** Quick lookups from Memvid steer which adapters join the dance, so even CPU-only systems benefit from targeted knowledge.

## See also

- [Environment variables](../guides/Environment.md)
- [Memvid Vector Store](MemvidVectorStore.md)
