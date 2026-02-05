---
title: "Distributed 32B tuning notes"
summary: "Tracking distributed shard tuning iterations and results"
updated: 2026-02-05
---

## Goal

Increase tokens/sec for distributed 32B (ROCm-only shard) and identify bottlenecks.

## Baseline (before this doc)

- RPC service: `llama-box-workers-fast-rocm`
- Workers: ROCm only (192.168.1.179)
- Params: ctx 8192, batch 4096, ubatch 512
- Result: ~4.84 tok/s prompt, ~2.01 tok/s generation
- Bottleneck: per-token eval on ROCm shard (~497 ms/token)

## Experiments

### 1) Reduce ctx-size to 4096

- Change: `--ctx-size 8192 -> 4096`
- Hypothesis: lower KV/cache overhead improves per-token latency
- Result: ~4.99 tok/s prompt, ~1.97 tok/s generation (slightly better prompt, slight dip on generation)

### 1b) Reduce ctx-size to 2048

- Change: `--ctx-size 4096 -> 2048`
- Hypothesis: further lower KV/cache overhead
- Result: ~4.57 tok/s prompt, ~1.96 tok/s generation (no gain)

### 2) Increase ubatch to 1024

- Change: `--ubatch-size 512 -> 1024`
- Hypothesis: larger microbatch improves GPU utilization
- Result: ~4.57 tok/s prompt, ~1.99 tok/s generation (no improvement over ubatch 512)

### 3) Reduce ubatch to 256 (ctx 4096)

- Change: `--ubatch-size 512 -> 256` (ctx 4096)
- Hypothesis: smaller microbatch reduces latency per token
- Result: ~4.57 tok/s prompt, ~1.99 tok/s generation (no improvement)

### 4) Reduce threads to 4

- Change: `--threads 8 -> 4`
- Hypothesis: reduce CPU contention/overhead on coordinator
- Result: ~7.03 tok/s prompt, ~3.95 tok/s generation (significant improvement)

### 5) Increase threads to 16

- Change: `--threads 4 -> 16`
- Hypothesis: more CPU parallelism improves throughput
- Result: ~5.31 tok/s prompt, ~2.26 tok/s generation (better than 8, worse than 4)

## Notes

- Network is not saturated; bottleneck is compute on the ROCm shard.
- Slow/heterogeneous workers removed from shard list.
- Current best settings kept: ctx 8192, batch 4096, ubatch 512, threads 4, full offload, FA on, Q8_0 cache.

### 7) Q8_0 KV Cache + 8k Context

- Change: `-ctk q8_0 -ctv q8_0` (Quantized KV cache), `--ctx-size 8192` (Restored full context)
- Previous State: `f16` cache, `4096` context.
- Hypothesis: Q8_0 cache reduces VRAM footprint, allowing 8k context without OOM, and potentially improving speed due to lower memory bandwidth (though RX 7900 XTX has high BW).
- Result: **~187.18 tok/s prompt, ~24.24 tok/s generation**
- Analysis:
  - **Prompt Speed**: Increased slightly (172 -> 187). Reduced bandwidth pressure helps batch processing.
  - **Generation Speed**: Maintained (~24.4 -> 24.2). Negligible difference, which is excellent.
  - **Context**: Successfully doubled to 8192 without performance penalty.
- Conclusion: **Win**. We keep Q8_0 cache and 8k context.

## Best Configuration (Proposed Final)

- `--threads 4`
- `--n-gpu-layers 99` (Full offload)
- `--ctx-size 8192`
- `-ctk q8_0 -ctv q8_0`
- `-fa on` (Flash Attention)
- `--batch-size 4096`
- `--ubatch-size 512`

## External references

- llama.cpp discussion #6328: batch-size is application-level max tokens per iteration; ubatch-size is physical batch size. Larger values mainly help prompt processing; gains for generation are often minimal.
