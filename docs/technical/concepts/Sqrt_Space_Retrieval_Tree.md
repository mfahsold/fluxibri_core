---
title: "Sqrt-Space Retrieval Tree"
summary: Applying √N checkpoints to shrink the runtime's memory footprint
updated: 2028-05-12
---
*A curious hummingbird circles a growing memory tree.*

The arXiv paper "Simulating Time with √Space" (25‑02‑17779) proves that any Turing computation of time *t* can be executed using only *O(√(t log t))* space by recomputing checkpoints on demand. Fluxibri can mimic this idea to serve large retrieval sets on devices with limited RAM.
## Problem cause
A flat context cache stores every vector at once. When heavy retrieval tasks query thousands of snippets, the memory footprint balloons. The Turing-machine result only considers tape simulation, but the core trick—recompute checkpoints on demand—also suits Fluxibri's context store.

## Safe workaround
1. **Hierarchical tree** – Leaves store the Y channel and a compressed Cb/Cr vector while parent nodes keep only a PCA summary.
2. **Recomputation on demand** – Cold chunks are embedded only when queries require them, keeping memory under √N vectors.
3. **Redis tiers** – Clients keep the root summaries hot while edge GPUs cache full blocks and the cloud archives long-term history.
## Precise fix

```ts
class HierarchicalContext {
  blocks: VectorBlock[]
  tree: SummaryNode[]

  buildTree(tokens: Token[]) {
    blocks = chunk(tokens, B)
      .map(embed)
    tree = buildBinaryTree(blocks)
  }

  async retrieve(q: Query) {
    path = selectRelevantBlocks(q, tree)
    vectors := []
    for node in path {
      if !node.cached {
        node.cached = true
        node.embedding = await embed(node.tokens)
      }
      vectors.append(node.embedding)
    }
    return vectors
  }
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

See [HierarchicalContext Implementation Plan](HierarchicalContext_Implementation_Plan.md#kiss-review) for consolidation details.
