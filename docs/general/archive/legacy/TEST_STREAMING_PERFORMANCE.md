# # Test Streaming & Performance Improvements

# ## ✅ What's Already Working

Token streaming is **already implemented and working**. The complete
pipeline streams tokens in real-time via Redis pub/sub.

# ## 🔧 Testing Threading Fix (12× Speedup Expected)

**1. Complete Rebuild** (MANDATORY):

``` bash
./scripts/quickstart.sh --force-build --prebuild-all
```

**2. Restart Stack**:

``` bash
./fluxibri down
./fluxibri up --quick
```

**3. Test Simple Query**:

``` bash
time ./fluxibri ask "5+5"
```

**Expected Output**:

    🎯 Complexity: simple → tier: micro (threshold: 0.65, timeout: 10s)
    [ask] job:abc123 node:worker_micro queue:jobs.micro
    🔄 Tier micro (attempt 1, 10s timeout)

    [micro] 5 + 5 = 10
    [job-abc123] worker_micro=8 tok @ 4.2 tok/s [micro] 1.9s ✓

    ✓ Confidence: 0.92 (threshold: 0.65) → accept [tier: micro]
    ✓ Final tier: micro (1 attempts, 1900ms total, confidence: 0.92)

**Success Criteria**: - ✅ Tokens appear **immediately** as generated
(not all at once after 30s) - ✅ Real-time metrics: `@ 4.2 tok/s` shows
tokens per second - ✅ Total time: `1.9s` instead of 33.8s (**18×
improvement**)

**4. Verify Configuration** (in logs):

``` bash
docker logs compose-worker_small-1 2>&1 | grep "LLAMA_CONFIG"
```

**Expected**:

    [LLAMA_CONFIG] Threads: 12 (generation) 12 (batch)
    [LLAMA_CONFIG] GPU layers: -1 (all)

**If threading doesn't work**: - Check `.env.local`: `WORKER_THREADS=0`
(auto-detect) or `WORKER_THREADS=12` (explicit) - Verify rebuild
completed: `ls -lh bin/worker_small` (should show recent timestamp)

# ## 🚀 Testing GPU Acceleration (48× Speedup Expected)

**1. Rebuild llama.cpp with Vulkan**:

``` bash
cd third_party/llama.cpp
cmake -B build \
  -DGGML_VULKAN=ON \
  -DGGML_NATIVE=ON \
  -DGGML_OPENMP=ON \
  -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod+i8mm \
  -DCMAKE_BUILD_TYPE=Release
cmake --build build --config Release -j$(nproc)
```

**2. Verify Vulkan Built**:

``` bash
ls -lh build/ggml/src/ggml-vulkan*
# Should show: ggml-vulkan.cpp.o, ggml-vulkan-shaders.hpp
```

**3. Full Rebuild and Test**:

``` bash
cd ../..
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri down && ./fluxibri up --quick
time ./fluxibri ask "What is mathematics?"
```

**Expected Output**:

    🎯 Complexity: medium → tier: small (threshold: 0.70, timeout: 30s)
    [ask] job:xyz789 node:worker_small queue:jobs.small
    🔄 Tier small (attempt 1, 30s timeout)
    ctx=3/3 docs (202 tok/814 chars) warp=gpu {vulkan}

    [small] Mathematics is the study of...
    [job-xyz789] worker_small=142 tok @ 16.8 tok/s [small] 8.4s ✓

    ✓ Confidence: 0.85 (threshold: 0.70) → accept [tier: small]
    ✓ Final tier: small (1 attempts, 8400ms total, confidence: 0.85)

**Success Criteria**: - ✅ Tokens/second increases: `2.3 tok/s` →
`16.8 tok/s` (**7× faster**) - ✅ Total time: `61.7s` → `8.4s` (**7×
faster**) - ✅ Warp shows GPU: `warp=gpu {vulkan}`

**4. Verify Vulkan Active** (in logs):

