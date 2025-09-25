---
title: Pipeline Architecture
summary: Overview of clients, orchestrator control plane, retrieval tier, and workers.
updated: 2025-09-25
---

*Tiny wings now choreograph the whole flock, not just a single worker hop.*

This page sketches Fluxibri’s end-to-end pipeline: who talks to the orchestrator, how scheduling decisions are made, and which data stores feed the workers. For a chronological walkthrough see [Prompt-to-Answer Pipeline](Prompt2Answer_Pipeline.md).

## Layered Overview

```mermaid
flowchart LR
    subgraph Clients
        cli[CLI & TUI]
        kiosk[Fluxi Kiosk]
        api[API integrations]
    end

    subgraph ControlPlane[Control plane]
        orch[Orchestrator gRPC]
        sched[Scheduler & use-case policy]
        node[(NodeRegistry gRPC)]
        honey[(Honey Badger negotiator)]
    end

    subgraph RetrievalTier[Retrieval tier]
        retr[Retriever service]
        warp[(Warp-Core Y index)]
        memvid[(Memvid store)]
        redisIdx[(RediSearch index)]
        qdrant[(Qdrant optional)]
    end

    subgraph DataPlane[Data plane]
        redis[(Redis streams & worker registry)]
        models[(GGUF models + llama.cpp libs)]
    end

    subgraph Workers
        micro[worker_micro]
        small[worker_small]
        big[worker_big]
        voice[voice_worker]
    end

    cli --> orch
    kiosk --> orch
    api --> orch

    orch --> sched
    sched --> orch
    orch --> node
    node --> orch
    orch -.-> honey
    honey -.-> orch

    orch --> retr
    retr --> warp
    retr --> memvid
    retr --> redisIdx
    retr -.-> qdrant

    orch --> redis
    redis --> orch

    redis --> micro
    redis --> small
    redis --> big
    redis --> voice

    micro --> models
    small --> models
    big --> models
    voice --> models

    micro --> redis
    small --> redis
    big --> redis
    voice --> redis
```

## Control Plane

- **Orchestrator (`LLMService`)** accepts gRPC and HTTP requests from the CLI, TUI, kiosk, and third-party clients. It decorates prompts, collects metrics, and owns the job life cycle.
- **Scheduler & policies** combine use-case rules (voice, science, default) with energy modes (`eco`, `balanced`, `performance`). Hardware data from the NodeRegistry plus active-job counts from Redis guide the final choice.
- **NodeRegistry** is a gRPC service backed by YAML files. Workers register, heartbeat, and publish hardware info; the orchestrator watches the files so changes land without restarts.
- **Honey Badger** (optional today) exposes an energy budget API. When enabled the orchestrator asks it for approval before queueing power-hungry jobs.

## Retrieval Tier

- The retriever prefers Warp-Core’s Y-only index, then Memvid, then RediSearch. If `CTX_STORE=qdrant` is set it switches to the Qdrant backend.
- Memvid loads pre-encoded video shards (`*.warp.mp4`) and falls back to RediSearch when a store has not been built.
- Context documents and metadata are returned to the orchestrator, which merges them into the final prompt and exposes the snippets to clients.

## Workers and Data Plane

- **Redis** hosts `jobs.micro/small/big` streams, voice queues, worker registry hashes (`nodes:<id>`), and result lists (`result:<jobID>`). Workers stream partial tokens over pub/sub (`stream:<jobID>`).
- **worker_micro/worker_small/worker_big** wrap llama.cpp or bitnet backends. They honour energy modes by preferring CPU-first models unless performance mode is active.
- **voice_worker** consumes a dedicated queue, orchestrates Whisper, VAD, and Piper, and writes structured transcripts back to Redis.
- Model artefacts live under the configured cache (`MODEL_CACHE`, `*_MODEL_PATH`). The Quickstart tooling keeps llama.cpp static libs current for each architecture.

## Takeaway

Requests enter through the orchestrator, which retrieves context, consults the NodeRegistry and scheduler, and pushes jobs onto Redis streams. Workers pop jobs, run local models, stream tokens back, and persist final answers so clients can collect results with minimal round-trips.
