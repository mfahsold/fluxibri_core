---
title: GPU Backend
summary: Overview of the optional GPU backends for text generation.
updated: 2025-07-19
---

# GPU Backend


Fluxibri can use different backends for the large worker. By default `worker_big` relies on **llama.cpp**. Set `FLUXIBRI_BACKEND=vllm` or `llama-server` to delegate generation to a running server.

*A hummingbird flits between blossoms as our worker picks the best GPU runtime.*



> **Note**: Follow the [Quickstart guide](../guides/Quickstart.md) to build the complete stack first. Then see [GPU Backend Options](GPU_Backend_Options.md) for detailed setup instructions.

## Requirements

- CUDA-capable GPU and matching drivers
- `libcuda` development headers
- A running vLLM or TensorRT‑LLM server reachable via `VLLM_ENDPOINT` (defaults to `http://localhost:8000`)
- A running llama-server reachable via `LLAMA_SERVER_ENDPOINT` (defaults to `http://localhost:8080`)


See [../guides/Environment.md](../guides/Environment.md) for all related variables.
