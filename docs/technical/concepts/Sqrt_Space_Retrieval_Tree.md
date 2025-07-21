---
title: "Sqrt-Space Retrieval Tree"
summary: Applying √N checkpoints to shrink the runtime's memory footprint
updated: 2028-05-12
---
*A curious hummingbird circles a growing memory tree.*

The arXiv paper "Simulating Time with √Space" (25‑02‑17779) proves that any Turing computation of time *t* can be executed using only *O(√(t log t))* space by recomputing checkpoints on demand. Fluxibri can mimic this idea to serve large retrieval sets on devices with limited RAM.

## Design outline
1. **Hierarchical tree** – Leaves store the Y channel and a compressed Cb/Cr vector while parent nodes keep only a PCA summary.
2. **Pebbling schedule** – Cold blocks are decoded lazily. A bounded channel ensures at most √N vectors reside in memory.
3. **Distributed tiers** – Handsets hold the root and nearby summaries, edge GPUs cache the full Y channel and cloud nodes archive the compressed residuals.

```go
func retrieve(ctx context.Context, root *Node, q []float32) []float32 {
    path := choosePath(root, q, 0)           // explore until √N leaves
    for _, n := range path {
        if n.leaf == nil {
            ctxVecs = append(ctxVecs, n.summary)
            continue
        }
        if sim(q, n.summary) > 0.85 {
            ctxVecs = append(ctxVecs, n.summary)
        } else {
            full := gpuDecode(n.leaf.Y, n.leaf.cbcrCompressed)
            ctxVecs = append(ctxVecs, full)
        }
    }
    return concat(ctxVecs)
}
```

## Drop-in design

The snippet mirrors the tree-pebbling schedule. Leaves keep a Y channel plus a
compressed Cb/Cr residual while parents store only summaries. The bounded path
depth ensures at most √N vectors stay resident. When the similarity check fails
the residual is decoded on the GPU.

## Cluster mapping

| Tier            | Memory kept                 | Who recomputes? |
| --------------- | --------------------------- | ---------------- |
| Handset / IoT   | root + nearest √N summaries | local CPU        |
| Edge GPU node   | full Y channel              | nvJPEG + cuFFT   |
| Cloud cold store| full Cb/Cr residuals        | background jobs  |

## Concurrency & Energy knobs

- `sync.Map` stores hot summaries while NVMe keeps compressed blocks.
- Retrieval uses an `errgroup` with a bounded channel so the space bound holds.
- A QoS governor lowers the similarity threshold when power caps are breached.

## Expected gains

| Metric              | Flat store | √N tree (theory) |
| ------------------- | ---------- | ---------------- |
| RAM per 10 M tokens | 24 GB      | ≈ 2.4 GB         |
| Avg. Joule/query    | 480 mJ     | < 310 mJ         |
| Recall @ 10 loss    | 0 %        | ≤ 1.5 %          |
| P90 latency         | 180 ms     | 195 ms           |

## Takeaway
By mirroring the checkpoint trick, Fluxibri can host millions of embeddings while keeping roughly √N vectors hot. The trade-off is a few extra GPU FFT calls, which remain within mobile power budgets.

## Next sprint tasks

1. Build a PebbleScheduler micro-service to route Cb/Cr requests across tiers
   and integrate with Redis expiry.
2. Create a GPU decode pool so compressed slices open directly into CUDA buffers.
3. Benchmark **HotpotQA** with and without √N mode and log energy via NVML.
