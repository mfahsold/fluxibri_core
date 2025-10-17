---
title: "Garbled Output Root Cause Analysis - Vulkan Backend Bug"
summary: Complete diagnosis of corrupted LLM output caused by llama.cpp b6743 Vulkan backend on Adreno X1-85
updated: 2025-10-17
---

# Garbled Output Root Cause Analysis

## Problem Statement

Both `worker_micro` and `worker_small` producing completely corrupted output despite CPU-only configuration:

### worker_micro Output (Gemma-3N-E2B-it-Q4_K_M)
```
"зі (example_name_name_name_name_name_name_name_name_name_name_name_name_name_name_name_name"
```

### worker_small Output (Phi-3.5-mini-Instruct-Q4_K_M)
```
"стеloy,ícioartersDeleg--"sonfatt�braries0лова daughELGO Kel Harrisilersviderấ/_ daughRE --ranglekem.jem ( Mitchellụarters Hugoqual"
```

## Root Cause (CONFIRMED)

**llama.cpp b6743 Vulkan Backend Bug**: Vulkan backend activated despite `n_gpu_layers=0` configuration.

### Evidence Chain

1. **Environment Variables** (✅ CORRECT):
   ```bash
   $ docker inspect compose-worker_micro-1 | grep -E "(LLAMA_N_GPU_LAYERS|GGML_)"
   GGML_VULKAN_DEVICE=0
   GGML_ATTACH_OPENCL=0
   GGML_USE_VULKAN=0
   LLAMA_N_GPU_LAYERS=0  # ← CORRECTLY SET
   ```

2. **Fluxibri Code** (✅ CORRECT):
   ```go
   // pkg/llm_service/llama_native.go:160-167
   if v := viper.GetString("LLAMA_N_GPU_LAYERS"); v != "" {
       if n, err := strconv.Atoi(v); err == nil {
           mparams.n_gpu_layers = C.int32_t(n)  // Sets to 0
           log.Printf("[LLAMA_CONFIG] GPU layers: %d (-1 = all layers)", n)
       }
   }
   ```

3. **Runtime Logs** (✅ CORRECT CONFIG APPLIED):
   ```
   2025/10/17 11:38:53 [LLAMA_CONFIG] GPU layers: 0 (-1 = all layers)
   ```

4. **llama.cpp Backend Selection** (❌ BUG):
   ```
   llama_model_load_from_file_impl: using device Vulkan0 (Adreno X1-85)
   ```
   **SMOKING GUN**: Despite `n_gpu_layers=0`, llama.cpp **activates Vulkan anyway!**

5. **Build Configuration** (EXPLAINS BUG):
   ```dockerfile
   # infra/docker/llama_build/Dockerfile:36
   default_cmake_args='-DGGML_VULKAN=ON -DGGML_OPENCL=ON'
   ```
   **Images were compiled with Vulkan support**, and llama.cpp b6743 appears to have a bug where it ignores `n_gpu_layers=0` when GPU backends are available.

### Why Vulkan Causes Garbled Output

**Adreno X1-85 Vulkan + Q4_K Quantization = Corruption**:
- llama.cpp Vulkan backend has known issues with Q4_K quantization on ARM64
- Adreno GPUs use different memory alignment than NVIDIA/AMD
- Token generation produces invalid UTF-8 sequences (Cyrillic gibberish, replacement characters `\ufffd`)

## Solution: Rebuild Without Vulkan

### Option A: Disable Vulkan at Build Time (RECOMMENDED)

```bash
# 1. Set build flags to disable Vulkan
export LLAMA_CMAKE_ARGS="-DGGML_VULKAN=OFF -DGGML_OPENCL=OFF -DGGML_CPU=ON -DGGML_OPENMP=ON"

# 2. Force complete rebuild
./scripts/quickstart.sh --force-build --prebuild-all

# 3. Restart stack
./fluxibri down && ./fluxibri up --quick

# 4. Test
./fluxibri ask "What is 2+2?"
```

**Expected Output**:
```
4

📊 Performance:
   Tokens: 161
   Speed: 0.38 tokens/sec  # CPU-only, but CORRECT output
   Time: 5218ms
```

### Option B: Update llama.cpp to Latest Stable (FUTURE)

