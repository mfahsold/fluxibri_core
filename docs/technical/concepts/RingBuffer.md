---
title: Ring Buffer Utility
summary: Small helper to store recent tokens.
updated: 2026-12-15
---

*A nimble hover in memory.*

The `ringbuffer` package keeps only the last **N** items. When the buffer is full,
new entries overwrite the oldest slot. This avoids unbounded slices when tracking
recent tokens or metrics.

```go
rb := ringbuffer.New[string](5)
rb.Add("alpha")
rb.Add("beta")
// ... up to five items ...
latest := rb.Items()
```

Use this helper whenever a sliding window suffices. It requires no third-party
imports and keeps allocations constant.

The simple worker uses this ring to hold a short history of generated tokens while streaming results. Old entries drop off automatically so memory never grows beyond the configured size. See the [KV Cache Optimizations guide](../guides/KV_Cache_Optimizations.md) for an overview of how workers limit memory.
**Takeaway:** limit history with a simple ring to conserve RAM.
