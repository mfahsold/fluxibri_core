---
title: GPU Backends
summary: Feasibility analysis of vLLM and TensorRT-LLM as worker backends.
updated: 2025-07-21
---

# GPU Backends: vLLM and TensorRT-LLM

This concept explores whether more capable GPU runtimes could supplement or replace the current `go-llama.cpp` workers.

See [GPU_Backend.md](GPU_Backend.md) for the basic usage and refer to
[../guides/Quickstart.md](../guides/Quickstart.md) for the build and run workflow.

## vLLM

- Python based server with an OpenAI compatible API.
- Supports INT4/INT8 quantisation via AWQ, GPTQ and AutoRound.
- Requires CUDA 11.8+ and enough GPU memory.
- Can be launched locally using:
  ```bash
  python -m vllm.entrypoints.openai.api_server \
    --model <repo_id> --quantization awq
  ```

Integration ideas:
1. Run vLLM as a separate service and send prompts via HTTP.
2. Keep the Redis job queue and translate jobs into API requests.
3. Configure model path and port via `VLLM_MODEL` and `VLLM_PORT`.

The setup is straightforward but adds Python as a runtime dependency and needs regular security updates.

## TensorRT‑LLM

- NVIDIA optimised runtime with C++ and Python APIs.
- Converts models to TensorRT engines before serving.
- Offers INT8 and FP8 precision for maximum throughput.
- Example server:
  ```bash
  trtllm-build --model <repo_id> --precision int8
  trtllm-server --engine model.engine
  ```

Integration steps:
1. Provide a build script that generates the engine file.
2. Extend `worker_big` to dispatch prompts to the gRPC server.
3. Bundle common kernels in a Docker image to hide complexity.

Build times and GPU compatibility are the main hurdles. Some model weights may have restrictive licenses.

## Recommendation

A vLLM prototype is easier to start and works with most Hugging Face models. TensorRT‑LLM promises higher throughput but requires extra tooling. Both options can coexist with the existing `go-llama.cpp` backend until benchmarks show clear benefits.
