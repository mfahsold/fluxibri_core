---
title: "GPU Vulkan llama.cpp quickstart"
summary: "Run a GGUF model with llama.cpp using the Vulkan backend on Linux (Turnip/Adreno)."
updated: 2025-12-15
---

## Goal

Run a (large) GGUF model using `llama.cpp` with `GGML_VULKAN` so the GPU is used via Vulkan.

## Prerequisites

```bash
sudo apt update
sudo apt install -y \
  git cmake build-essential \
  libvulkan-dev vulkan-tools
```

## Run

```bash
# Pick a GGUF model path you already have
MODEL=~/models/your-model.gguf

# Example settings for a heavier run
NGL=999 CTX=8192 THREADS=$(nproc) \
  scripts/inference/llama_vulkan_run.sh "$MODEL" "Explain Vulkan compute in 5 bullets."
```

## Notes

- If the run fails with out-of-memory, reduce GPU offload first: set `NGL` lower (e.g. `NGL=40`, `NGL=20`).
- If you want to maximize RAM use (32GB), prefer larger GGUF models and higher `CTX` (context size), but expect slower generation.
