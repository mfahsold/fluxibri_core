---
title: Pipeline Architecture
summary: Overview of orchestrator, workers and data flow.
updated: 2026-10-07
---

*Tiny wings guide each packet through the stack.*

This page sketches the major components in Fluxibri's pipeline. For the step-by-step flow see [Prompt-to-Answer Pipeline](../../concepts/Prompt_to_Answer_Pipeline.md).

## Orchestrator

The orchestrator listens for gRPC requests, queries the retriever for context and schedules jobs. It writes tasks to Redis streams based on worker size (`jobs.micro`, `jobs.small`, `jobs.big`).

## Workers

Workers subscribe to their queue, load models and stream tokens back via `stream:<jobID>`. The final answer lands under `result:<jobID>` so clients can fetch the complete text.

## Data Flow

```mermaid
sequenceDiagram
    participant C as Client
    participant O as Orchestrator
    participant R as Redis
    participant W as Worker

    C->>O: Generate(prompt)
    O->>R: XADD jobs.*
    W-->>R: XREAD jobs.*
    W->>R: XADD stream:<jobID>
    O->>C: SSE tokens
```

## Takeaway

A small gRPC call sets the hummingbird in motion: jobs pass through Redis, workers generate the reply and tokens stream right back to the caller.
