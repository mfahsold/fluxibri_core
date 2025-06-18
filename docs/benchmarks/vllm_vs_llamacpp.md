---
title: vLLM vs llama.cpp
summary: Early throughput measurements comparing both backends.
updated: 2025-07-27
---

# vLLM vs llama.cpp

Initial tests on an RTX 4090 show vLLM generating around **60 tokens/s** with Mistral‑7B while the current llama.cpp backend reaches about **35 tokens/s** using the same model.

These measurements assume the stack is running as outlined in [../guides/Quickstart.md](../guides/Quickstart.md).

The benchmark uses the `worker_big` binary. Set `FLUXIBRI_BACKEND=vllm` to enable the GPU server and `VLLM_ENDPOINT` if it runs on a different host.

Note: See [../concepts/GPU_Backend.md](../concepts/GPU_Backend.md) for details on enabling vLLM.
