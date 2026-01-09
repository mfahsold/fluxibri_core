---
title: "ARM64 CPU-Only Performance Tuning Guide"
updated: 2026-01-09
---

# ARM64 CPU-Only Performance Tuning Guide

# # Overview

This guide provides optimization strategies for running Fluxibri on
**ARM64 systems** (Raspberry Pi, Apple Silicon, Qualcomm Snapdragon)
using **llama.cpp CGO bindings** with **CPU-only inference** (no GPU
acceleration).

**Target Audience**: Users experiencing slow inference (\>20s
first-token latency) or cascade timeouts on ARM64 hardware.

**Prerequisites**: - ARM64 Linux/macOS system - llama.cpp CGO backend
(`FLUXIBRI_BACKEND=llama.cpp`) - CPU-only inference (no
Vulkan/OpenCL/CUDA) - Persistent Docker workers (models stay warm in
RAM)

------------------------------------------------------------------------

# # Performance Baseline (Reference Hardware)

**Test System**: ARM64, 16GB RAM, NVMe SSD, llama.cpp CGO **Model**:
gemma-3n-E2B-it-Q4_K_M (2.8GB) **Measured Performance**: - **Prompt
processing**: \~40 tokens/sec (799-token prompt = 20s) - **Token
generation**: \~2.34 tokens/sec - **First-token latency**: 20-25s (cold
prompt) → 8-10s (optimized) - **Model loading**: 4s (already in RAM,
negligible after first query)

------------------------------------------------------------------------

# # Critical Configuration Changes

# ## 1. **Timeout Configuration** (HIGHEST PRIORITY)

**Problem**: Default timeouts are optimized for x86_64 with GPU
acceleration (60-120s). ARM64 CPU-only systems need longer timeouts to
avoid cascade failures.

**Solution**: Use explicit timeout overrides in `.env.local`:

``` bash
# DRY principle: Explicit timeout configuration (bypasses calculation)
COMPLEXITY_SIMPLE_TIMEOUT_SEC=25    # Simple queries (math, FAQ)
COMPLEXITY_MEDIUM_TIMEOUT_SEC=25    # Medium queries (RAG, summaries)
COMPLEXITY_COMPLEX_TIMEOUT_SEC=25   # Complex queries (reasoning)
WORKER_COLD_START_BUFFER_SEC=0      # Disable (model stays warm)
INFERENCE_TOKENS_PER_SECOND=2.34    # Measured TPS for ARM64 llama.cpp CGO
```

**Impact**: Prevents "cascade timeout at big tier" errors

**Validation**:
`docker logs compose-orchestrator-1 | grep TIMEOUT_CALCULATION`

------------------------------------------------------------------------

# ## 2. **Reduce Context Overhead** (HIGH IMPACT)

**Problem**: Default configuration retrieves 8 documents + 6-10 web
snippets per query = **800+ tokens of context overhead** = 50% slower
first-token.

**Solution**: Minimize context for simple queries:

``` bash
# Context Retrieval (optimized for speed)
CTX_TOP_K=3  # Reduced from 8 → 3 (saves ~500 tokens, 30% faster)

# Web Research (optimized for ARM64 CPU-only inference)
WEB_RESEARCH_MAX_SNIPPETS=3         # Reduced from 6 → 3 (saves ~800 tokens, 50% faster)
PLANNER_COVERAGE_STOP=0.5           # Increased from 0.1 → 0.5 (less aggressive triggering)
```

**Impact**: - **Prompt size**: 799 tokens → \~300 tokens (62%
reduction) - **First-token latency**: 20s → 8-10s (60% faster)

**Trade-off**: Lower retrieval recall for simple queries (acceptable for
FAQ/math)

------------------------------------------------------------------------

# ## 3. **Fast Reranking Provider** (MEDIUM IMPACT)

**Problem**: `llama-server` reranking requires running a separate HTTP
server + model loading overhead.

**Solution**: Use RRF (Reciprocal Rank Fusion) for fast, model-free
reranking:

``` bash
RERANK_ENABLE=1
RERANK_PROVIDER="rrf"  # Changed from llama-server → rrf (no model needed)
```

**Impact**: Saves \~50-100ms per query (no model loading)

**Alternative**: Use `overlap` provider for lightweight token-based
reranking

------------------------------------------------------------------------

# ## 4. **Enable Token Streaming** (UX FIX)

**Problem**: Workers generate tokens but CLI doesn't display them in
real-time (poor UX).

**Solution**: Enable streaming in `.env.local`:

``` bash
WORKER_ENABLE_STREAMING=1  # Enable real-time token streaming to CLI
STREAM_STOP_SEQUENCES="<end_of_turn>"  # Model-specific stop sequence
```

**Impact**: **Tokens stream to terminal as model generates** (no
performance change, UX improvement)

**Validation**: `./fluxibri ask "Hello" | grep -v "^{"` should show
tokens appearing incrementally

------------------------------------------------------------------------

# ## 5. **Unlimit CPU Threads** (PERFORMANCE GAIN)

