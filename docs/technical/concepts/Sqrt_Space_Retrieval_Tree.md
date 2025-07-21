---
title: "Sqrt-Space Retrieval Tree"
summary: Applying √N checkpoints to shrink the runtime's memory footprint
updated: 2027-11-05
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

## Takeaway
By mirroring the checkpoint trick, Fluxibri can host millions of embeddings while keeping roughly √N vectors hot. The trade-off is a few extra GPU FFT calls, which remain within mobile power budgets.