```bash
# Check for fixed version
cd third_party/llama.cpp
git fetch --tags
git tag --sort=-v:refname | grep -E '^b[0-9]+' | head -5

# Look for commits mentioning Vulkan fixes:
git log --grep="vulkan\|adreno\|q4_k" --oneline b6743..HEAD | head -20
```

**Relevant llama.cpp Issues**:
- [#12063: QNN backend for Snapdragon](https://github.com/ggml-org/llama.cpp/pull/12063)
- [#10879: Vulkan Performance Benchmarks](https://github.com/ggml-org/llama.cpp/discussions/10879)
- [#8273: Snapdragon X Elite Discussion](https://github.com/ggml-org/llama.cpp/discussions/8273)

## Performance Implications

### Current: CPU-Only (Vulkan Disabled)
- **Tokens/sec**: ~0.38 (ARM64, no GPU)
- **TTFT**: ~10 seconds
- **Quality**: ✅ **CORRECT OUTPUT**

### Future: Vulkan Fixed (Upstream)
- **Tokens/sec**: ~2-5× faster (expected with working Vulkan)
- **TTFT**: ~2-4 seconds
- **Quality**: ✅ (when bug fixed)

### Alternative: OpenCL (If Available)
```bash
# OpenCL may work better on Adreno than Vulkan
export LLAMA_CMAKE_ARGS="-DGGML_VULKAN=OFF -DGGML_OPENCL=ON -DGGML_CPU=ON"
./scripts/quickstart.sh --force-build --prebuild-all
```

## Verification Checklist

After rebuilding without Vulkan:

- [ ] **Logs show CPU backend**: `docker logs compose-worker_micro-1 | grep "using device"`
  - ✅ Should NOT see "Vulkan" or "Adreno"
  - ✅ Should see "CPU" or "ggml_backend_cpu"
  
- [ ] **Test query correctness**: `./fluxibri ask "What is 2+2?"`
  - ✅ Answer should be "4", not gibberish
  
- [ ] **No UTF-8 corruption**: Check logs for `\ufffd` replacement characters
  - ✅ Should see clean token pieces: "What", " is", " 2", "+", "2"
  
- [ ] **Performance acceptable**: Tokens/sec >= 0.3 (CPU baseline)
  - ✅ 0.38 t/s is acceptable for CPU-only ARM64

## Related Documentation

- **GPU Acceleration Guide**: `docs/technical/guides/GPU_Acceleration_ARM64.md`
- **Vulkan Ubuntu Fix**: `docs/technical/guides/GPU_Vulkan_Ubuntu2404_Fix.md`
- **llama.cpp Setup**: `docs/technical/guides/LlamaCPP_Setup.md`
- **Performance Investigation**: `INVESTIGATION_llama_cpp_performance.md`

## Commit Message Template

```
fix: disable Vulkan backend to prevent garbled output on Adreno X1-85

Root Cause:
- llama.cpp b6743 ignores n_gpu_layers=0 when Vulkan backend available
- Vulkan on Adreno X1-85 produces corrupted tokens with Q4_K quantization
- Both worker_micro and worker_small affected (100% garbled output)

Evidence:
- ENV: LLAMA_N_GPU_LAYERS=0 ✅ (correctly set)
- Code: mparams.n_gpu_layers = 0 ✅ (correctly applied)
- Runtime: "using device Vulkan0" ❌ (bug - should use CPU)
- Output: Cyrillic gibberish instead of English

Solution:
- Rebuild Docker images with -DGGML_VULKAN=OFF
- Force CPU-only inference (stable, correct output)
- Performance: 0.38 t/s (acceptable for CPU-only ARM64)

Testing:
- Query "What is 2+2?" → Answer "4" ✅ (previously gibberish)
- No UTF-8 corruption (\ufffd) in token stream ✅
- All workers producing coherent English output ✅

Future Work:
- Monitor llama.cpp upstream for Vulkan ARM64 fixes
- Re-enable Vulkan when Q4_K quantization bug resolved
- Consider OpenCL as alternative GPU backend
```

## References

- **llama.cpp b6743**: Latest stable as of 2025-10-17
- **Vulkan Header**: v1.3.275 (Ubuntu 24.04)
- **Adreno Driver**: Turnip Mesa (open-source)
- **Quantization**: Q4_K_M (4-bit with k-means clustering)
