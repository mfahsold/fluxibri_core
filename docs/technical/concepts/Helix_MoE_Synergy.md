---
title: Helix MoE Synergy
summary: How sliced experts share GPUs for feed-forward layers
updated: 2026-12-17
---

*A nimble hum weaves experts into one swirling helix.*

Helix splits decoding so GPUs keep only the key-value (KV) slice they need during attention. Once a slice is processed, the same devices reshape into a wider grid for the feed-forward phase. Our Mixture-of-Experts plan piggybacks on this trick: each expert loads only its portion of the KV cache, then reuses the GPU group for dense layers. More experts fit on a node without extra memory.

See [Helix GPU Scheduling](Helix_Scheduling.md) for the step-by-step blueprint and the **MoE synergy** note in [Future Ideas](../../FutureIdeas.md).

## Pseudocode

```go
func decodeExpert(tokens []Token, grid tensor.Grid) {
    scatterCache(tokens)
    for i, t := range tokens {
        flashAttention(i, t)
        if i > 0 { sendSlice(i-1) }
    }
    reshapeForFFN()
    runFeedForward()
}
```

## Takeaway

By loading only the KV slice and reusing the same GPUs for feed-forward work, Helix lets a MoE model host dozens of experts per node while keeping memory requirements in check.
