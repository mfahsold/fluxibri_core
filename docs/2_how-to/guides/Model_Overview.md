---
title: "Model Overview → Model Management Guide"
updated: 2026-01-09
---

# Model Overview → Model Management Guide

**This document has been merged into the comprehensive [Model Management
Guide](Model_Management.md).**

# # Quick Links

-   **Full Model Guide**: [Model_Management.md](Model_Management.md)
-   **Model Overview Section**:
    [Model_Management.md#model-overview](Model_Management.md#model-overview)
-   **Model Selection by Tier**:
    [Model_Management.md#model-selection-by-tier](Model_Management.md#model-selection-by-tier)
-   **Core Models Table**:
    [Model_Management.md#core-models](Model_Management.md#core-models)

  -----------------------------------------------------------------------------------------
  Model                   Parameters     Context Length      License     Highlights
  ----------------------- -------------- ------------------- ----------- ------------------
  TinyLlama‑1.1B Chat     1.1B           2K                  Apache 2.0  Sub‑1 GB quant for
                                                                         pipeline smoke
                                                                         tests.

  Phi‑3.5-mini-Instruct   3.8B           8K                  MIT         Small-but-strong
                                                                         assistant for
                                                                         laptops.

  Mistral‑7B Instruct     7B             8K                  Apache 2.0  Default
  v0.2                                                                   llama-server
                                                                         weight with great
                                                                         quality/latency
                                                                         balance.

  Meta-Llama‑3.1‑8B       8B             128K                Llama 3     Extended-context
  Instruct                                                   Community   benchmark target.

  Qwen2.5‑7B Instruct     7B             32K                 Apache 2.0  Multilingual tier
                                                                         with 32K context.

  Qwen2.5-Coder‑7B        7B             32K                 Apache 2.0  Coding-focused
  Instruct                                                               assistant (paired
                                                                         with DeepSeek
                                                                         6.7B).

  DeepSeek-Coder‑6.7B     6.7B           16K                 MIT         Alternative coding
  Instruct                                                               style for pair
                                                                         comparisons.

  MiniLM‑L6‑v2            33M            ---                 Apache 2.0  Embedding backbone
                                                                         for context
                                                                         builder.
  -----------------------------------------------------------------------------------------

The micro worker defaults to TinyLlama. The small worker runs Phi‑3.5
while the large worker uses Mistral‑7B. Optional extras (Llama‑3.1‑8B,
Qwen2.5, DeepSeek) are ready to mount for benchmarks. MiniLM still
powers the context builder.

Weights are pulled from curated GGUF repositories listed in
`.env.example` (TinyLlama, Phi‑3.5, Mistral‑7B, Meta-Llama‑3.1‑8B,
Qwen2.5, DeepSeek-Coder, Gemma‑2).

Takeaway: with these sizes you can host a full stack on commodity
hardware.
