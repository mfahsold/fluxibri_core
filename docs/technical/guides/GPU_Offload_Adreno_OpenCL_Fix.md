---
title: "Adreno GPU Offload Fix — OpenCL Backend for ARM64"
summary: Complete troubleshooting guide for enabling GPU layer offload on Qualcomm Adreno GPUs with llama.cpp OpenCL backend
updated: 2025-10-17
---

# Adreno GPU Offload Fix: OpenCL Backend for ARM64

## Problem Summary

**Symptoms**:
- Worker logs show: `ggml_opencl: platform IDs not available`
- All layers assigned to CPU: `load_tensors: layer 0-22 assigned to device CPU`
- Tensor buffer type rejected: `cannot be used with preferred buffer type Vulkan_Host, using CPU instead`
- Failed offload: `offloaded -1/23 layers to GPU`
- **Extremely slow inference**: ~5 tokens/sec with garbled output

**Root Cause**: 
1. OpenCL vendor ICD files not accessible in Docker containers
2. Vulkan `Vulkan_Host` buffer type incompatible with Q4_0 tensors on Adreno
3. Missing `LD_LIBRARY_PATH` to vendor OpenCL driver (`/vendor/lib64/libOpenCL.so`)

## Solution (Applied 2025-10-17)

### 1. Disable Vulkan, Enable OpenCL-Only Mode

