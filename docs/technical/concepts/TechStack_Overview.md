---
title: Tech Stack Overview
summary: Table of core components with evaluation and potential alternatives.
updated: 2026-12-12
---

# Tech Stack Overview

The table below summarises the key components of Fluxibri, how they are currently implemented and which alternatives were considered. The evaluation draws on practical experience from the Go code base and existing guides.

| Component | Current Implementation | Evaluation | Alternatives |
| --- | --- | --- | --- |
| **Local model management** | `fluxibri model pull` downloads `.gguf` files via HTTP with resume support. Models load via `llama.cpp` bindings. | Works well for quantised Llama models on CPU. Go bindings require care when upstream changes. | HuggingFace CLI (heavy Python stack); Git LFS (clones full repo); other runtimes like `vLLM` or `ctransformers` for GPU support. |
| **Retrieval system** | Go retriever service using RediSearch via the `redissearch` store by default. Optional MP4-based Memvid store. | RediSearch is stable and integrated with Redis; Memvid is experimental but promising for large datasets. | Dedicated vector DBs such as Qdrant or Milvus (feature-rich but heavier). |
| **Orchestrator and scheduling** | Go orchestrator queues jobs in Redis Streams and selects workers based on energy mode. | Simple, robust design; decouples worker restarts. | Full frameworks like Airflow or Ray Serve are overkill and lack energy awareness. |
| **Energy management** | Separate service reads PV and battery data and sets `eco`, `balanced` or `performance`. Can wake big worker via WoL. | Unique approach for local clusters. Needs reliable sensor APIs. | Generic smart-home systems could provide the data but not the orchestration logic. |
| **UI and CLI** | Cobra-based CLI; minimal TUI for tests. | Lightweight and scriptable; no GUI yet. | Web dashboard or OpenAI-compatible API as future option. |
| **Thought Evolve workshop** | Experimental multi-agent naming tool. Uses simple heuristics to rank suggestions. | Good demo of multi-agent setup but results depend heavily on heuristics. | Larger models or classic genetic algorithms offer alternatives but lose the local focus. |
| **Networking & builds** | gRPC connects orchestrator and workers, NFS or SMB shares models. Buildx attaches nodes over TCP 2375 and pushes to the local registry. | Stable for LAN use; smoke tests cover the NodeRegistry and registry setup. | REST or WebSocket APIs; remote container registries |

This overview will be updated as the components evolve.
