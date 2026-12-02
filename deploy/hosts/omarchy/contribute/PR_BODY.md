# PR draft for omacom/omarchy-local-ai — "cpu class: text recipes for SBC boxes"

## Summary

The engine already models CPU-only runtimes (`gpus = ["cpu"]`,
`cpu_device()`, the `runtime_is_cpu` branch in `recipe_gpu`). The catalog
just never uses that path for **text** models: on a GPU-less aarch64
machine `list --json --experimental --retired` returns 17/7 recipes
unavailable with "No supported GPU found on this machine" — a sentence
that is not even the reason for a CPU runtime. This PR adds the first
CPU-class text recipe so Raspberry Pi 5-class boards become first-class
catalog machines.

## Changes

1. `runtimes/llamacpp-cpu.toml` — the same pinned llama.cpp build,
   `gpus = ["cpu"]`, no `--gpu-layers`, no render device. Mirrors how
   `stable-audio-3.toml` establishes the cpu class. (`gpus = ["intel",
   "cpu"]` is rejected by `validate`: the cpu class must be exclusive.)
2. `recipes/qwen3-4b-llamacpp.toml` — Qwen3 4B Q4_K_M (apache-2.0),
   revision-pinned artifact, one 4096-context variant (peak 3.5 GiB).
3. `measurements/qwen3-4b-llamacpp-cpu-rpi5.toml` — measured on a real
   Raspberry Pi 5 (Cortex-A76 x4, 16 GB, kernel 6.12.75+rpt-rpi-2712):
   short 128-token decode best-of-3 warm = **3.26 tok/s**; long 2884-token
   prompt = prefill **14.95 tok/s**, decode **1.40 tok/s**; cold load
   **39 s** from SD after `drop_caches`. All figures from the server's own
   `slot print_timing`.
4. `best.toml` — one `[[class]]` for `gpu = "cpu"`, `vram_class = 16`
   (CPU boxes carry the working set in unified system RAM; 16 GB fits the
   Pi 5, and the usual nearest-smaller-class rule extends upward).

## Verified on hardware

- `./omarchy-local-ai validate .` — clean.
- `./omarchy-local-ai list --json` on the Pi 5 — recipe `available:
  true`, card renders decode/prefill/ctx/memory from the measurement.
- On a 5 GB VM the engine correctly refuses: "needs 3.5 GiB RAM plus 8
  GiB for the desktop, this machine has 4.8" — the reservation behaves
  as documented, and a 16 GB Pi passes it.

## Open items (questions before I invest in the obvious next patch)

- **Multi-arch image.** The pinned `llamacpp@sha256:f0a25219…` is amd64;
  the Pi numbers above come from the same upstream commit built natively
  aarch64 with the Containerfile's flags. Are you open to a
  `platform = ["linux/amd64", "linux/arm64"]` build in
  `.github/workflows/images.yml` for `images/llamacpp`? Without it the
  cpu class is x86-CPU-only and the Pi story stays a measurement, not a
  pull.
- **`best` for cpu classes.** In `list` the class match is skipped for
  cpu runtimes (`if own and not runtime_is_cpu(runtime)`), so our
  `best.toml` entry never surfaces as recommended. One-line fix if
  intentional target; otherwise I can send it separately.
- `reviews/` — I reused the existing `llamacpp-f0a25219fd90.toml` review
  by digest; if a second runtime may not share a review file, say the
  word and I'll fork the review.

## Why this belongs in the catalog

"Local AI" that requires a supported GPU is only local on some machines.
A Pi 5 drawing ~10 W while it thinks is the cheapest inference hardware
the project name implies, and the engine's own schema is already built
for it — this PR just fills the row.

## Files

See this directory: `llamacpp-cpu.toml`, `qwen3-4b-llamacpp.toml`,
`qwen3-4b-llamacpp-cpu-rpi5.toml`, `best.toml.cpu-class.diff`.