**Rationale** (from llama.cpp PR #10693):
- Vulkan backend for Adreno has known buffer-type issues with quantized tensors
- OpenCL backend is **better tested and optimized** for Adreno GPUs (PR #10693)
- OpenCL supports Q4_0, Q6_K, F16, F32 quantization formats
- Vulkan updates for Adreno are "in the plans" but OpenCL is production-ready

**Changes in `docker-compose.yml`**:
```yaml
environment:
  GGML_ATTACH_OPENCL: "1"          # Enable OpenCL backend
  GGML_USE_VULKAN: "0"             # Disable Vulkan completely
  LD_LIBRARY_PATH: "/vendor/lib64:/usr/lib/aarch64-linux-gnu"  # CRITICAL FIX
volumes:
  - /vendor/lib64:/vendor/lib64:ro  # Mount vendor OpenCL driver libs
  - /usr/lib/aarch64-linux-gnu/libOpenCL.so.1:/usr/lib/aarch64-linux-gnu/libOpenCL.so.1:ro
```

### 2. Mount Vendor OpenCL Libraries

**Key Insight** (from llama.cpp Discussion #11872):
> "In fact, I have enabled opencl. `LD_LIBRARY_PATH=/vendor/lib64:$PREFIX/lib` I need to set PATH to make llama.cpp use the system driver."

**Why This Works**:
- Android/Linux systems store vendor-specific GPU drivers in `/vendor/lib64/`
- Containers need **explicit mount** + `LD_LIBRARY_PATH` to see these libraries
- OpenCL ICD loader (`libOpenCL.so`) searches `LD_LIBRARY_PATH` for platform-specific implementations

### 3. Verified Configuration

**Model Quantization** (MUST be Q4_0, not Q4_K):
```bash
# ✅ SUPPORTED for OpenCL offload:
- Q4_0 (optimized for Adreno with repacking)
- Q6_K
- F16, F32

# ❌ NOT SUPPORTED (runs on CPU):
- Q4_K, Q5_K, Q8_0 (any K-quant or I-quant)
```

**Worker Environment Variables** (post-fix):
```env
GGML_ATTACH_OPENCL=1
GGML_USE_VULKAN=0
LD_LIBRARY_PATH=/vendor/lib64:/usr/lib/aarch64-linux-gnu
```

## Testing & Validation

### Expected Log Output (After Fix)

**Successful OpenCL Attachment**:
```
ggml_opencl: selecting platform: 'QUALCOMM Snapdragon(TM)'
ggml_opencl: selecting device: 'QUALCOMM Adreno(TM) X1-85'
ggml_opencl: OpenCL driver: OpenCL 3.0 QUALCOMM build: ...
ggml_opencl: vector subgroup broadcast support: false
ggml_opencl: device FP16 support: true
ggml_opencl: using kernels optimized for Adreno (GGML_OPENCL_USE_ADRENO_KERNELS)
```

**Successful Layer Offload** (target):
```
load_tensors: layer 0 assigned to device OpenCL0, is_swa = 0
load_tensors: layer 1 assigned to device OpenCL0, is_swa = 0
...
load_tensors: offloaded 23/23 layers to GPU  ← SUCCESS!
```

**Performance Benchmark** (Snapdragon 8 Gen 3 reference, from llama.cpp PR #10693):
```
Model: Qwen2.5-7B Q4_0
- Prompt eval (pp128): ~85 tokens/sec (GPU)
- Token gen (tg16): ~6 tokens/sec (GPU)
- CPU baseline: ~50 tokens/sec (pp128), ~10 tokens/sec (tg16)
```

### Test Commands

```bash
# 1. Restart stack with new config
./fluxibri down && sleep 2 && ./fluxibri up --non-interactive

# 2. Check worker logs for OpenCL attachment
docker logs compose-worker_micro-1 2>&1 | grep -i "opencl\|offload\|adreno"

# 3. Run inference smoke test
./fluxibri ask "Hello, test GPU offload"

# 4. Verify layer offload (should show positive count)
docker logs compose-worker_micro-1 2>&1 | grep "offloaded.*layers to GPU"
```

### Troubleshooting

**If OpenCL still shows "platform IDs not available"**:

1. **Check vendor lib mount**:
   ```bash
   docker exec compose-worker_micro-1 ls -la /vendor/lib64/libOpenCL*
   # Should show libOpenCL.so or similar vendor driver
   ```

2. **Verify LD_LIBRARY_PATH inside container**:
   ```bash
   docker exec compose-worker_micro-1 env | grep LD_LIBRARY_PATH
   # Should show: /vendor/lib64:/usr/lib/aarch64-linux-gnu
   ```

3. **Check if /vendor/lib64 exists on host**:
   ```bash
   ls -la /vendor/lib64/
   # If empty or missing, OpenCL may be in different path:
   # Try: /system/vendor/lib64/ or /opt/qualcomm/opencl/
   ```

4. **Alternative: Use Android NDK Build** (as workaround):
   - Build llama.cpp natively with Android NDK (not Termux clang)
   - Push binary to `/data/local/tmp/` and run via `adb shell`
   - See llama.cpp PR #10693 build instructions

## Performance Optimization Tips

### Thread Count (CRITICAL)

**DO NOT use all cores** on Snapdragon chips:
```yaml
# ❌ BAD (includes slow efficiency cores):
LLAMA_BATCH_SIZE: "2048"
# No explicit thread limit → uses all 8 cores (Gen 3)

# ✅ GOOD (only performance cores):
# Set via CLI: -t 4 or -t 6
# Or in environment: LLAMA_NUM_THREADS=4
```

**Rationale** (from llama.cpp PR #10693 discussion):
> "Using all 8 cores for compute intensive workload on Snapdragon Gen 3 is not a good idea. Two of the cores are Efficiency cores and will only slow things down. You'll be much better off running with `-t 6` or `-t 4`."

### Flash Attention (NOT SUPPORTED)

```yaml
# ❌ DO NOT USE -fa flag with OpenCL offload
# Flash Attention runs on CPU when layers offloaded to OpenCL
# This causes massive slowdown
```

### Layer Offload Strategy

**For small models (1-3B)**:
```bash
# Offload ALL layers (best latency for small models)
-ngl 99
```

**For large models (7B+)**:
```bash
# Benchmark optimal split (may be faster with partial offload):
# Test: -ngl 0 (CPU), -ngl 20, -ngl 30, -ngl 99 (full GPU)
# Some users report FASTER token gen with CPU on large models
```

## References

- **llama.cpp PR #10693**: [Introducing experimental OpenCL backend with support for Qualcomm Adreno GPUs](https://github.com/ggml-org/llama.cpp/pull/10693)
  - OpenCL backend implementation and best practices
  - Performance benchmarks for Snapdragon Gen 3, 8 Elite, X-Elite
  - Supported quantization formats and features
  
- **llama.cpp Discussion #11872**: [ggml_opencl: platform IDs not available](https://github.com/ggml-org/llama.cpp/discussions/11872)
  - Solution: `LD_LIBRARY_PATH=/vendor/lib64` fix
  - Android Termux build troubleshooting

- **Related Issues**:
  - Issue #12139: Vulkan on Adreno GPU issues
  - PR #15800: Vulkan mul_mat variant for embedded GPUs (work in progress)

## Changelog

**2025-10-17**: Initial troubleshooting and fix implementation
- Disabled Vulkan (`GGML_USE_VULKAN=0`)
- Enabled OpenCL-only mode (`GGML_ATTACH_OPENCL=1`)
- Mounted `/vendor/lib64` with `LD_LIBRARY_PATH` fix
- Updated all three worker services (micro/small/big)
- Documented best practices from upstream llama.cpp community

## Next Steps

1. **Validate Fix**: Restart stack and check worker logs for:
   - `ggml_opencl: selecting platform: 'QUALCOMM Snapdragon(TM)'`
   - `offloaded X/Y layers to GPU` with X > 0

2. **Performance Benchmark**: Compare tokens/sec before/after:
   - Baseline (CPU): ~5 tokens/sec
   - Target (GPU): ~10-20 tokens/sec (depending on model size)

3. **Optimize Thread Count**: Test `-t 4` vs `-t 6` for best throughput

4. **Layer Offload Tuning**: For 7B models, test partial offload (`-ngl 20`) vs full (`-ngl 99`)

5. **Monitor Stability**: Watch for:
   - Memory errors (reduce `-ngl` if crashes occur)
   - Garbled output (indicates offload failure, check logs)
   - Temperature/throttling (GPU workload may trigger thermal limits)
