---
title: BitNet CPU Backend — Evaluation & Integration Plan
summary: Evaluate Microsoft BitNet (bitnet.cpp) for low‑power CPU inference and sketch a Go binding.
updated: 2025-09-05
---

*A thrifty hummingbird explores a lighter flight path.*

## Why BitNet
- CPU‑friendly: targets low‑power inference; promising Wh/token vs. typical GPU runs.
- Simpler ops: no CUDA toolchain; portable across edge nodes.

## Scope (v0)
- Add a `bitnet` build tag to prepare the code path (done).
- Keep workers unchanged; first step is a standalone PoC binary with a Go wrapper that streams tokens.

## Plan
1) Vendor or submodule `bitnet.cpp` under `third_party/bitnet.cpp`.
2) Minimal cgo wrapper under `pkg/bitnet` (behind `//go:build bitnet`):
   - Init(modelPath), Generate(prompt, maxTokens) → stream callback.
   - Build static lib via CMake; export `bitnet.pc` similar to llama.cpp.
3) Worker integration (small worker): add `FLUXIBRI_BACKEND=bitnet` path that calls `pkg/bitnet` instead of llama/onnx.
4) Benchmarks: tokens/s and J/token on common CPUs; accuracy sanity via small prompt set.

## Build notes
- CGO flags mirror llama.cpp pattern:
  - `CGO_CFLAGS`/`CGO_LDFLAGS` via `pkg-config --cflags/--libs bitnet`.
  - Static link preferred; shared optional.
- Add `scripts/setup_bitnet.sh` to compile bitnet lib and emit `local_env/bitnet_env.sh`.

## Risks
- Model availability/licensing; accuracy vs. baseline.
- Build matrix CI coverage for amd64/arm64.

## Takeaway
We scaffolded the build tag and a plan. Next steps: bring in sources, wrap minimal generate(), and gate the small worker on `FLUXIBRI_BACKEND=bitnet` for a CPU‑only path.

