---
title: "Warp-Core Architecture"
summary: Go-native pipeline with GPU FFI and structured concurrency.
updated: 2025-09-24
---
*A hummingbird zips past a glowing warp core, eager for the next adventure.*

The original MVP sketch evolved into a lean, Go-first design that keeps resources low yet pushes GPU acceleration. This page documents the new "Warp-Core" architecture with user stories, a high level diagram and pseudocode snippets.

## Implementation Status — September 2025

*One wingbeat per phase keeps the prototype honest.*

- **Phase 1 – Persistent colour-aware storage:** PCA splits and hierarchical IDs work, yet residuals still sit in plaintext segment files; Memvid has no 4:2:0 pipeline or MP4 container. The `warpstore.Save` path now emits `.warp.y.bin` snapshots plus SHA-256 parity files so loads fail fast when the luminance index drifts.
- **Phase 2 – Context selection and compression:** The √N tree builds summaries and exposes τ-based refinement flags, but GPU-assisted Top-k + Refinement and chroma distance scoring remain TODO. Context summarisation and selective decode gating depend on the upcoming MP4/GPU path.
- **Phase 3 – KV cache and routing:** Prefix-prefill hooks and query-class routers are sketched only; retrievers still stream IDs to the LLM without cache priming.
- **Phase 4 – Dynamic offloading:** Honey-Badger scheduling, NVML-driven telemetry and GPU/CPU budgeting are documented but lack a running service; no multiplicative-weights or RL loops exist in code.
- **Phase 5/6 – Integrations, tests and guides:** LangChain/LlamaIndex adapters, dataset benchmarks and CI wiring are outstanding. Unit coverage currently stops at `pkg/contexttree`; a full Warp-Core benchmark harness is still aspirational.

Detailed sequencing for the MP4/4:2:0 encoder and GPU refinement now lives in `docs/plans/Warp_Core_MP4_GPU_Acceleration_Plan.md`.

## 1  User Stories ↔ System Requirements (v1 → v2)

| Story-ID | New System Need (Go-specific) | Key Technique |
| -------- | ----------------------------- | ------------- |
| EU-1     | `ctx, _ := context.WithTimeout…` – latency guard | Goroutine cancelling |
| EU-2     | `EncryptStore` with `crypto/aes` + `sync.Pool` buffer reuse | Low-GC alloc |
| EU-3     | Graph trace exporter → JSON iterative stream encoder | Zero-alloc JSON (generics) |
| EU-4     | 32 k context → pooled `[]float32` via `sync.Pool` | Memory recycling |
| EU-5     | `--power-budget` CLI, NVML sampler | CGO NVML API |
| T-1      | Recall ≤ 2 % loss → IDCT via cuFFT Go bindings | `cuda/cufft` pkg |
| T-2      | Live tokens/joule → NVML polling goroutine | Concurrency pattern |
| T-3      | Dataset loader (HotpotQA/NQ) as `io.Pipe` stream | HotpotQA specs |
| T-5      | GPU JPEG decode via nvJPEG CGO | nvJPEG docs |

## 2  Updated Architecture – “Warp-Core”

```mermaid
flowchart TD
    subgraph Warp-Encoder (goroutine set)
        E0[[Embeddings chan]] -->|PCA| Y[chan Y]
        E0 --> R[chan Residual]
        R -->|DCT 4:2:0| RGB[Cb/Cr chan]
        Y & RGB --> M[MemvidMux]
    end

    subgraph Retrieval-Nexus
        Q[[Query chan]] --> QE[Emb Worker]
        QE --> SY[Search Y-ANN]
        SY --> TOPK{refine?}
        TOPK --no--> OUT[Rank → LLM]
        TOPK --yes--> NV[JPEG Decode Pool]
        NV --> CU[cuFFT Pool]
        CU --> REF[Re-rank]
        REF --> OUT
    end

    subgraph QoS-Governor
        PWR[NVML Sampler] --> GOV[Budget Arbiter]
        GOV -->|Chan refine/quant| Retrieval-Nexus
    end
```

