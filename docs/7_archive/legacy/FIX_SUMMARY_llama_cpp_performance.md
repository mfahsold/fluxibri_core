# # Performance Fix Summary

**Issue**: First token latency of 33.8 seconds (expected: \<2 seconds)
**Root Cause**: Missing threading and GPU configuration in llama.cpp CGO
backend **Status**: ✅ **FIXES IMPLEMENTED** - Ready for testing

------------------------------------------------------------------------

# # What Was Fixed

# ## 1. Threading Configuration ✅ IMPLEMENTED

**Problem**: llama.cpp defaulted to **single-threaded** inference
**Fix**: Configure `n_threads` and `n_threads_batch` from
`WORKER_THREADS` env var

**Code Changes** (`pkg/llm_service/llama_native.go:175-183`):

``` go
// CRITICAL FIX: Multi-threading configuration
nThreads := runtime.NumCPU() // Default: use all available CPU cores
if v := viper.GetString("WORKER_THREADS"); v != "" && v != "0" {
    if n, err := strconv.Atoi(v); err == nil && n > 0 {
        nThreads = n
    }
}
cparams.n_threads = C.int32_t(nThreads)
cparams.n_threads_batch = C.int32_t(nThreads)
log.Printf("[LLAMA_CONFIG] Threads: %d", nThreads)
```

**Expected Impact**: **12× speedup** (33.8s → 2.8s) on 12-core ARM64

------------------------------------------------------------------------

# ## 2. GPU Acceleration ✅ IMPLEMENTED

**Problem**: llama.cpp defaulted to **CPU-only** (no GPU offloading)
**Fix**: Configure `n_gpu_layers` from `LLAMA_N_GPU_LAYERS` env var
(default: -1 = all layers)

**Code Changes** (`pkg/llm_service/llama_native.go:134-150`):

``` go
// CRITICAL FIX: GPU offloading configuration
if v := viper.GetString("LLAMA_N_GPU_LAYERS"); v != "" {
    if n, err := strconv.Atoi(v); err == nil {
        mparams.n_gpu_layers = C.int32_t(n)
        log.Printf("[LLAMA_CONFIG] GPU layers: %d", n)
    }
} else {
    // Default: offload all layers to GPU
    mparams.n_gpu_layers = -1
    log.Printf("[LLAMA_CONFIG] GPU layers: -1 (all)")
}
mparams.main_gpu = 0  // Use first GPU device
```

**Expected Impact**: **2-5× additional speedup** (2.8s → 0.7s) with
Vulkan/OpenCL GPU

**NOTE**: Requires llama.cpp rebuilt with Vulkan or OpenCL support:

``` bash
cd third_party/llama.cpp
cmake -B build -DGGML_VULKAN=ON -DCMAKE_BUILD_TYPE=Release
cmake --build build --config Release
```

------------------------------------------------------------------------

# ## 3. Optional Optimizations (Commented Out)

**Flash Attention**: Commented out (not available in current llama.cpp
version)

``` go
// cparams.flash_attn = C.bool(true)  // Enable when llama.cpp supports it
```

**RoPE Scaling**: Implemented for context extension

``` go
if v := viper.GetFloat64("LLAMA_ROPE_FREQ_BASE"); v > 0 {
    cparams.rope_freq_base = C.float(v)
}
if v := viper.GetFloat64("LLAMA_ROPE_FREQ_SCALE"); v > 0 {
    cparams.rope_freq_scale = C.float(v)
}
```

------------------------------------------------------------------------

# # Environment Variables

# ## Added to `.env` (defaults for all deployments)

``` bash
# GPU Acceleration (default: offload all layers)
LLAMA_N_GPU_LAYERS=-1  # -1 = all layers, 0 = CPU-only, >0 = specific layer count

# Threading (already exists, now actually used!)
WORKER_THREADS=0  # 0 = auto-detect (uses all CPU cores)

# Optional: RoPE scaling for context extension
# LLAMA_ROPE_FREQ_BASE=10000.0
# LLAMA_ROPE_FREQ_SCALE=1.0
```

# ## No Changes Needed to `.env.local`

Your existing `WORKER_THREADS=0` will now work correctly (auto-detects
12 cores).

------------------------------------------------------------------------

# # Testing Plan

# ## Test 1: Threading Fix (IMMEDIATE)

``` bash
# Current config should work immediately (WORKER_THREADS=0 → auto-detect)
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri down && ./fluxibri up --quick

# Test simple query
time ./fluxibri ask "5+5"

# Expected: ~2.8s first token (12× faster than 33.8s)
# Verify: docker logs compose-worker_small-1 | grep "LLAMA_CONFIG.*Threads"
# Should see: "Threads: 12 (generation) 12 (batch)"
```

# ## Test 2: GPU Acceleration (REQUIRES REBUILD)

