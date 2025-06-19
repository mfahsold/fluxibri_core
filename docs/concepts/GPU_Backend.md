---
title: GPU Backend
summary: Overview of the optional GPU backends for text generation.
updated: 2025-07-19
---

# GPU Backend

*A hummingbird flits between blossoms as our worker picks the best GPU runtime.*

Fluxibri can use different backends for the large worker. By default `worker_big` relies on **llama.cpp**. Set `FLUXIBRI_BACKEND=vllm` to switch to a running vLLM or TensorRT‑LLM server. Use `FLUXIBRI_BACKEND=llama-server` when pointing to a compatible llama.cpp server. Define `LLAMASERVER_ENDPOINT` so the worker can reach the server; the endpoint follows the OpenAI API semantics.

> **Note**: Follow the [Quickstart guide](../guides/Quickstart.md) to build the complete stack first. Then see [GPU Backend Options](GPU_Backend_Options.md) for detailed setup instructions.

## Requirements

- CUDA-capable GPU and matching drivers
- `libcuda` development headers
- A running vLLM or TensorRT‑LLM server reachable via `VLLM_ENDPOINT` (defaults to `http://localhost:8000`)
- Optionally a llama.cpp server reachable via `LLAMASERVER_ENDPOINT`

See [../guides/Environment.md](../guides/Environment.md) for all related variables.
