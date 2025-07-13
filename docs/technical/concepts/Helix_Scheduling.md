---
title: Helix GPU Scheduling
summary: Step-by-step blueprint for NVIDIA's Helix approach
updated: 2026-12-13
---

*A swirling helix guides our hummingbird between memory and compute.*

Helix splits decoding into two tightly coupled phases. During attention, each GPU keeps only the KV slice for its sequence range. Once a token's attention math completes, that slice is shipped to the next rank while the GPU already crunches the following token. After the last slice swaps, the same devices immediately reshape into a wider grid for feed-forward layers.

## Scheduling outline

1. **Scatter KV cache** so each GPU holds one fragment.
2. **Run FlashAttention** on the local slice.
3. **Hop-B overlap** ships the processed fragment while the GPU starts the next token.
4. **Reshape for feed-forward** by widening the tensor grid after attention finishes.
5. **Shard FC weights** across the new grid and execute the dense layers.

## Pseudocode

```go
func helixDecode(seq []Token, grid tensor.Grid) {
    scatterKV(seq, grid)
    for i, t := range seq {
        grid.Attend(i, t)
        if i > 0 {
            grid.SendSlice(i - 1)
        }
    }
    grid.ReshapeFFN()
    grid.RunFFN()
}
```

## Takeaway

### Heterogeneous fleet
*A nimble hum picks the right flower.*

CPU-only nodes skip Helix and run lightweight models via oneDNN. GPU nodes follow the Helix schedule. The orchestrator routes each prompt to the best node based on model size and energy mode.


By overlapping communication with computation and reusing the same GPUs for feed-forward work, a Helix-enabled node can host dozens more long-context sessions without extra hardware.

## Research snippet
The July 2025 article on Helix notes:

> LLMs choke when they must read millions of past tokens and also pull huge feed-forward weights fast. Helix splits those two jobs across the same GPUs in back-to-back steps so **tokens pop out up to 1.5× faster and 32× more users fit in one box**【docs/external_snippets/helix_parallelism_snippet.txt†L9-L19】.

These gains come from HOP-B overlapping and reshaping GPUs for the feed-forward grid【docs/external_snippets/helix_parallelism_snippet.txt†L31-L35】.
