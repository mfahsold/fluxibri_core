---
title: Dual Backend Strategy
summary: Why Fluxibri splits LLM serving into CPU and GPU paths.
updated: 2027-04-22
---

*A nimble hummingbird chooses a different flower for each drop of nectar.*

Fluxibri follows the same idea by providing two distinct backends. Small jobs fly through the CPU runtime while large or MoE models soar on the GPU.

## CPU backend

*Our tiny bird first drinks from a simple bloom.*

The CPU worker builds on `llama.cpp` and focuses on portability. Quantised models run on everyday laptops and edge boxes with minimal dependencies. The tiny context switch keeps latency under five tokens.

## GPU/MoE backend

*Then it darts toward the vibrant petals of GPUs.*

vLLM or DeepSpeed handle bigger models and mixture‑of‑experts setups. They excel at batching and sharding across multiple cards, reaching over 20k tokens per second.

## Routing

*A guiding breeze helps the bird pick the next flower.*

The orchestrator decides which backend to use. Short prompts or requests for lightweight models go to the CPU pool. Everything that requires more memory or uses MoE features lands on the GPU backend.

## Takeaway

Two backends keep Fluxibri efficient: CPUs serve quick tasks anywhere, while GPUs unleash heavy models when power is available.
