---
title: Hierarchical Context Cache
summary: Tree-based chunks reduce RAM usage while recomputing cold blocks on demand.
updated: 2027-07-22
---

*A soft flutter sorts our prompts into a nimble tree.*

The paper "Simulating Time With Square-Root Space" shows that Turing machines can trade time for memory by evaluating a binary tree of partial results. Fluxibri does not emulate Turing machines, yet its retriever can borrow this idea.

## Problem cause

Keeping every embedding in RAM scales linearly with the number of tokens. Large prompts soon exhaust memory on small devices.

## Secure workaround

Split each prompt into \(B = \lceil \sqrt{N} \rceil\) blocks. Build a balanced tree where parents store condensed summaries. When a query arrives, load only the path from the root to the relevant leaves. Missing nodes are recomputed on the fly.

```go
// pseudocode
func (h *HierarchicalContext) retrieve(q Query) []Vector {
    path := selectBlocks(q, h.tree)
    var out []Vector
    for _, n := range path {
        if !n.cached {
            n.embedding = embed(n.tokens)
            n.cached = true
        }
        out = append(out, n.embedding)
    }
    return out
}
```

This approach keeps roughly \(2 \sqrt{N}\) vectors in memory while still serving useful context.

## Takeaway

A hierarchical context cache lets our hummingbird recall long prompts without loading every token at once.
