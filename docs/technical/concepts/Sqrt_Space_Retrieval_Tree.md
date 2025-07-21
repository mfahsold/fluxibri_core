---
title: "Sqrt-Space Retrieval Tree"
summary: Applying √N checkpoints to shrink the runtime's memory footprint
updated: 2027-11-05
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

## Takeaway
By mirroring the checkpoint trick, Fluxibri can host millions of embeddings while keeping roughly √N vectors hot. The trade-off is a few extra GPU FFT calls, which remain within mobile power budgets.