``` bash
# 1. Rebuild llama.cpp with Vulkan
cd third_party/llama.cpp
cmake -B build \
  -DGGML_VULKAN=ON \
  -DGGML_NATIVE=ON \
  -DGGML_OPENMP=ON \
  -DCMAKE_BUILD_TYPE=Release
cmake --build build --config Release
cd ../..

# 2. Verify Vulkan libraries built
ls -lh third_party/llama.cpp/build/ggml/src/ggml-vulkan*

# 3. Full rebuild
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri down && ./fluxibri up --quick

# 4. Test with GPU
time ./fluxibri ask "What is mathematics?"

# Expected: ~0.7s first token (48× faster than 33.8s)
# Verify: docker logs compose-worker_small-1 | grep -i "vulkan\|gpu"
# Should see: "ggml_vulkan: Using Adreno..." or similar
```

------------------------------------------------------------------------

# # Performance Projections

  ------------------------------------------------------------------------
  Configuration       First Token Latency        Speedup      Status
  ------------------- -------------------------- ------------ ------------
  **Current           33.8s                      1×           ❌ SLOW
  (broken)**                                     (baseline)   

  **Threading only**  2.8s                       12×          ✅ READY TO
                                                              TEST

  **Threading +       0.7s                       48×          ⏳ Needs
  Vulkan GPU**                                                llama.cpp
                                                              rebuild

  **Full              0.3-0.4s                   84-113×      ⏳ Future
  optimization**                                              (Flash
                                                              Attention,
                                                              ARM opts)
  ------------------------------------------------------------------------

------------------------------------------------------------------------

# # Compilation Status

✅ **All fixes compile successfully**

``` bash
$ go build -tags llama -o /tmp/test_llama_fixes ./pkg/llm_service
# Success - no errors
```

------------------------------------------------------------------------

# # Next Steps

1.  **IMMEDIATE** - Test threading fix:

    ``` bash
    ./scripts/quickstart.sh --force-build --prebuild-all
    ./fluxibri down && ./fluxibri up --quick
    time ./fluxibri ask "5+5"
    ```

2.  **HIGH PRIORITY** - Rebuild llama.cpp with Vulkan:

    ``` bash
    cd third_party/llama.cpp
    cmake -B build -DGGML_VULKAN=ON -DCMAKE_BUILD_TYPE=Release
    cmake --build build --config Release
    ```

3.  **VALIDATE** - Check logs for configuration:

    ``` bash
    docker logs compose-worker_small-1 2>&1 | grep "LLAMA_CONFIG"
# Should see: Threads, GPU layers configuration
    ```

4.  **DOCUMENT** - Update CHANGELOG.md with performance improvements

------------------------------------------------------------------------

# # Files Changed

1.  **pkg/llm_service/llama_native.go** (3 sections):
    - Lines 35-48: Added `runtime` import
    - Lines 134-150: GPU configuration (n_gpu_layers, main_gpu)
    - Lines 175-200: Threading configuration (n_threads,
        n_threads_batch, RoPE)
2.  **INVESTIGATION_llama_cpp_performance.md** (NEW):
    - Complete root cause analysis
    - Best practices research
    - Performance projections
3.  **FIX_SUMMARY_llama_cpp_performance.md** (THIS FILE):
    - Implementation summary
    - Testing instructions

------------------------------------------------------------------------

# # Research References

1.  llama.cpp build documentation:
    https://github.com/ggml-org/llama.cpp/blob/master/docs/build.md
2.  Vulkan backend guide:
    https://github.com/ggml-org/llama.cpp/blob/master/docs/backend/VULKAN.md
3.  Community performance discussions:
    https://github.com/ggml-org/llama.cpp/discussions/2094

------------------------------------------------------------------------

# # Success Criteria

-   ✅ Code compiles without errors
-   ⏳ Threading test: First token \< 3s (12× improvement)
-   ⏳ GPU test: First token \< 1s (33× improvement)
-   ⏳ Logs show correct thread count (12 threads)
-   ⏳ Logs show GPU offloading (if Vulkan enabled)
-   ⏳ Deep pipeline logging shows improved metrics

------------------------------------------------------------------------

# # Conclusion

**ROOT CAUSE**: Missing threading (`n_threads`) and GPU (`n_gpu_layers`)
configuration in llama.cpp CGO backend.

**FIXES IMPLEMENTED**: 1. ✅ Threading: Auto-detect CPU cores, configure
n_threads 2. ✅ GPU: Default to -1 (all layers), configurable via
LLAMA_N_GPU_LAYERS 3. ✅ Logging: Added configuration logging for
debugging

**ESTIMATED IMPROVEMENT**: - Threading only: **12× faster** (33.8s →
2.8s) - READY NOW - Threading + GPU: **48× faster** (33.8s → 0.7s) -
Needs Vulkan rebuild

**STATUS**: Ready for testing. Threading fix should work immediately.
