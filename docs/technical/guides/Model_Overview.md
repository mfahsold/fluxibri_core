---
title: Model Overview
summary: Key attributes of supported models for the orchestrator.
updated: 2025-06-29
---

*A nimble hummingbird picks the best nectar source before taking flight.*

Fluxibri relies on a handful of open models optimised for local workloads. This table lists the core properties so that orchestrators and workers can select the right tool.

| Model | Parameters | Context Length | License | Highlights |
|-------|-----------|---------------|---------|------------|
| Gemma-3n E2B‑1.1B Chat | 1.1B | 4K | Apache 2.0 | Sub‑1 GB quantised build for quick tests. |
| Phi‑1.5 | 1.3B | 4K | MIT | Decent reasoning with minimal footprint. |
| Gemma-3n E2B | ~2B | up to 128K | Gemma license | Lightweight variant designed for phones and edge devices. |
| Mistral‑7B Instruct v0.2 | 7B | 8K | Apache 2.0 | Balanced quality and performance for general tasks. |
| MiniLM‑L6‑v2 | 33M | — | Apache 2.0 | 384‑dimensional sentence embeddings. |

The micro worker defaults to Gemma-3n E2B. The small worker runs Phi‑1.5 while the large worker uses Mistral‑7B. MiniLM powers the context builder.
Weights for Gemma come from `unsloth/gemma-3n-E2B-it-GGUF`.

Takeaway: with these sizes you can host a full stack on commodity hardware.
