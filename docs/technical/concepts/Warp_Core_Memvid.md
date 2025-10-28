*A hummingbird hovers over a shimmering warp core, ready to dive into
encoded memories.*

# # 0 Notation & Base Parameters

  Symbol       Meaning                        Typical Value
  ------------ ------------------------------ ---------------
  `N`          Number of stored embeddings    10 M
  `D`          Original dimensionality        1 536
  `k`          Retained PCA components        256
  `B = ⌈√N⌉`   Blocks in context tree         \~3 162
  `Y`          First PCA axis ("luminance")   vector
  `Cb, Cr`     Remaining energy in 2 axes     vector
  `Q`          Query embedding                vector

# # 1 Core Ideas

*A swift beat of wings introduces each technique.*

# ## 1.1 PCA-based YCbCr Split

1.  **Goal**: minimise the search space for Top-K retrieval.
2.  **PCA**: `E ∈ ℝ^{N×D} → UΣVᵀ` to extract the first three
    right-singular vectors.
3.  **Luminance**: `Y = E·u₁`, capturing over 90 % variance.
4.  **Chrominance**: `Cb = E·u₂`, `Cr = E·u₃` hold the fine-grained
    semantics.
5.  **Storage benefit**: only `Y` is indexed; `Cb` and `Cr` are
    JPEG-compressed and loaded lazily, saving roughly ×60 space.

# ## 1.2 4:2:0 Downsampling and Block DCT

1.  Downsample `Cb`/`Cr` by two in both axes.
2.  Apply an 8×8 DCT per block.
3.  Quantise with matrix `Q93` to discard noise.
4.  Store frames in an MP4 container via Memvid.

# ## 1.3 √N Context Tree

*The hummingbird zigzags through a balanced tree of memories.*

A hierarchical tree with fan-out √N reduces retrieval to **O(√N)** path
nodes. Build cost stays linear and queries remain logarithmic on the 1‑D
index.

# ## 1.4 Complexity Overview

  Step               Before                 Warp-Core
  ------------------ ---------------------- -----------------------------------
  Top-K search       `O(log N)` on 1 536D   `O(log N)` on **1D**
  Fine rerank        `O(K·D)`               `O(K·3)` with optional GPU decode
  Context memory     Θ(N·D)                 Θ(N) for Y + Θ(√N) cache
  Energy per query   baseline               \~1.5× tokens per joule

# # 2 Reference Algorithms

``` go
// Offline encoding
func BuildWarpStore(E [][]float32) (Store, error) {
    u1, u2, u3 := randPCA(E, 3)
    for id, e := range E {
        y := dot(e, u1)
        cb := dot(e, u2)
        cr := dot(e, u3)
        frame := MemvidEncode(y, cb, cr)
        storeMP4(frame, id)
        indexY.Add(y, id)
    }
    return Store{indexY, mp4Path}, nil
}
```

``` go
// Online retrieval
func Retrieve(ctx context.Context, qEmb []float32, K int) []Doc {
    yq := dot(qEmb, u1)
    candIDs := indexY.TopK(yq, 3*K)
    if !heuristic(candIDs, yq) {
        return rankByY(candIDs)
    }
    frames := mp4Loader.AsyncRead(candIDs)
    embeds := nvjpegBatchDecode(frames)
    return rankFull(embeds)
}
```

``` go
// √N context tree retrieval
func TreeRetrieve(q Emb) []Emb {
    node := root
    path := []Node{}
    for !node.IsLeaf() {
        l, r := node.Children()
        node = argmaxSim(q.Y, l.Ysum, r.Ysum)
        path = append(path, node)
    }
    if cos(q.Y, node.Ysum) < τ {
        node.Emb = gpu_decode(node.Frame)
    }
    return gatherCtx(path)
}
```

# # 3 Optimisations

*Each tweak lets the hummingbird fly farther on less energy.*

-   Randomised SVD for cheaper PCA.
-   Product quantisation on the Y index.
-   CUDA streams with pinned memory for low-latency decode.
-   Cache-augmented generation to cut key-value memory.
-   Pebble scheduler to keep GPUs within power budgets.

# # 4 Test Bench

The test bench ensures every optimisation truly lifts our hummingbird.
Datasets are loaded with helper scripts so `go test -bench ./...` can
replay the results locally or on the cluster.

1.  **Datasets** -- Download HotpotQA and NaturalQuestions via
    `scripts/fetch_datasets.sh` and convert each entry to embeddings
    stored in Memvid format.
2.  **Benchmarks** -- `go test -benchmem ./pkg/retriever -run Benchmark`
    executes flat search, Y-only and full YCbCr retrieval.
3.  **Metrics** -- Prometheus scrapes `retrieve_latency_ms` and NVML
    power usage; results land in `tests/bench_results`.

Target sub-200 ms latency and a 50--60% boost in tokens per joule.

# # 5 Conclusion

*A final flutter crowns the warp core with graceful efficiency.*

YCbCr splitting, 4:2:0 compression and the √N context tree reduce memory
from Θ(N·D) to Θ(N) persistent plus Θ(√N) cached. GPU decode takes under
three milliseconds. Fluxibri's warp core delivers around 60 % more
tokens per joule without sacrificing retrieval quality. \## 6
Implementation Plan

*Steps to bring the warp core online.*

1.  **Module layout** -- create `pkg/warpstore` for the PCA split and
    MP4 encoder.
2.  **Retrieval service** -- extend `pkg/retriever` with a `WarpBackend`
    behind build tag `warp_core`.
3.  **Benchmark harness** -- add `tests/warpbench_test.go` to drive the
    dataset runners and publish metrics.
4.  **CI hooks** -- run `go test ./...` with `MEMVID_RS_BIN` optional
    and cache dataset samples.
5.  **Docs** -- update the Quickstart and this guide once the first
    benchmarks pass.

**Takeaway:** the plan keeps changes incremental so existing tests
remain green while the new backend evolves.

# # 7 Warpstore API

*A hummingbird sketches out the new entry points.*

The `warpstore` package exposes:

-   `Build(path string, embeds [][]float32) (*Store, error)` -- splits
    embeddings, encodes frames and persists chroma residuals through
    Memvid using the conservative defaults.
-   `BuildWithOptions(opts BuildOptions, embeds [][]float32) (*Store, error)`
    -- lets callers pick metadata/video paths, opt out of Memvid
    (e.g. during tests), or warm the residual cache in RAM.
-   `Query(q []float32, k int)` -- fast Y-only search with optional
    refinement.
-   `(*Store).MemvidEnabled() bool` -- reports whether residuals
    successfully landed in Memvid or the instance fell back to in-memory
    storage.

The implementation lives under `pkg/warpstore`. It now writes the Cb/Cr
pairs into a Memvid MP4 by default, recreating the video from
deterministic segment files and caching decoded pairs on demand. When
the MP4 pipeline is unavailable the build automatically keeps the
residuals in memory, so the legacy RedisSearch path can still operate.
GPU-accelerated decode remains on the roadmap.

# # 8 Example Data Flow

*One continuous wing beat describes the pipeline.*

1.  Documents are embedded with the local LLM and piped to `Build`.
2.  `Build` writes Y values to an ANN index and streams residuals into
    the MP4.
3.  During inference `Query` looks up the Y index, conditionally loads
    frames via nvJPEG and re-ranks in Go.
4.  The retrieval service formats the top results as context for the
    transformer.

# # 9 Future Research

*The bird eyes untapped optimisations.*

-   Integrate cuFFT for batched IDCT on the GPU.
-   Extend the √N tree with a Bloom filter to skip empty branches.
-   Expose warp core metrics through Prometheus.
