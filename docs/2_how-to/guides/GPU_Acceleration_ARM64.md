---
title: "GPU Acceleration on ARM64 (Adreno)"
updated: 2026-01-09
---

# GPU Acceleration on ARM64 (Adreno)

This guide covers GPU acceleration for Fluxibri on ARM64 devices with
Qualcomm Adreno GPUs, specifically targeting the Snapdragon X platform.

# # Overview

**Hardware**: ThinkPad T14s Gen 6 with Qualcomm Snapdragon X Elite,
Adreno X1-85 GPU **Backend**: llama.cpp with Vulkan support **Expected
Performance**: \~2-3× speedup over CPU-only inference

# # Critical Limitation: Quantization Format Compatibility

⚠️ **IMPORTANT**: llama.cpp's Vulkan backend on ARM64 **does not support
q4_K quantization formats** with Vulkan_Host buffer type.

# ## Symptom

When loading q4_K_M models, you'll see:

    load_tensors: tensor 'token_embd.weight' (q4_K) (and 727 others) cannot be used with preferred buffer type Vulkan_Host, using CPU instead
    load_tensors: offloaded -1/31 layers to GPU

This results in: - All layers falling back to CPU - Slow inference
(\~0.31 t/s instead of \~2.34 t/s) - Possible wrong answers due to
CPU-only processing

# ## Root Cause

The Vulkan backend on ARM64 uses `Vulkan_Host` buffer type, which is
incompatible with q4_K quantized tensors. This is a known limitation of
llama.cpp's current Vulkan implementation on ARM64.

# ## Solution: Requantize Models

Use **Q4_0, Q8_0, or F16** quantization formats which are compatible
with Vulkan on ARM64.

# # Quick Start

# ## 1. Requantize Your Models

``` bash
# Dry run to see what would happen
./scripts/requantize_for_vulkan.sh --dry-run

# Requantize to Q4_0 (recommended)
./scripts/requantize_for_vulkan.sh

# Or use Q8_0 for better quality (larger files)
./scripts/requantize_for_vulkan.sh --format Q8_0

# Or use F16 for maximum compatibility (largest files)
./scripts/requantize_for_vulkan.sh --format F16
```

# ## 2. Rebuild with GPU Support

``` bash
# Complete rebuild (required to pick up new models)
./scripts/quickstart.sh --force-build --prebuild-all
```

# ## 3. Restart Stack

``` bash
./fluxibri down
./fluxibri up
```

# ## 4. Test Inference

``` bash
./fluxibri ask "What is 2+2?"
```

Expected output: - Fast response (\~2-3× CPU speed) - Correct answer
("4" not "10") - Logs showing `offloaded 31/31 layers to GPU`

# # Quantization Format Comparison

  Format     Size vs Q4_K_M   Quality          Vulkan Support   Speed on GPU
  ---------- ---------------- ---------------- ---------------- --------------
  **Q4_0**   \~1.1×           Minimal loss     ✅ Yes           \~2-3× CPU
  **Q8_0**   \~2×             Better           ✅ Yes           \~2-3× CPU
  **F16**    \~4×             Full precision   ✅ Yes           \~2-3× CPU
  Q4_K_M     1× (baseline)    Good             ❌ No (ARM64)    N/A

**Recommendation**: Start with **Q4_0** for best size/performance
trade-off.

# # Manual Requantization

If you prefer manual control:

``` bash
# Build llama-quantize tool
cd third_party/llama.cpp
cmake -B build/arm64 -DGGML_VULKAN=ON
cmake --build build/arm64

# Requantize a single model
./build/arm64/bin/llama-quantize --allow-requantize \
  /models/your-model-q4_K_M.gguf \
  /models/your-model-Q4_0.gguf \
  Q4_0
```

# # Verification Checklist

After requantization and rebuild, verify GPU acceleration is working:

# ## 1. Check Model Loading

``` bash
docker logs compose-worker_micro-1 2>&1 | grep -E "offload|layer|GPU|Vulkan"
```

Expected:

    ggml_vulkan: Found 1 Vulkan devices:
    ggml_vulkan: 0 = Adreno X1-85 (turnip Mesa driver)
    llama_model_load_from_file_impl: using device Vulkan0 (Adreno X1-85)
    load_tensors: offloaded 31/31 layers to GPU  ← All layers on GPU!

# ## 2. Check Inference Speed

``` bash
time ./fluxibri ask "Explain quantum computing in one sentence"
```

Expected: \~2-3 seconds for short responses (vs 8-10 seconds on CPU)

# ## 3. Check Answer Quality

``` bash
./fluxibri ask "What is 2+2?"
```

Expected: "4" (correct answer, not "10" or garbage)

# # Troubleshooting