**Problem**: Default 6 threads underutilizes modern ARM CPUs (12+ cores
on Snapdragon X Elite, Apple M3).

**Solution**: Auto-detect all available cores:

``` bash
WORKER_THREADS=0  # 0 = use all available CPUs (unlimit CPU load)
```

**Impact**: 20-30% faster generation on high-core-count systems (6 cores
→ 12 cores = \~1.5× speedup)

**Note**: May increase power consumption. Monitor thermals on
passively-cooled systems (Raspberry Pi).

------------------------------------------------------------------------

# ## 6. **Optimize Warp-Core Retrieval** (ADVANCED)

**Problem**: Conservative Warp-Core settings prioritize recall over
speed.

**Solution**: Tune for faster queries with acceptable quality loss:

``` bash
WARP_TAU_ALPHA=0.5            # Increased from 0.3 → 0.5 (more aggressive adaptation)
WARP_REFINE_THRESHOLD=0.8     # Increased from 0.7 → 0.8 (fewer refinements)
WARP_Y_INDEX_NPROBE=256       # Reduced from 512 → 256 (faster IVF search)
```

**Impact**: 10-20% faster retrieval (trade-off: slightly lower recall)

**When to use**: Production systems with quality validation, not
critical medical/legal applications

------------------------------------------------------------------------

# # Avoid Common Anti-Patterns

# ## ❌ **Setting REDIS_URL in .env.local**

**Problem**: Docker containers inherit `.env.local` overrides, breaking
service discovery.

``` bash
# .env.local (WRONG)
REDIS_URL=redis://localhost:6379/0  # Breaks Docker containers!
```

**Solution**: Remove `REDIS_URL` from `.env.local`, keep only in `.env`:

``` bash
# .env
REDIS_URL=redis://redis:6379/0  # For Docker containers

# .env.local
REDIS_HOST=localhost  # For host CLI
REDIS_PORT=6379
```

------------------------------------------------------------------------

# ## ❌ **Setting GPU Layers for llama-server**

**Problem**: `LLAMA_ARG_N_GPU_LAYERS` only applies to llama-server
Docker container, not CGO backend.

``` bash
# .env (IGNORED by CGO backend)
LLAMA_ARG_N_GPU_LAYERS=22  # Only for llama-server, not llama.cpp CGO!
```

**Solution**: Remove unused llama-server settings (cleaned up in this
guide).

------------------------------------------------------------------------

# ## ❌ **Web Research for Every Query**

**Problem**: `PLANNER_COVERAGE_STOP=0.1` triggers web research for 90%
of queries (massive context overhead).

``` bash
# .env.local (TOO AGGRESSIVE)
PLANNER_COVERAGE_STOP=0.1  # Web research triggered almost always
```

**Solution**: Increase threshold to 0.5 (only trigger when coverage
\<50%):

``` bash
PLANNER_COVERAGE_STOP=0.5  # More conservative web research
```

------------------------------------------------------------------------

# # Performance Validation

# ## Measure Your Baseline

1.  **Measure TPS** (tokens per second):

    ``` bash
    docker logs compose-worker_micro-1 2>&1 | grep "tokens_per_second" | \
      jq .tokens_per_second | awk '{sum+=$1; n++} END {print sum/n}'
    ```

    Expected: `2.0-2.5` for ARM64 CPU-only, `5-10` with GPU

2.  **Measure First-Token Latency**:

    ``` bash
    time ./fluxibri ask "What is 7 * 8?" 2>&1 | grep -v "^{" | head -1
    ```

    Expected: `8-15s` (optimized), `>20s` (unoptimized)

3.  **Check Timeout Configuration**:

    ``` bash
    docker logs compose-orchestrator-1 | grep TIMEOUT_CALCULATION | tail -1
    ```

    Expected: `timeout_sec: 25` (not 12!)

------------------------------------------------------------------------

# ## Test Suite (Validation)

``` bash
# 1. Simple math query (should complete in <15s)
./fluxibri ask "What is 15 + 27?"

# 2. Check streaming (tokens should appear incrementally)
./fluxibri ask "Count from 1 to 5" | grep -v "^{"

# 3. Verify no timeout errors
./fluxibri ask "Explain photosynthesis" 2>&1 | grep -i timeout
# Expected: no output (success)

# 4. Validate context reduction (check prompt size in logs)
docker logs compose-worker_micro-1 2>&1 | grep "prompt_length" | tail -1
# Expected: prompt_length < 400 (optimized), >700 (unoptimized)
```

------------------------------------------------------------------------

# # Hardware-Specific Optimizations

# ## Apple Silicon (M1/M2/M3)

**Enable Metal GPU acceleration** (2-5× faster):

``` bash
# Rebuild with Metal backend
export GGML_METAL=ON
./scripts/quickstart.sh --force-build --prebuild-all
```

**Expected improvement**: 2.34 tps → 10-15 tps

------------------------------------------------------------------------

# ## Qualcomm Snapdragon X Elite (Adreno GPU)

