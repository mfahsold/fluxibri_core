---
title: "Research Digest July 2027"
summary: Key insights from recent LLM papers that can boost Fluxibri
updated: 2027-07-26
---
*An eager hummingbird collects bright research blossoms.*

## 1. Adaptive Recursion
Token-selective loops halve KV-cache use and double throughput. Routing "hard" tokens through more layers saves energy while keeping accuracy high. DeepMind's Mixture-of-Recursions shows how a tiny router and top‑k exit control loop depth.

**Takeaway:** Dynamic loop counts let us tune energy per token.

## 2. Multi-Token Prediction
A single Gated-LoRA adapter with a small sampler emits up to five tokens per forward pass. Eight masks averaged 3.2 tokens/step in the GSM8K benchmark.

**Takeaway:** Parallel token emission improves throughput without touching core kernels.

## 3. Lizard Linearisation
Gated linear attention with a sliding window and four global summaries keeps memory flat even at 32k tokens. Converting existing weights is straightforward.

**Takeaway:** Long prompts remain fast without quadratic growth.

## 4. Gemini Embedding with Matryoshka
Variable-length embedding slices shrink vector indexes by roughly 14× while preserving quality. The technique fits well with on-device retrieval.

**Takeaway:** Smaller embeddings mean leaner RAG on mobile devices.

## 5. MLX CUDA Backend
Apple's MLX array library now runs on NVIDIA GPUs via an experimental CUDA backend. Toggle flags during the build to select cpu, metal or cuda.

**Takeaway:** A cross-backend abstraction can simplify our own CPU⇄GPU⇄NPU runtime.

## Next steps
- Prototype a scheduler that chooses recursion depth and mask count based on live power data.
- Store Lizard conversion parameters and Matryoshka slices as optional download segments.
- Reuse MLX's build flags as inspiration for a `--target` option.
All three items now appear in the [Backlog](../../general/backlog.md#consolidated-backlog-2026).

*Fluxibri's wings beat faster when new nectar fuels each flight.*