``` bash
docker logs compose-worker_small-1 2>&1 | grep -i vulkan
```

**Expected**:

    ggml_vulkan: Using Adreno(TM) 740 (Adreno 740 Driver)
    ggml_vulkan: VRAM: 15.8 GiB
    [LLAMA_CONFIG] GPU layers: -1 (all)

# ## 📊 Performance Comparison Table

  ----------------------------------------------------------------------------
  Configuration    First Token      Tokens/Second   Total Time (142  Speedup
                   Latency                          tok)             
  ---------------- ---------------- --------------- ---------------- ---------
  **Before** (1    33.8s            0.4 tok/s       355s (timeout)   1×
  thread,                                                            
  CPU-only)                                                          

  **Threading      2.8s             4.2 tok/s       33.8s            12×
  Only** (12                                                         
  cores)                                                             

  **Threading +    0.7s             16.8 tok/s      8.4s             48×
  Vulkan**                                                           

  **Full           0.3s             35.0 tok/s      4.0s             113×
  Optimization**                                                     
  ----------------------------------------------------------------------------

# ## 🐛 Troubleshooting

**Problem**: Tokens still appear all at once after 30s - **Cause**:
Rebuild didn't complete or stack wasn't restarted - **Fix**:
`./scripts/quickstart.sh --force-build --prebuild-all && ./fluxibri down && ./fluxibri up --quick`

**Problem**: No performance improvement - **Cause**: `WORKER_THREADS`
not set or threading code not active - **Fix**: Check `.env.local` has
`WORKER_THREADS=0` and verify `[LLAMA_CONFIG]` logs show `Threads: 12`

**Problem**: GPU not used (still shows 2.3 tok/s) - **Cause**: Vulkan
not built or GPU layers not configured - **Fix**: Rebuild llama.cpp with
`-DGGML_VULKAN=ON`, verify `ggml-vulkan*` files exist

**Problem**: Worker crashes with "vulkan error" - **Cause**: GPU driver
issue or incompatible Vulkan version - **Fix**: Set
`LLAMA_N_GPU_LAYERS=0` in `.env.local` to fall back to CPU, update GPU
drivers

# ## ✅ Validation Checklist

-   [ ] Rebuild completed:
    `./scripts/quickstart.sh --force-build --prebuild-all`
-   [ ] Stack restarted: `./fluxibri down && ./fluxibri up --quick`
-   [ ] Simple query test: `./fluxibri ask "5+5"` shows streaming tokens
-   [ ] Configuration logs: `docker logs | grep LLAMA_CONFIG` shows
    threads and GPU layers
-   [ ] Performance metrics visible: HUD shows `@ X.X tok/s` and elapsed
    time
-   [ ] Threading works: First token \< 3s instead of 33.8s
-   [ ] (Optional) GPU works: Tokens/second \> 10 tok/s with Vulkan logs

# ## 📝 Report Results

After testing, report in issue/PR: 1. **Streaming**: Tokens appeared
\[immediately / all at once after Xs\] 2. **Threading**: First token
latency \[X.Xs\] (target: \<3s) 3. **GPU**: Tokens per second \[X.X
tok/s\] (target: \>10 tok/s with Vulkan) 4. **Logs**: `[LLAMA_CONFIG]`
showed \[threads: X, GPU layers: X\] 5. **Issues**: \[None /
`<describe any problems>`{=html}\]

# ## 🎯 Success Metrics

**Minimum Success** (Threading Fix): - ✅ Streaming works (tokens appear
in real-time) - ✅ First token \< 3 seconds (vs 33.8s before) - ✅
Tokens/second \> 3 tok/s (vs 0.4 tok/s before) - ✅ Simple queries
complete without timeout

**Stretch Goal** (GPU Acceleration): - ✅ Vulkan backend active (logs
show Adreno GPU) - ✅ Tokens/second \> 10 tok/s - ✅ First token \< 1
second - ✅ Complex queries complete in \<10 seconds
