*A nimble hummingbird swoops closer to the glowing engine, eager to
uncover every gear.*

The 120-word overview sketches the Warp-Core idea in broad strokes. This
page digs into each component so maintainers understand how YCbCr
compression, GPU helpers and the √N tree weave together.

# # 1 PCA YCbCr Split

*Wings beat as we separate light from color.*

-   Run a randomized SVD to obtain the top three components of each 1
    536‑D embedding.
-   Compute `Y = E·u₁`, storing the single float for fast ANN search.
-   Store `Cb` and `Cr` residuals after 4:2:0 downsampling and an 8×8
    DCT.
-   Quantise the DCT blocks and mux them into an MP4 frame using the
    `memvid` package.

**Takeaway:** Most variance lives in `Y`; storing `Cb/Cr` as video keeps
disk use tiny.

# # 2 GPU Decode Path

*A burst of speed is planned for the day the query truly demands it.*

-   Today the CUDA refinement hook is a guarded path: builds without the
    `memvid_cuda` tag surface `RefineGPU` as an explicit "unavailable"
    error (`pkg/warpstore/refine_gpu_stub.go`). Even with the tag
    enabled, the store still falls back to CPU refinement whenever the
    chroma cache is empty or a CUDA fetch fails
    (`pkg/warpstore/refine_gpu_cuda.go`).
-   Residuals already quantise to NV12 frames via `EncodeMemvidShard`,
    but the MP4 pipeline persists only luminance by default; the
    chroma-dense shards and nvJPEG→cuFFT refinement kernels remain on
    the roadmap.
-   Honey Badger metrics track when τ asks for refinement, yet the GPU
    leg is still gated behind backlog item `PERF-22` (nvJPEG/CuFFT
    integration and `warp_gpu_refine_seconds_bucket` metrics) plus
    `TAU-02` for adaptive thresholds.
-   Prometheus now exposes `warp_gpu_refine_seconds{mode,outcome}` and
    `warp_gpu_refine_fallback_total{reason}` so we can profile attempts
    even while the CUDA pipeline remains in flux.
-   A neutral `YToNV12` helper is shipping
    (`pkg/memvid/shard_encoder.go`) so the pipeline can feed 4:2:0
    containers once the GPU path lands, avoiding format churn later.

**Takeaway:** Deferred decode is architected, but the CUDA-backed
distance kernel is still a TODO; until `PERF-22` closes, refinement
rides the CPU path.

# # 3 Hardware Video Paths

*Wings sync with every hardware decoder the flock can reach.*

-   **NVIDIA:** `-hwaccel cuda` with `h264_nvenc`, `hevc_nvenc`, or
    `av1_nvenc` covers Ampere through Blackwell; the latest SDK doubles
    H.264 decode throughput and adds 4:2:2 options.
-   **Intel:** oneVPL/Quick Sync (`-hwaccel qsv`, `*_qsv` codecs)
    exposes a unified API for encode/decode and color-space ops.
-   **AMD:** AMF/AMA handles encode/decode and scaling via `*_amf`; it
    keeps chroma paths on RDNA GPUs without extra copies.
-   **Vulkan Video:** Vendor-neutral extensions (H.264/H.265/AV1,
    encode + decode) provide a long-term escape hatch when dedicated
    APIs drift.
-   Every path targets NV12/YUV420p surfaces so we can hydrate chroma
    only when the refinement step triggers.

**Takeaway:** Aligning ffmpeg invocations with each vendor keeps
Warp-Core portable without rewriting the pipeline per GPU.

# # 4 √N Context Tree

*A structured canopy guides each lookup.*

-   `BuildTree` divides tokens into roughly √N blocks.
-   Each block keeps a Y-summary hot while the full Cb/Cr residual sits
    on disk.
-   `Retrieve` walks the tree by similarity; cold leaves trigger GPU
    decode.
-   **Complexity:** retrieval touches only O(√N log N) nodes and holds
    O(√N) vectors in memory thanks to Cook's square-root-space trick.

**Takeaway:** Recomputing cold leaves lets small devices host large
stores.

# # 5 Honey Badger Supervisor

*Quietly balancing power and quality, the badger keeps watch.*

``` go
for task := range inbox {
    policy.Update(task.Feedback)
    if sensor.Watts() > budget {
        demote(task)
        continue
    }
    assignBestGPU(task)
}
```

-   NVML sensors stream power data to decide when refinement is
    affordable.
-   Multiplicative weights adapt to changing workloads without manual
    tuning.

**Takeaway:** The supervisor tunes GPU usage so the warp core stays
energy efficient.

# # 6 Status Check (September 2025)

*A candid glide shows which wings are still growing.*

-   **Phase 1 -- Memvid storage:** Y-plane NV12 shards persist and hash
    correctly, yet Cb/Cr residuals default to RAM; `PERF-22`/`RET-07`
    cover the MP4 rewrite and GPU-ready IVF sweeps so the chroma path
    stops being aspirational prose.
-   **Phase 2 -- Context refinement:** The √N tree, τ markers, and
    adaptive gating ship in production
    (`pkg/contexttree/contexttree.go`, `pkg/warpstore/store.go`). τ now
    auto-tunes from Y variance, emits `warp_tau_adjust_total`, and keeps
    GPU refinement off in eco modes while we finish `DEC-04` for full
    CUDA telemetry.
-   **Phase 3 -- KV cache and prompts:** Prompt preprocessing and Focus
    Mode are live, while persistent KV caches and redis-backed memo
    layers are open (`MEM-01` for idle trims, planned MemoryStore work
    for summaries).
-   **Phase 4 -- Scheduling:** Scheduler policies exist but lack the
    use-case-aware layer and energy hints noted in the backlog (see
    `THR-01` and `INF-03`). NVML-driven budgeting is tracked under
    `ENE-06`.
-   **Phase 5 -- Tooling and docs:** Hardware codec guides, GPU smoke
    tests, and the doc/quickstart updates sit in the operator backlog so
    future contributors inherit reproducible workflows.

**Takeaway:** The prototype proves the architecture; CUDA refinement,
adaptive τ, and energy-aware scheduling remain the critical TODOs before
Warp-Core can claim the full performance win.

# # Conclusion

*With every part aligned, Fluxibri's warp core hums along, light on
resources yet ready to scale.*
