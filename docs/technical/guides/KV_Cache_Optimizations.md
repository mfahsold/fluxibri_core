---
title: KV Cache Optimizations
summary: Sliding windows, prompt deduplication and micro-batching keep inference nimble.
updated: 2026-10-26
---

# KV Cache Optimizations

*A gentle hum circles our memory banks, pruning what we no longer need.*

Sliding-window caches discard old tokens so the KV store stays small. Identical prompts return instantly thanks to the worker batcher's in-memory map, and short micro-batches reuse the same worker without reloading its model.

## Sliding-window cache

To cap memory usage per request, keep only the last `N` tokens of key/value pairs:

```go
func updateWindow(kv []KV, new KV, n int) []KV {
    kv = append(kv, new)
    if len(kv) > n {
        kv = kv[len(kv)-n:]
    }
    return kv
}
```

This pattern aligns with ideas from the backlog such as combining sliding windows with grouped-query attention for better storage efficiency.

## Prompt deduplication

The `worker_batcher` checks an in-memory map before generating a response. When two jobs share the same prompt, only the first triggers inference while the rest read the cached answer from Redis. See the `handle` function in `cmd/worker_batcher/main.go`.

## Micro-batching

Jobs land in a Redis queue and are processed one after another by a long-lived worker. Each request reuses the existing model and KV cache, which effectively forms a micro-batch without complex scheduling. The `PROMPT_QUEUE` and `BATCHER_PORT` variables configure this service.

## Further research

Our backlog lists promising research directions: MorphKV, SnapKV, AQUA-KV, RetrievalAttention, sliding-window caches with grouped-query attention and PagedAttention among others. These could be tested in place of or alongside the simple window shown above.

*Takeaway: small windows and caching keep the hummingbird agile even when prompts pile up.*
