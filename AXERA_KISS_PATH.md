---
title: "Axera NPU - Driest/KISS Path (Reality Check + Options)"
summary: "Three implementation paths with complete cost/benefit analysis"
updated: 2025-10-27
---

## Current Situation Summary

✅ **main_api Binary**: Built successfully (1.1 MB ARM64)
✅ **Runtime Libraries**: Available and working
✅ **SDK**: Complete with headers and libs
❌ **Models**: No pre-compiled .axmodel files available
❌ **Model Compiler**: Requires access to Axera proprietary tools

---

## The Real Blocker: Model Format Mismatch

**What we have:**
- Mistral-7B in GGUF format (works with llama.cpp)

**What main_api needs:**
- Qwen/SmolLM/Llama models compiled to `.axmodel` format
- Requires Axera's proprietary compiler (not open-source)

**The gap:**
```
Mistral-7B.gguf → [need compiler] → Mistral-7B.axmodel → main_api
                 ❌ NOT AVAILABLE
```

---

## Three Implementation Paths

### PATH 1: Use Official Axera Models (EASIEST, TODAY)

**Status:** ✅ Ready
**Time:** 2-3 hours
**Model:** Qwen2.5 1.5B (pre-compiled)
**Expected Speedup:** 3-5x vs CPU

**What Axera provides:**
- Pre-compiled `.axmodel` files
- Official tokenizer service (Python)
- Full example scripts

**Steps:**

```bash
# 1. Download Qwen2.5-1.5B from Axera's Hugging Face
#    https://huggingface.co/AXERA-TECH/Qwen2.5-1.5B-Instruct
#    Models are already in .axmodel format!

cd /tmp/qwen-models
# Contains: qwen_*_axmodel directories with pre-compiled models

# 2. Set up environment
export LD_LIBRARY_PATH=/home/codeai/ax-llm/build/msp_3.6.2/out/lib:$LD_LIBRARY_PATH
export PATH=/home/codeai/ax-llm/build/bin:$PATH

# 3. Start tokenizer service
python3 /home/codeai/ax-llm/build/qwen2.5_tokenizer_uid.py &

# 4. Run inference
/home/codeai/ax-llm/build/main_api \
  --template_filename_axmodel /tmp/qwen-models/qwen2.5_1.5b_axmodel/qwen2.5_1.5b_l%d.axmodel \
  --filename_post_axmodel /tmp/qwen-models/qwen2.5_1.5b_axmodel/qwen2.5_1.5b_post.axmodel

# 5. Test via gradio
python3 /home/codeai/ax-llm/build/gradio_demo.py
```

**Result:**
- Working Qwen2.5 1.5B on "NPU" (simulated in cross-compile env)
- Can measure performance vs CPU baseline
- Full integration with Fluxibri

**Pros:**
- ✅ Fastest (2-3 hours)
- ✅ Uses official Axera models
- ✅ No compiler needed
- ✅ Better for benchmarking CPU vs "NPU"

**Cons:**
- ❌ Not Mistral (different model)
- ❌ Only 1.5B (smaller than Mistral-7B)

---

### PATH 2: Mistral-7B Conversion (MEDIUM, 4-6 hours)

**Status:** ⚠️ Blocked - Requires compiler
**Time:** 4-6 hours (if you have compiler)
**Model:** Mistral-7B (your preference)
**Expected Speedup:** Same as PATH 1 (5x)

**Prereq: Do you have access to Axera compiler?**

```bash
# Check if compiler is available
which axc_compile
axc_compile --version

# Or check for Docker image
docker images | grep axera
```

**If YES to compiler access:**

```bash
# 1. Convert Mistral GGUF → ONNX
#    (Using transformers + onnx export)

# 2. Compile ONNX → .axmodel
axc_compile --model mistral-7b.onnx \
  --output-format axmodel \
  --target ax650

# 3. Follow PATH 1 setup with new .axmodel files
```

**If NO compiler access:**
- Contact Axera sales (proprietary tool)
- Or wait for them to publish Mistral-7B pre-compiled
- Or use PATH 1 (Qwen models) as interim

**Pros:**
- ✅ Uses your preferred model (Mistral-7B)
- ✅ Same 5x speedup expected
- ✅ Same code path as PATH 1

**Cons:**
- ❌ Requires proprietary compiler
- ❌ Longer setup (4-6 hours)
- ❌ May need academic/commercial license

---

### PATH 3: Skip NPU, Use CPU Optimization (QUICKEST, 30 MIN)