# ## Problem: Still getting CPU-only inference

**Symptoms**:

    load_tensors: offloaded -1/31 layers to GPU

**Solutions**: 1. Verify you requantized to Q4_0/Q8_0/F16 (not Q4_K_M)
2. Check model filename contains the correct format 3. Ensure you did a
complete rebuild after requantization 4. Verify Vulkan device is
selected: `docker logs compose-worker_micro-1 | grep GGML_VULKAN_DEVICE`

# ## Problem: llama-quantize not found

**Solution**:

``` bash
./scripts/bootstrap/setup_llama_cpp.sh
```

This builds llama.cpp including the quantization tool.

# ## Problem: Out of disk space

**Solution**: Requantization creates new files. Free up space or use
external storage:

``` bash
./scripts/requantize_for_vulkan.sh --models-dir /mnt/external/models
```

# ## Problem: Wrong quantization format applied

**Check current format**:

``` bash
./third_party/llama.cpp/build/arm64/bin/llama-cli \
  --model /models/your-model.gguf \
  --n-predict 0 2>&1 | grep -i "type"
```

# ## Problem: Performance not improving

**Possible causes**: 1. Wrong quantization format still in use 2. Vulkan
not properly initialized 3. Thermal throttling (check system
temperature) 4. Model too large for GPU VRAM (use smaller model tier)

**Debug**:

``` bash
# Check GPU usage during inference
docker exec -it compose-worker_micro-1 sh -c 'cat /sys/class/drm/card*/device/gpu_busy_percent'
```

# # Performance Benchmarks

Based on Snapdragon X Elite research (similar to Adreno X1-85):

  Model Size   Quantization   Backend   pp512 (t/s)   tg128 (t/s)
  ------------ -------------- --------- ------------- -------------
  7B           Q4_K_M         CPU       \~60          \~20
  7B           Q4_0           CPU       \~58          \~18
  7B           Q4_0           Vulkan    \~180-200     \~34-38
  7B           Q8_0           Vulkan    \~160         \~30

**pp512**: Prompt processing (512 tokens) **tg128**: Token generation
(128 tokens)

# # Advanced Configuration

# ## Custom Vulkan Device Selection

If you have multiple GPUs:

``` bash
# List available devices
docker exec compose-worker_micro-1 vulkaninfo | grep deviceName

# Set specific device (0, 1, 2, etc.)
# Edit deploy/compose/docker-compose.yml:
environment:
  GGML_VULKAN_DEVICE: "1"  # Use second GPU
```

# ## Batch Size Tuning

For better throughput at the cost of latency:

``` bash
# Edit worker configuration
WORKER_BATCH_SIZE: "64"  # Default is 32
```

# ## Memory Optimization

If models don't fit in GPU VRAM:

``` bash
# Reduce context size
WORKER_CTX_SIZE: "2048"  # Default is 4096

# Or use smaller model tier
./fluxibri ask "question" --tier pico  # 1-3B models
```

# # Related Configuration

-   **Vulkan device selection**: `deploy/compose/docker-compose.yml`
    (GGML_VULKAN_DEVICE)
-   **GPU libraries**: `infra/docker/worker_*/Dockerfile`
    (libggml-vulkan.a)
-   **llama.cpp build**: `scripts/bootstrap/setup_llama_cpp.sh`
    (GGML_VULKAN=ON)
-   **Quantization script**: `scripts/requantize_for_vulkan.sh`

# # References

-   [Snapdragon X Elite Performance
    Discussion](https://github.com/ggml-org/llama.cpp/discussions/8273)
-   [llama.cpp Vulkan
    Backend](https://github.com/ggml-org/llama.cpp/blob/master/docs/backend/VULKAN.md)
-   [AGENTS.md Integration Specifics](../../AGENTS.md) (GPU acceleration
    setup)
-   [Vulkan Performance
    Benchmarks](https://github.com/ggml-org/llama.cpp/discussions/10879)

# # Support

If you encounter issues:

1.  Check logs: `docker logs compose-worker_micro-1`
2.  Verify Vulkan:
    `docker exec compose-worker_micro-1 vulkaninfo | grep -A 5 deviceName`
3.  Test quantization: `./scripts/requantize_for_vulkan.sh --dry-run`
4.  Full rebuild: `./scripts/quickstart.sh --force-build --prebuild-all`
5.  Open issue with logs from step 1

# # Future Improvements

Upstream llama.cpp development is actively working on: - q4_K support
for Vulkan on ARM64 - Better quantization format auto-detection -
Per-layer quantization mixing - NPU acceleration for Snapdragon X (QNN
backend)

Monitor [llama.cpp PR
# 12063](https://github.com/ggml-org/llama.cpp/pull/12063) for QNN
progress.
