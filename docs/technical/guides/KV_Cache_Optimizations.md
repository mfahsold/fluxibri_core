---
title: KV Cache Optimizations
summary: Keeping the llama model in memory for smoother jobs.
updated: 2026-10-07
---

*A hummingbird settles, conserving each flutter.*

When `ENABLE_KV_CACHE=1` the simple worker loads the model once and processes
prompts sequentially from Redis. This lets llama.cpp reuse its KV cache between
jobs instead of reallocating for every request.

## Example memory usage

A 7B model needs roughly **4 GB** for the first prompt. Without caching each job
spikes a second copy of the KV state so two requests peak around **8 GB**. With
caching enabled the worker stays near **4 GB** as each job reuses the same
context.

## Takeaway

Enable the flag when a worker serves multiple prompts to cut memory overhead and
keep the hummingbird swift.
