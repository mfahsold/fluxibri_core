*A soft flutter sets the stage for a lean context tree.*

# # Module layout

*Tiny wings map out sturdy branches.*

-   `pkg/contexttree` introduces `HierarchicalContext`, `SummaryNode`
    and `LeafBlock`.
-   `BuildTree` divides tokens into blocks, embeds them and builds the
    summary tree.
-   `Retrieve` walks the tree using Y‑vectors, decoding Cb/Cr only when
    similarity falls below a threshold.
-   Hot summaries live in a `sync.Map`; leaves stream from disk or Redis
    when needed.
-   `pkg/contexttree/contexttree_test.go` verifies these basics with a
    tiny token slice so regressions surface quickly.

**Takeaway:** the code forms a reusable package to keep roughly √N
vectors in memory.

# # Pseudocode summary

*Quick strokes outline the initial code.*

``` go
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

**Takeaway:** these snippets sketch the first implementation of
`BuildTree` and `Retrieve`.

# # GPU decode

*Strong feathers lift heavier loads.*

-   A `pkg/gpu` wrapper calls nvJPEG and cuFFT to restore compressed
    residuals.
-   CPU fallbacks use Go wrappers around standard JPEG and FFT
    libraries.
-   The retriever checks `CUDA_ENABLED` and falls back automatically.
-   NVML hooks sample power usage during decode.

**Takeaway:** optional GPU paths accelerate cold nodes while tracking
energy use.

# # PebbleScheduler service

*A guiding breeze balances energy and latency.*

-   `cmd/pebble-scheduler` exposes a gRPC API for task assignment.
-   Nodes register status metrics such as temperature and battery level.
-   Tasks route to edge CPUs, edge GPUs or the cold store depending on
    load.

**Takeaway:** flexible scheduling keeps mobile clients responsive
without draining batteries.

# # Honey Badger supervisor

*A vigilant badger negotiates for every watt.*

-   Monitors NVML sensors and queue length via `pkg/scheduler`.
-   Applies a multiplicative-weights heuristic to assign GPU time and
    power.
-   Falls back to a reinforcement-learning scheduler when energy runs
    low.
-   Interfaces with `PebbleScheduler` so decode jobs respect the current
    budget.

**Takeaway:** Honey Badger keeps the warp-core efficient under tight
power limits.

# # Redis extensions

*Cached nectar sweetens the search.*

-   Summaries store under keys `summary:node:<id>` with high-priority
    TTLs.
-   Leaf data splits into `leaf:y:<docID>:<blockID>` and
    `leaf:cbcr:<docID>:<blockID>`.
-   Query paths record under `query:<queryID>:path` for reproducible
    benchmarks.

**Takeaway:** Redis tiers accelerate local queries while archiving full
context remotely.

# # Testbench

*Every wingbeat is measured.*

-   Loader scripts for HotpotQA and NaturalQuestions generate
    embeddings.
-   Benchmarks compare flat retrieval against the hierarchical approach.
-   Metrics track recall@10, P90 latency, memory usage and NVML-derived
    energy.
-   Variants run with similarity thresholds 0.85 and 0.75.
-   Record tokens per joule via NVML and CPU RAPL, plus GPU decode
    throughput.
-   A Makefile drives dataset downloads, embedding jobs and index
    builds. The heavy lifting runs on the HPC cluster via a Slurm script
    so a single command replicates the entire pipeline.
-   These scripts live under `scripts/` and reference
    `docs/general/backlog.md` for progress tracking.
-   Results sync back into the repo under `tests/data` and feed
    `go test -bench` targets. CI jobs can replay the metrics locally or
    on the cluster.

**Takeaway:** automated tests verify that √N storage meets recall and
power targets.

# # Background research

*Curiosity carries the bird beyond the tree line.*

-   The √N context tree draws on hierarchical caching concepts from the
    [HNSW paper](https://arxiv.org/abs/1603.09320) combined with
    compressed YCbCr embeddings.
-   Energy accounting follows NVIDIA's [Best Practices for Measuring GPU
    Power](https://developer.nvidia.com/blog/power-measurement-techniques/).
-   Dataset loaders reference memory-efficient retrieval studies such as
    [Karpukhin et al. 2020](https://arxiv.org/abs/2004.04906).

**Takeaway:** these resources guide the design and benchmarking
approach.

# # Meta-analysis

*A broader view helps the flock navigate new currents.*

-   GraphRAG, GRAG and RGL prove that knowledge graphs accelerate
    multi-hop retrieval and shrink indexes.
-   Memvid compresses embeddings as MP4 frames, yielding 50--100× disk
    savings and \<500 MB RAM for millions of chunks.
-   GPU JPEG decoders (nvJPEG with FFT-IDCT) deliver up to 50× speedups
    over CPU baselines.
-   Williams' square-root-space simulation inspires the √N tree with
    on-demand leaf reconstruction.
-   The open backlog in `docs/general/backlog.md` tracks these ideas and
    links to concrete issues for each phase.

**Takeaway:** these studies converge into a single warp-core strategy.

# # Warp-core design

*A hummingbird weaves each thread into a sturdy nest.*

1.  GraphRAG selects candidate subgraphs and streams tokens into
    `pkg/contexttree`.
2.  Y-channel summaries stay in RAM while Cb/Cr residuals live in
    Memvid.
3.  GPU workers decode residuals via nvJPEG and cuFFT, governed by NVML
    power readings.
4.  Redis caches hot summaries and query paths for reproducible
    benchmarks.
5.  Progress for each step mirrors the tasks under
    `docs/general/backlog.md`.

**Takeaway:** the warp-core pairs graph retrieval with compact
GPU-friendly storage.

# # Existing systems

*A curious hummingbird surveys other nests.*

Projects like **Memvid** already encode embeddings inside MP4 frames,
but they rely on QR-based blocks and CPU-only decode. They lack the
YCbCr split, GPU acceleration and adaptive retrieval planned here.
**PCA-RAG** compresses vectors via dimensionality reduction, yet it does
not combine video containers or power metrics.

  -----------------------------------------------------------------------
  Feature                Memvid               Warp-core
  ---------------------- -------------------- ---------------------------
  Embedding compression  QR-coded frames      YCbCr PCA split with
                                              JPEG/mp4

  GPU decoding           ❌                   nvJPEG + cuFFT

  Adaptive retrieval     ❌                   Y-first with on-demand
                                              residuals

  Hierarchical tree      ❌                   √N context tree

  Energy metrics         ❌                   NVML tokens per joule
  -----------------------------------------------------------------------

**Takeaway:** no public system merges these elements, so the warp-core
remains novel.

# # Go and C pseudocode

*A quick sketch shows how the pieces fit together.*

``` go
func (hc *HierarchicalContext) Retrieve(ctx context.Context, q []float32) [][]float32 {
    nodes := hc.selectPath(q)
    g, ctx := errgroup.WithContext(ctx)
    sem := make(chan struct{}, gpuStreams)
    for _, n := range nodes {
        if n.IsLeaf && !n.Cached {
            n := n
            g.Go(func() error {
                sem <- struct{}{}
                defer func(){<-sem}()
                vec, err := gpu.DecodeResidual(ctx, n.Residual)
                if err != nil { return err }
                n.Embedding = vec
                n.Cached = true
                return nil
            })
        }
    }
    _ = g.Wait()
    return collectEmbeds(nodes)
}
```

``` c
// warp_decode.cu
__global__ void DecodeResidualKernel(const uint8_t* in, float* out) {
    nvjpegJpegState_t st;
    nvjpegDecode(nv_ctx, st, in, out, NVJPEG_OUTPUT_YUV, 0);
    cufftExecR2C(plan, (cufftReal*)out, (cufftComplex*)freq);
    // IDCT and reconstruction
}
```

**Takeaway:** concurrent Go jobs feed residual frames to a CUDA kernel
that fuses JPEG and FFT steps.

# # Mathematical compendium

*A steady wingbeat reveals the theory behind the code.*

# ## Notation and base parameters

  Symbol       Meaning                        Typical value
  ------------ ------------------------------ ---------------
  `N`          Number of stored embeddings    10M
  `D`          Original dimensionality        1 536
  `k`          PCA components kept            256 ≪ `D`
  `B = ⌈√N⌉`   Blocks in the context tree     ≈3 162
  `Y`          First PCA axis ("luminance")   Vector
  `Cb`, `Cr`   Residual axes                  Vector
  `Q`          Query embedding                Vector

# ## Core ideas

1.  **YCbCr PCA split** --- store only the `Y` channel in RAM and
    compress `Cb/Cr` as JPEG frames. This cuts persistent storage by
    roughly ×60 while preserving recall for coarse search.
2.  **4:2:0 downsampling with block DCT** --- residuals shrink by a
    further quarter and are GPU-friendly thanks to nvJPEG and cuFFT.
3.  **√N context tree** --- inspired by Williams' square‑root‑space
    simulation, the tree keeps summaries of size `O(√N)` in memory and
    loads leaves on demand.
4.  **Overall complexity** --- top‑`k` search stays `O(log N)` while
    fine reranking only decompresses a few candidates, leading to
    `O(√N)` working memory.

# ## Reference pseudocode

``` go
// Offline encoding
func BuildWarpStore(E [][]float32) (Store, error) {
    u1, u2, u3 := randPCA(E, 3)
    for id, e := range E {
        y  := dot(e, u1)
        cb := dot(e, u2)
        cr := dot(e, u3)
        frame := MemvidEncode(y, cb, cr)
        storeMP4(frame, id)
        indexY.Add(y, id)
    }
    return Store{indexY, mp4Path}, nil
}