**Enable Vulkan GPU acceleration**:

``` bash
# Rebuild with Vulkan backend
export GGML_VULKAN=ON
./scripts/quickstart.sh --force-build --prebuild-all
```

**Verify Vulkan**:

``` bash
vulkaninfo | head -20  # Should show Adreno X1-85
```

**Container setup**:

-   Worker images now bundle `mesa-vulkan-drivers`; run
    `./scripts/quickstart.sh --force-build --prebuild-all` after pulling
    the latest changes so the packages are baked into the images.
-   `docker-compose.yml` exposes `/dev/dri` to every worker and sets
    `GGML_USE_VULKAN=1` so llama.cpp picks the GPU backend
    automatically. If `docker compose up` fails with a "no such file or
    directory" error, confirm the host exports `/dev/dri/renderD*` and
    that your user belongs to the `video` group.

**Expected improvement**: 2.34 tps → 5-8 tps

------------------------------------------------------------------------

# ## Raspberry Pi 4/5 (Limited RAM)

**Use smaller models**:

``` bash
# .env.local
MICRO_MODEL_PATH=/models/tinyllama/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf  # 548MB
# vs gemma-3n-E2B-it-Q4_K_M.gguf (2.8GB)
```

**Expected improvement**: 3-4× faster first-token (20s → 5-7s), lower
memory usage

------------------------------------------------------------------------

# # Troubleshooting

# ## "cascade timeout at big tier"

**Symptom**: Error after 2 minutes, no output

**Root Cause**: Default timeout (12s base + 30s cold-start = 42s) too
short for ARM64 CPU-only

**Fix**: Set `COMPLEXITY_SIMPLE_TIMEOUT_SEC=25` in `.env.local` (see
Section 1)

------------------------------------------------------------------------

# ## "No streaming output"

**Symptom**: Tokens don't appear until query completes

**Root Cause**: `WORKER_ENABLE_STREAMING` not set

**Fix**: Add `WORKER_ENABLE_STREAMING=1` to `.env.local` (see Section 4)

------------------------------------------------------------------------

# ## "Prompt too long (\>1000 tokens)"

**Symptom**: Slow first-token (\>30s), logs show `prompt_length: 800+`

**Root Cause**: Too many context documents + web research snippets

**Fix**: Reduce `CTX_TOP_K` and `WEB_RESEARCH_MAX_SNIPPETS` (see Section
2)

------------------------------------------------------------------------

# # Migration Checklist

-   [ ] Backup current `.env.local`: `cp .env.local .env.local.backup`
-   [ ] Apply timeout configuration (Section 1)
-   [ ] Reduce context overhead (Section 2)
-   [ ] Switch to RRF reranking (Section 3)
-   [ ] Enable token streaming (Section 4)
-   [ ] Unlimit CPU threads (Section 5)
-   [ ] Clean up unused llama-server settings (`.env`)
-   [ ] Rebuild stack:
    `./scripts/quickstart.sh --force-build --prebuild-all`
-   [ ] Test with validation suite (Performance Validation section)
-   [ ] Monitor first query latency: expect 8-15s (down from 20-25s)

------------------------------------------------------------------------

# # Expected Results (Before/After)

  -------------------------------------------------------------------------------
  Metric          Before (Unoptimized)      After (Optimized)     Improvement
  --------------- ------------------------- --------------------- ---------------
  **First-token   20-25s                    8-10s                 **60% faster**
  latency**                                                       

  **Prompt size** 799 tokens                \~300 tokens          **62% smaller**

  **Cascade       Frequent                  None                  **100% fixed**
  timeout                                                         
  errors**                                                        

  **Token         Not visible               Real-time             **UX
  streaming**                                                     improvement**

  **CPU           50% (6 threads)           100% (all cores)      **2×
  utilization**                                                   throughput**
  -------------------------------------------------------------------------------

------------------------------------------------------------------------

# # References

-   **Timeout Configuration**: `pkg/orchestrator/timeout_config.go` (DRY
    implementation)
-   **Query Classification**: `pkg/orchestrator/query_classifier.go`
    (max_tokens reduction)
-   **Worker Cascade**: `pkg/orchestrator/worker_cascade.go` (timeout
    application)
-   **Warp-Core Tuning**:
    `docs/2_how-to/guides/Performance_And_Quality_Toggles.md`
-   **AGENTS.md**: Canonical rules for configuration management

------------------------------------------------------------------------

# # Changelog

-   **2025-10-16**: Initial guide (ARM64 CPU-only optimization)
    - Timeout configuration refactored (DRY principle, explicit
        overrides)
    - Context reduction strategies (CTX_TOP_K,
        WEB_RESEARCH_MAX_SNIPPETS)
    - RRF reranking provider (model-free, fast)
    - Token streaming enabled (UX fix)
    - CPU thread unlimit (performance gain)
    - Warp-Core aggressive tuning (WARP_TAU_ALPHA,
        WARP_REFINE_THRESHOLD)
