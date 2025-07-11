---
title: GPU Backend
summary: Overview of the optional GPU backends for text generation.
updated: 2025-07-19
---

# GPU Backend


Fluxibri can use different backends for the large worker. Our hummingbird sticks to the **onnx** backend when `FLUXIBRI_BACKEND` is unset. Set `FLUXIBRI_BACKEND=llama-server` to rely on a GPU endpoint, or choose `llama.cpp`, `vllm` or `tensorrt` for other engines.


> **Note**: Follow the [Quickstart section](../../README.md#quickstart) to build the complete stack first. Then see [GPU Backend Options](GPU_Backend_Options.md) for detailed setup instructions.

## Requirements

- CUDA-capable GPU and matching drivers
- `libcuda` development headers
- A running vLLM or TensorRT‑LLM server reachable via `VLLM_ENDPOINT` (defaults to `http://localhost:8000`)
 - A running `llama-server` reachable via `LLAMA_SERVER_ENDPOINT` when using that backend


See [../guides/Environment.md](../guides/Environment.md) for all related variables.
