---
title: GPU Benchmark Prototype
summary: Measure an 8-bit model using vLLM on a local GPU.
updated: 2025-07-21
---

# GPU Benchmark Prototype

This short guide shows how to launch an 8‑bit model with vLLM and record the token rate.

For instructions on starting the stack, see the [Quickstart section](../README.md#quickstart) and follow [GPU Backend](../concepts/GPU_Backend.md) to enable vLLM.

## Prerequisites

- CUDA-capable GPU with at least 8 GB memory
- `python3` and `pip`
- Internet access to download the model (or set `HF_TOKEN` if required)

Install vLLM once:

```bash
pip install "vllm[cu118]"
```

## Run the benchmark

Execute the helper script from the repository root:

```bash
bash scripts/run_vllm_benchmark.sh mistralai/Mistral-7B-Instruct-v0.2
```

The script prints the first generated text, model load time and tokens per second. Use this to compare different GPUs or quantisation settings.

Record your results below:

| GPU | Model | TPS |
| --- | --- | --- |
|  |  |  |