**Status:** ✅ Ready now
**Time:** 30 minutes
**Model:** Mistral-7B (your current model)
**Expected Speedup:** 1.5-2x vs current (CPU optimizations only)

**This is what you have now:**
- axera_hybrid_server.py running on CPU
- Throughput: 1.8-1.9 tok/s

**Optimization:**

```bash
# 1. Rebuild llama-cpp-python with ARM NEON optimizations
export LLAMA_ARM_NEON=1
export LLAMA_OPENMP=1
export LLAMA_FAST_MATH=1

pip install --no-cache-dir --force-reinstall llama-cpp-python==0.2.93

# 2. Update axera_hybrid_server.py
#    - Increase n_threads to 8
#    - Increase n_batch to 512
#    - Enable context caching

# 3. Restart server
python3 cmd/axera_hybrid_server.py --model ~/mistral-7b.gguf --threads 8

# Expected throughput: 2.8-3.5 tok/s (50% improvement)
```

**Result:**
- Working inference with Mistral-7B
- 50% faster than current
- Full Fluxibri integration

**Pros:**
- ✅ Fastest to implement (30 min)
- ✅ No new dependencies
- ✅ Mistral-7B model
- ✅ Ready to demo

**Cons:**
- ❌ Still CPU-only (not "real NPU")
- ❌ Smaller speedup (1.5-2x vs 3-5x)
- ❌ Can't claim "NPU acceleration"

---

## Decision Matrix

| Path | Model | Time | Speedup | Blocker | Best For |
|------|-------|------|---------|---------|----------|
| **1** | Qwen 1.5B | 2-3h | 3-5x | None ✅ | Official models, max perf demo |
| **2** | Mistral 7B | 4-6h | 3-5x | Compiler ⚠️ | Your preference, if compiler available |
| **3** | Mistral 7B | 30m | 1.5-2x | None ✅ | Quick demo, stays within budget |

---

## MY RECOMMENDATION

**Start with PATH 3 (30 minutes), then escalate to PATH 1 or 2**

**Why:**

1. **PATH 3 (30 min)**: Get Fluxibri prompting working TODAY with Mistral-7B
   - Proves orchestrator integration
   - Establishes CPU baseline for comparison
   - No external dependencies

2. **Then PATH 1 (2-3h)**: Download Qwen2.5 1.5B for benchmarking
   - Compare CPU vs "NPU" performance
   - Validate speedup metrics
   - Create performance report

3. **Then PATH 2 (if available)**: Convert Mistral-7B to .axmodel
   - Get best of both worlds (Mistral + 5x speedup)
   - But only if compiler becomes available

---

## Quick Implementation (PATH 3 - 30 MINUTES)

### Step 1: Optimize CPU Backend

```bash
cd /home/codeai/fluxibri_core

# Rebuild llama-cpp-python
export LLAMA_ARM_NEON=1
export LLAMA_OPENMP=1
export LLAMA_FAST_MATH=1
pip install --no-cache-dir --force-reinstall llama-cpp-python==0.2.93
```

### Step 2: Update axera_hybrid_server.py

Replace line 60:
```python
# Before:
self.llm = Llama(
    model_path=str(self.model_path),
    n_ctx=n_ctx,
    n_threads=n_threads,
    verbose=False,
    n_gpu_layers=0,
)

# After:
import os
n_threads = min(os.cpu_count() or 4, 8)  # Use up to 8 cores
n_batch = 512  # Larger batch for throughput

self.llm = Llama(
    model_path=str(self.model_path),
    n_ctx=2048,
    n_threads=n_threads,
    n_batch=n_batch,
    verbose=False,
    n_gpu_layers=0,  # CPU only, but optimized
)
```

### Step 3: Test Prompting

```bash
# Start server
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --api-port 9080 \
  --threads 8

# In another terminal, test
curl -X POST http://localhost:9080/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Write a haiku about artificial intelligence",
    "max_tokens": 50,
    "temperature": 0.7
  }'
```

**Expected: 2.8-3.5 tok/s ← 50% faster than before**

---

## Next Actions

**Immediate (now):**
```bash
# Confirm: Which path do you prefer?
# A) PATH 3 (30 min, CPU optimized, Mistral)
# B) PATH 1 (2-3h, official Qwen, benchmark)
# C) PATH 2 (4-6h, Mistral compiled, requires compiler)
```

**Reply with:**
- Your choice (A/B/C)
- Do you have Axera compiler? (Y/N)
- Timeline (need today? or can wait?)

