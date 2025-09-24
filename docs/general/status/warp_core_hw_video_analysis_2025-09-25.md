---
title: "Warp-Core HW Video Analysis (Sep 2025)"
summary: Snapshot of hardware video codec research, retrieval strategy, and backlog actions for Warp-Core.
updated: 2025-09-25
---

*A hummingbird scans every decoder path before the next warp jump.*

## 1. Research Highlights
- NVIDIA NVDEC/NVENC (SDK 13.0) doubles H.264 decode throughput on Blackwell and adds 4:2:2; Ada already ships AV1 encode/decode via `-hwaccel cuda` + `h264_nvenc|hevc_nvenc|av1_nvenc`.
- Intel oneVPL/Quick Sync provides a unified encode/decode/processing API (`*_qsv` codecs) that maps cleanly onto ffmpeg device contexts.
- AMD AMF/AMA keeps encode/decode + color conversion on RDNA GPUs via `*_amf`, while Vulkan Video (2024/2025 extensions) supplies a vendor-neutral H.264/H.265/AV1 pipeline.
- YCbCr 4:2:0 formats (NV12/I420) remain the lingua franca for hardware decode targets; NV12 lets us stage Y-plane ANN work without hydrating chroma.
- NVIDIA NPP exposes L1/L2/Hamming distance kernels for 8-bit single-channel images, enabling GPU-side refinement on Cb/Cr residuals without CPU copies.
- FAISS IVF-PQ/OPQ on CUDA offers compressed ANN search with PQ tables in GPU memory; OPQ reduces quantisation error for the Y-plane index.

## 2. Retrieval Strategy
- Stage A keeps queries on the Y plane: PCA → `Y` vector → FAISS IVF-PQ on GPU to hit Recall@M targets before chroma.
- Stage B runs targeted Cb/Cr refinement only for Top-M candidates, using NPP L2/SAD directly on NV12 chroma slices.
- Sidecars: `udta` metadata or JSON map `embedding_id → (frame, tile)`; AVIF sidecars carry previews and summaries for quick UI renders.
- Memvid shards adopt all-intra GOP=1, `-bf 0` to guarantee random access and cross-vendor decode parity.

## 3. Roadmap Implications
- Phase 1: Minimal NV12 → all-intra shard encoder is done (SHARD-01). Next steps include chroma MP4 residuals, Go-native 4:2:0 builders, and container images bundling FFmpeg + GPU deps.
- Phase 2: Schedule FAISS IVF-PQ/OPQ sweeps on CUDA (RET-07) and wire NPP refinement kernels; metrics DEC-03/REF-03 capture Recall@K and decode latency split by mode.
- Phase 3+: Prefill hooks and prompt routing remain future work but now require NVML/oneVPL/Level Zero telemetry to gate energy budgets (ENE-05).

## 4. Next Actions
- Expand `docs/Product_Requirements_Document.md`, backlog, and plans to reflect the unified hardware-video strategy (done in this update).
- Draft smoke scripts for CUDA, VAAPI, QSV, and AMF decode paths once `DEC-02b` lands.
- Prepare benchmark harness measuring Recall@K, p95 latency, and Tokens/Joule across codec/ANN variants before promoting Warp-Core to default.

**Takeaway:** Warp-Core’s path now hinges on NV12-first storage, FAISS/PQ Y-plane search, and GPU-side chroma refinement, all instrumented with energy telemetry so Honey Badger keeps the warp drive efficient.