Each box denotes a goroutine cluster. Buffered channels keep backpressure in check so CPU and GPU usage remain smooth.

## 3  Go Pseudocode (excerpt)

```go
// Shared typed channels (Go 1.23 generics)
type Vec[T ~float32 | ~float64] []T

var (
    embCh    = make(chan Vec[float32], 256)
    yCh      = make(chan []float32, 256)
    resCh    = make(chan Vec[float32], 256)
    budgetCh = make(chan qosMsg, 8)
)

// QoS Governor
func governor(ctx context.Context, gpu nvml.Device, budget int) {
    ticker := time.NewTicker(250 * time.Millisecond)
    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            power := gpu.PowerUsage()
            refine := power*avgLatency() < budget
            budgetCh <- qosMsg{Refine: refine}
        }
    }
}

// JPEG Decode Worker Pool (nvJPEG via CGO)
func decodeWorker(id int, jobs <-chan []byte, out chan<- Vec[float32]) {
    for frame := range jobs {
        y, cb, cr := nvjpegDecode(frame)
        vec := cufftIDCT(y, cb, cr)
        out <- vec
    }
}

// Retrieval orchestrator
func retrieve(ctx context.Context, qVec Vec[float32]) []Doc {
    refine := (<-budgetCh).Refine
    top := annSearchY(qVec)
    if !refine { return rank(top) }

    ctx2, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
    defer cancel()

    eg, ctx := errgroup.WithContext(ctx2)
    frames := make(chan []byte, len(top))
    eg.Go(func() error { feedFrames(top, frames); return nil })
    eg.Go(func() error {
        for vec := range decodeOut { refineRank(top, vec) }
        return nil
    })
    _ = eg.Wait()
    return rank(top)
}
```

Highlights:

- `errgroup` based structured concurrency prevents goroutine leaks.
- Worker pools execute GPU kernels efficiently.
- `sync.Pool` minimises heap pressure in hot loops.
- Generics (Go 1.22+) avoid casting in vector maths.

## 4  Test Bench & Verification

*Current status: only the context tree unit test runs; the dataset harness below remains on the backlog.*

- **Datasets**: HotpotQA and Natural Questions via streamed loaders.
- **Runner**: each query passes through the Warp-Nexus; metrics gathered via `expvar` and Prometheus.
- **KPIs**: `Recall@10`, `P90Latency` < 200 ms, `Tokens/Joule` ≥ 1.5× CPU baseline, `MemoryFootprint` ↓ ≥ 55 % via Memvid 4:2:0.

## 5  Sci-Fi Flavor – "Warp-Core" Inspiration

Drawing from the dilithium crystal motif in *Star Trek*, power spikes are tracked via NVML and the governor throttles DCT reconstruction like a warp reactor moderates plasma injection. Users can toggle "Impulse" versus "Warp" modes through the CLI.

### Next Steps (Q4 2025 Focus)

1. **Memvid MP4 encoder path:** integrate FFmpeg/nvJPEG bindings so Cb/Cr residuals land as 4:2:0 video segments with deterministic manifests; keep the plaintext directory only for debug builds.
2. **GPU Top-k + Refinement:** expand Y hits to 3×k, batch-decode chroma on the GPU and rerank with SIMD/CUDA distance kernels; surface metrics so τ decisions become data-driven.
3. **KV cache prefill and routing:** expose a `PrefillKV` helper, wire basic query-class heuristics and failover rules so Warp-Core, Redis or hybrid retrieval can be selected automatically.
4. **Scheduler skeleton + telemetry:** stand up the PebbleScheduler gRPC facade, stream NVML power traces and push recall@K/p95 latency/tokens-per-joule stats to the metrics stack.
5. **Adapters, docs and harness:** ship LangChain + LlamaIndex adapters, expand AGENTS quickstart guidance, and add a repeatable benchmark script (HotpotQA/HQ) that CI can run under `make test-quick`.

**Takeaway:** the Warp‑Core MVP keeps Fluxibri nimble while tapping GPU speed when the budget allows.
