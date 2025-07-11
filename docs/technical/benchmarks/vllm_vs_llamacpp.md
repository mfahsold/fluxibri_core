---
title: vLLM vs llama.cpp
summary: Early throughput measurements comparing both backends.
updated: 2025-07-27
---

# vLLM vs llama.cpp

Initial tests on an RTX 4090 show vLLM generating around **60 tokens/s** with Mistral‑7B while the current llama.cpp backend reaches about **35 tokens/s** using the same model.

These measurements assume the stack is running as outlined in the [Quickstart section](../../README.md#quickstart).

The benchmark uses the `worker_big` binary. Set `FLUXIBRI_BACKEND=vllm` to enable the GPU server and `VLLM_ENDPOINT` if it runs on a different host.

Note: See [../concepts/GPU_Backend.md](../concepts/GPU_Backend.md) for details on enabling vLLM.

## Benchmark metrics

Fluttering through each run, capture these numbers to see how fast the backend hums:

- **Tokens per second**: measure sustained throughput over longer prompts.
- **Time to first token**: latency until the model starts emitting output.
- **Peak GPU memory**: track how much VRAM each backend needs. The [Hugging Face GPU guide](https://huggingface.co/docs/transformers/main/en/perf_infer_gpu_one) recommends tuning `max_memory` per device to avoid out-of-memory issues.
- **CPU memory usage**: useful when quantization shifts more work off the GPU.
- **Power draw**: optional, but handy on edge devices where every watt counts.
- **Accuracy**: run the [Ragnarök benchmark](../guides/Ragnarok_Benchmark.md) to verify results don't regress while chasing speed.

