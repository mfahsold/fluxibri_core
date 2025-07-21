---
title: HierarchicalContext Implementation Plan
summary: Concrete steps for the √N retrieval tree module
updated: 2028-07-22
---
*A soft flutter sets the stage for a lean context tree.*

## Module layout

*Tiny wings map out sturdy branches.*

- `pkg/contexttree` introduces `HierarchicalContext`, `SummaryNode` and `LeafBlock`.
- `BuildTree` divides tokens into blocks, embeds them and builds the summary tree.
- `Retrieve` walks the tree using Y‑vectors, decoding Cb/Cr only when similarity falls below a threshold.
- Hot summaries live in a `sync.Map`; leaves stream from disk or Redis when needed.

**Takeaway:** the code forms a reusable package to keep roughly √N vectors in memory.

## Pseudocode summary

*Quick strokes outline the initial code.*

```go
type SummaryNode struct {
    ID       int
    Parent   *SummaryNode
    Children []*SummaryNode
    Summary  []float32
    Cached   bool
}

type LeafBlock struct {
    Tokens   []Token
    Y        []float32
    Residual []byte
}

type HierarchicalContext struct {
    Root   *SummaryNode
    Leaves []*LeafBlock
}

func BuildTree(tokens []Token) *HierarchicalContext {
    blocks := chunk(tokens, BlockSize)
    leaves := make([]*LeafBlock, len(blocks))
    for i, t := range blocks {
        y, res := embedAndCompress(t)
        leaves[i] = &LeafBlock{Tokens: t, Y: y, Residual: res}
    }
    root := summarise(leaves)
    return &HierarchicalContext{Root: root, Leaves: leaves}
}

func (hc *HierarchicalContext) Retrieve(q []float32) [][]float32 {
    node := hc.Root
    path := []*SummaryNode{node}
    for !node.IsLeaf() {
        sim := cosine(node.Summary, q)
        if sim < MinSimilarity {
            node = hc.loadChild(node, q)
            path = append(path, node)
        } else {
            break
        }
    }
    return hc.decodePath(path)
}
```

**Takeaway:** these snippets sketch the first implementation of `BuildTree` and `Retrieve`.

## GPU decode

*Strong feathers lift heavier loads.*

- A `pkg/gpu` wrapper calls nvJPEG and cuFFT to restore compressed residuals.
- CPU fallbacks use Go wrappers around standard JPEG and FFT libraries.
- The retriever checks `CUDA_ENABLED` and falls back automatically.
- NVML hooks sample power usage during decode.

**Takeaway:** optional GPU paths accelerate cold nodes while tracking energy use.

## PebbleScheduler service

*A guiding breeze balances energy and latency.*

- `cmd/pebble-scheduler` exposes a gRPC API for task assignment.
- Nodes register status metrics such as temperature and battery level.
- Tasks route to edge CPUs, edge GPUs or the cold store depending on load.

**Takeaway:** flexible scheduling keeps mobile clients responsive without draining batteries.

## Redis extensions

*Cached nectar sweetens the search.*

- Summaries store under keys `summary:node:<id>` with high-priority TTLs.
- Leaf data splits into `leaf:y:<docID>:<blockID>` and `leaf:cbcr:<docID>:<blockID>`.
- Query paths record under `query:<queryID>:path` for reproducible benchmarks.

**Takeaway:** Redis tiers accelerate local queries while archiving full context remotely.

## Testbench

*Every wingbeat is measured.*

- Loader scripts for HotpotQA and NaturalQuestions generate embeddings.
- Benchmarks compare flat retrieval against the hierarchical approach.
- Metrics track recall@10, P90 latency, memory usage and NVML-derived energy.

**Takeaway:** automated tests verify that √N storage meets recall and power targets.

## Background research

*Curiosity carries the bird beyond the tree line.*

- The √N context tree draws on hierarchical caching concepts from the
  [HNSW paper](https://arxiv.org/abs/1603.09320) combined with compressed YCbCr
  embeddings.
- Energy accounting follows NVIDIA's
  [Best Practices for Measuring GPU Power](https://developer.nvidia.com/blog/power-measurement-techniques/).
- Dataset loaders reference memory-efficient retrieval studies such as
  [Karpukhin et al. 2020](https://arxiv.org/abs/2004.04906).

**Takeaway:** these resources guide the design and benchmarking approach.

## Next steps

*The hummingbird charts its future flights.*

- Implement `BuildTree` and `Retrieve` with placeholders for GPU decode.
- Set up Prometheus dashboards for energy per query.
- Refine the QoS governor to adapt similarity thresholds under load.

**Takeaway:** with the plan in place, the repository can evolve toward efficient retrieval on resource‑constrained devices.

## Phase overview
*In brisk flutters each stage takes shape.*
1. **Phase 1 – Base module** – build `contexttree` and implement `BuildTree` and `Retrieve`.
2. **Phase 2 – GPU decode** – add `pkg/gpu` with nvJPEG/cuFFT and CPU fallback.
3. **Phase 3 – PebbleScheduler** – gRPC service schedules decode tasks using NodeRegistry.
4. **Phase 4 – Redis cache** – apply key schema and TTL metrics.
5. **Phase 5 – Benchmark & QoS** – run testbench on HotpotQA/NQ and tune the similarity threshold.

**Takeaway:** each phase guides the hummingbird toward efficient on-device retrieval.

## KISS review
*One clear path keeps the wings light.*

- Reuse `pkg/scheduler` to assign GPU decode tasks; no extra PebbleScheduler service is needed.
- Store leaf blocks in `pkg/memvid` to avoid a new cold store layer.
- Keep CUDA wrappers under `pkg/memvid/gpu` instead of a standalone package.
- Extend `cmd/ragnarok` for the benchmark rather than creating a new tool.
- See [Sqrt-Space Retrieval Tree](Sqrt_Space_Retrieval_Tree.md) for background.

**Takeaway:** consolidating around existing packages honours KISS and shortens the migration path.
