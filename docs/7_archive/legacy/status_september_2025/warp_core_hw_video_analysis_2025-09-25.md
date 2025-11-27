---
title: "Warp-Core HW Video Analysis (2025-09-25)"
summary: Findings from the September 25, 2025 warp-core hardware video analysis.
updated: 2025-09-25
---

*A hummingbird scans every decoder path before the next warp jump.*

# # Timeline

The September 2025 analysis sprint consolidated literature, vendor SDK
notes, and internal experiments into a single action plan for Warp-Core.
The team prioritised GPU-first decode/encode paths, reframed the backlog
around NV12-by-default pipelines, and landed a minimal Memvid shard
encoder to unblock end-to-end tests.

# # 1. Research & Practice Survey

-   **Unified hardware video pipelines (FFmpeg + vendor SDKs).**
    NVIDIA's Video Codec SDK 13.0 confirms Blackwell doubles H.264
    decode throughput and exposes 4:2:2 surfaces, while Ada keeps full
    AV1 encode/decode via `-hwaccel cuda` with
    `h264_nvenc|hevc_nvenc|av1_nvenc`. Intel's oneVPL (Quick Sync)
    aligns under the same ffmpeg invocation style through the `*_qsv`
    codecs, and AMD's AMF/AMA stack delivers encode/decode, color space
    conversion, and scaling on RDNA GPUs. Vulkan Video's 2024/25
    extensions round out a vendor-neutral path for H.264/H.265/AV1,
    giving Warp-Core a cross-platform baseline when NVDEC/QSV/AMF are
    absent.
-   **YCbCr emphasis and NV12/I420 targets.** NV12 remains the dominant
    hardware decode target: a contiguous Y plane plus interleaved CbCr
    halves. The "Y-first" retrieval design therefore matches the default
    outputs of NVDEC, VAAPI, and oneVPL without additional copies. I420
    stays in scope for software fallbacks and AV1 intra frames, but NV12
    is the canonical staging buffer for GPU ANN.
-   **GPU-only distance operators.** NVIDIA NPP's
    `nppiNormDiff_L2_8u_C1R`/`SAD` kernels operate on 8-bit
    single-channel surfaces, letting Warp-Core score candidate tiles
    directly on GPU memory (Y and, later, Cb/Cr) without returning to
    CPU RAM. Similar primitives exist in oneVPL's VPP pipeline and AMD
    AMA's filter graph, making the approach portable.
-   **Compressed ANN options.** FAISS IVF-PQ/OPQ on CUDA provides IVF
    coarse quantisers plus product quantisation tables resident on the
    GPU. The research highlights OPQ for lower quantisation error before
    the IVF lookup, keeping the Y-plane search within acceptable
    recall/latency targets while cutting memory pressure versus storing
    full-resolution embeddings.
-   **AV1/AVIF artefacts.** AVIF (AV1 intra frames in HEIF/ISOBMFF) is
    earmarked for shard previews and summaries, enabling "header only"
    retrieval surfaces and optional UI sidecars without compromising the
    main MP4/AV1 shard layout.
-   **Long-context RAG preparation.** LongRAG and prepacking research
    indicate we need KV-cache prefill hooks plus prefix scheduling once
    Phase 3 starts. The sprint recorded the required telemetry signals
    (tokens/joule, decode p95) so planning can fold into Honey Badger's
    energy-aware scheduling.

# # 2. Implementation Artifacts

-   **Minimal Memvid shard encoder (SHARD-01).**
    `pkg/memvid/shard_encoder.go` now pipes NV12 frames into ffmpeg with
    `-g 1 -bf 0`, keeping shards all-intra and GPU decode friendly. The
    helper also scaffolds `YToNV12`, filling chroma planes with 128 for
    neutral grey until refinement needs true Cb/Cr.
-   **Backlog and plan refinements.** `docs/general/backlog.md` captures
    the refreshed Warp-Core roadmap with explicit epics (Memvid codec
    pipeline, Y-coarse→CbCr refine, zero-copy decode, KV prefill,
    tooling, telemetry). Each epic includes scoped steps and DoD notes
    so future PRs can tie directly to backlog IDs.
-   **Cross-repository references.** The analysis linked the research
    survey to existing design docs (`Warp_Core_Architecture`,
    `Warp_Core_Competitive_Landscape`) and product requirements,
    ensuring the NV12-first direction is visible to contributors and
    external adapters.

# # 3. Roadmap Alignment

-   **Epic E1 -- Memvid codec pipeline.** Next items include encoding
    chroma residuals into 4:2:0 MP4 segments, defining shard sidecars
    (`udta` or JSON) mapping `embedding_id → (frame, tile)`, and
    publishing container prerequisites for FFmpeg + GPU runtimes
    (`FND-01`, `ENC-01`).
-   **Epic E2 -- Retrieval path (Y coarse, CbCr refine).** Work streams
    prioritise FAISS GPU experiments (RET-07) and NPP/AMA/oneVPL
    refinement kernels. Metrics (`DEC-03`, `REF-03`) will log
    recall@{5,10} and decode latency per mode.
-   **Epic E3 -- Zero-copy HW decode.** The plan adopts ffmpeg
    `AVHWDeviceContext` integrations for CUDA/VAAPI/QSV, with Vulkan
    Video held as a parity check. Success criteria forbid redundant host
    downloads.
-   **Epic E4 -- KV-cache prefill & scheduling.** Prefill hooks, prompt
    routing, and energy heuristics (NVML, Level Zero) remain queued but
    now reference concrete research artefacts to quantify tokens/joule
    wins.
-   **Epics E5/E6 -- Tooling and metrics.** Future adapters (LangChain,
    LlamaIndex) and dashboards will consume the telemetry foundation
    established above.

# # 4. Validation & Next Steps

-   Build smoke scripts covering CUDA, VAAPI, QSV, and AMF decode
    matrices once the zero-copy path compiles, using
    `ffmpeg -hwaccel <device> -i shard.mp4 -f null -` as the baseline
    check.
-   Prepare benchmark harnesses that report Recall@K, p95 latency, and
    Tokens/Joule across codec families before enabling Warp-Core by
    default in production.
-   Document the GPU decode flow (device context negotiation, surface
    management, refinement kernels) in the technical guides alongside
    the memvid CLI once prototypes stabilise.

**Takeaway:** Warp-Core now pursues a GPU-first, NV12-centric pipeline
where Y-plane ANN and chroma refinement cooperate with vendor hardware
APIs. The detailed research survey, backlog alignment, and shard encoder
milestone give contributors a concrete map from theory to
implementation.
