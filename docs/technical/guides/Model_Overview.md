---
title: Model Overview
summary: This guide has been consolidated into the Model Management Guide.
updated: 2025-10-01
---

# Model Overview → Model Management Guide

**This document has been merged into the comprehensive [Model Management Guide](Model_Management.md).**

## Quick Links

- **Full Model Guide**: [Model_Management.md](Model_Management.md)
- **Model Overview Section**: [Model_Management.md#model-overview](Model_Management.md#model-overview)
- **Model Selection by Tier**: [Model_Management.md#model-selection-by-tier](Model_Management.md#model-selection-by-tier)
- **Core Models Table**: [Model_Management.md#core-models](Model_Management.md#core-models)

| Model | Parameters | Context Length | License | Highlights |
|-------|-----------|---------------|---------|------------|
| Gemma-3n E2B‑1.1B Chat | 1.1B | 4K | Apache 2.0 | Sub‑1 GB quantised build for quick tests. |
| Phi‑1.5 | 1.3B | 4K | MIT | Decent reasoning with minimal footprint. |
| Mistral‑7B Instruct v0.2 | 7B | 8K | Apache 2.0 | Balanced quality and performance for general tasks. |
| MiniLM‑L6‑v2 | 33M | — | Apache 2.0 | 384‑dimensional sentence embeddings. |


The micro worker defaults to Gemma-3n E2B. The small worker runs Phi‑1.5 while the large worker uses Mistral‑7B. MiniLM powers the context builder.
Weights for Gemma come from `unsloth/gemma-3n-E2B-it-GGUF`.
Gemma-3n replaced TinyLlama as the standard micro model after the 2026 refactor.
Takeaway: with these sizes you can host a full stack on commodity hardware.