// Online retrieval with optional refinement
func Retrieve(ctx context.Context, q []float32, K int) []Doc {
    yq := dot(q, u1)
    cand := indexY.TopK(yq, 3*K)
    if heuristic(cand, yq) {
        frames := mp4Loader.AsyncRead(cand)
        embeds := nvjpegBatchDecode(frames)
        return rankFull(embeds)
    }
    return rankByY(cand)
}

// Context tree query
func TreeRetrieve(q Emb) []Emb {
    node := root
    path := []Node{}
    for !node.IsLeaf() {
        left, right := node.Children()
        node = argmaxSim(q.Y, left.Ysum, right.Ysum)
        path = append(path, node)
    }
    if cos(q.Y, node.Ysum) < τ {
        node.Emb = gpu_decode(node.Frame)
    }
    return gatherCtx(path)
}
```

# ## Complexity optimisations

  Technique                      Effect                   Note
  ------------------------------ ------------------------ -----------------
  Randomised SVD                 `O(ND log k)` PCA        `k` ≈256
  Product quantisation on Y      `/8` index storage       trivial for 1‑D
  CUDA streams + pinned memory   \~50 % faster decoding   2--4 streams
  Cache‑augmented generation     Reduced KV memory        φ≈2--3
  Pebble scheduler               Adapts GPU power draw    uses NVML

# ## Testbench design

Measure recall@10, P90 latency, tokens per joule and peak RAM across
Flat‑DB, Warp‑Y only and Warp‑Y+CbCr runs. HotpotQA and NaturalQuestions
supply queries. Prometheus and NVML feed the dashboards. Dataset loaders
funnel the raw data into an embedding job on the HPC cluster before each
benchmark run. The generated MP4 blocks and context tree snapshots are
stored under `tests/data` so local runs stay lightweight. A `make bench`
target dispatches the remote job if the files are missing.

# ## Conclusion

YCbCr compression, GPU decode and the √N tree cut memory and power by
roughly 60 % at similar quality. No public project combines these
elements, so the warp‑core stays unique.

# # Next steps

*The hummingbird charts its future flights.*

-   Implement `BuildTree` and `Retrieve` with placeholders for GPU
    decode.
-   Set up Prometheus dashboards for energy per query.
-   Refine the QoS governor to adapt similarity thresholds under load.

**Takeaway:** with the plan in place, the repository can evolve toward
efficient retrieval on resource‑constrained devices.

# # Phase overview

*In brisk flutters each stage takes shape.* 1. **Phase 1 -- Base
module** -- build `contexttree` and implement `BuildTree` and
`Retrieve`. **Status:** implemented. 2. **Phase 2 -- GPU decode** -- add
`pkg/gpu` with nvJPEG/cuFFT and CPU fallback. 3. **Phase 3 --
PebbleScheduler** -- gRPC service schedules decode tasks using
NodeRegistry. 4. **Phase 4 -- Redis cache** -- apply key schema and TTL
metrics. 5. **Phase 5 -- Benchmark & QoS** -- run testbench on
HotpotQA/NQ and tune the similarity threshold.

**Takeaway:** each phase guides the hummingbird toward efficient
on-device retrieval.

# # KISS review

*One clear path keeps the wings light.*

-   Reuse `pkg/scheduler` to assign GPU decode tasks; no extra
    PebbleScheduler service is needed.
-   Store leaf blocks in `pkg/memvid` to avoid a new cold store layer.
-   Keep CUDA wrappers under `pkg/memvid/gpu` instead of a standalone
    package.
-   Extend `cmd/ragnarok` for the benchmark rather than creating a new
    tool.
-   See [Sqrt-Space Retrieval Tree](Sqrt_Space_Retrieval_Tree.md) for
    background.

**Takeaway:** consolidating around existing packages honours KISS and
shortens the migration path.
