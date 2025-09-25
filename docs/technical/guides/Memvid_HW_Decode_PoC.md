---
title: "Memvid CUDA HW Decode PoC"
summary: Minimal zero-copy FFmpeg AVHWDeviceContext (CUDA) probe and CLI usage
updated: 2025-09-24
---

This guide describes a minimal, vendor-specific proof of concept that opens a video with FFmpeg’s C API, initializes a CUDA `AVHWDeviceContext`, and decodes frames into device-resident surfaces without downloading them to host memory. It supports quick local validation and lays the groundwork for GPU-side Y-plane distance metrics.

Notes
- Build is opt-in via Go build tags. Default builds do not include CGO/FFmpeg.
- Scope is a probe: counts HW-decoded frames and reports geometry; no host copies.

Build
- Prerequisites: FFmpeg development libraries (`libavformat`, `libavcodec`, `libavutil`) and a CUDA-capable driver/runtime compatible with your FFmpeg build.
- Command (enable the tag and CGO):
  - `CGO_ENABLED=1 go build -tags memvid_cuda ./cmd/memvid_hwprobe`

Run
- Example (decode first 64 frames):
  - `./memvid_hwprobe -n 64 shard.mp4`
  - Expected output: `CUDA HW decode: frames=64 size=WxH`

Troubleshooting
- `probe failed: memvid: CUDA HW decode PoC not built`: rebuild with `-tags memvid_cuda`.
- `... not found` errors from the linker: ensure FFmpeg dev packages are installed and visible to `pkg-config`.
- Device initialization failures: verify your GPU and driver supports NVDEC for the input codec and that your FFmpeg build includes CUDA hwaccel.

Next steps
- Add optional host download for a selected frame (AV→SW transfer) to validate byte-perfect Y-plane comparisons.
- Wire NPP-based L2/SAD kernels to operate on device-resident Y planes for candidate refinement (tagged build, separate `memvid_npp`).

