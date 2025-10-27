---
title: "Axera NPU - Reality Check & Quick Path Forward"
summary: "Current state vs actual NPU integration needed"
updated: 2025-10-27
---

## Current Situation (2025-10-27)

### What We Have ✅
- **axera_hybrid_server.py**: HTTP bridge that runs **CPU inference via llama-cpp-python**
- **ax-llm framework**: Real Axera NPU C++ code with main_api.cpp ready to build
- **Mistral-7B model**: Loaded and working (but on CPU, 1.8-1.9 tok/s)

### What's Actually Happening ❌
```python
# axera_hybrid_server.py line 64:
n_gpu_layers=0,  # CPU only for now
```

**The model is running on ARM64 CPU, NOT on the Axera NPU.**

### Why NPU Build Failed
```
fatal error: ax_sys_api.h: No such file or directory
```

The Axera SDK requires:
1. **Cross-compilation toolchain** (ARM target, x86 host) ✅ Present
2. **Axera MSP (Media Server Platform)** ✅ Present (msp_3.6.2)
3. **Actual Axera hardware** or proper SDK headers - ❌ **Not available in build environment**

---

## Quick & Dirty Path to Actual NPU Prompting

### Option 1: Build on Axera Hardware Directly (BEST)
If you have access to the Axera AX650/AX620/AX625 hardware:

```bash
# On the Axera device:
cd /home/codeai/ax-llm
mkdir -p build && cd build
cmake .. -DCMAKE_BUILD_TYPE=Release
make -j4
./output/bin/main_api --model /path/to/model.onnx
```

**Time**: ~30 minutes (depends on device)
**Result**: Native NPU execution at 5-10x CPU speed

---

### Option 2: CPU-Based Quick Win (TODAY, What We Have Now)
Keep current setup but optimize for speed:

```bash
# 1. Rebuild llama-cpp-python with CPU optimizations
export LLAMA_ARM_NEON=1
export LLAMA_OPENMP=1
pip install --no-cache-dir llama-cpp-python

# 2. Update axera_hybrid_server.py for better CPU perf
- Increase n_threads to match CPU cores
- Use quantization-friendly batch sizes
- Enable context caching

# 3. Test throughput
python3 cmd/axera_hybrid_server.py --model ~/.../mistral-7b.gguf --threads 8

# Expected: 2.5-3.5 tok/s on ARM64 with optimizations
```

**Time**: ~5 minutes
**Result**: Faster CPU inference, close to NPU baseline for testing

---

### Option 3: Hybrid Approach (RECOMMENDED)
Use what works NOW + plan for real NPU later:

#### Week 1-2 (NOW - CPU-Based Testing)
```bash
# 1. Optimize current CPU setup
- Build llama-cpp-python with ARM-specific flags
- Run axera_hybrid_server with optimized threading
- Validate Fluxibri integration with CPU backend

# 2. Create adapter pattern in Fluxibri
# This allows swapping backends later:

# Current (CPU via HTTP):
backend_addr = "http://localhost:9080"  # axera_hybrid_server (llama.cpp CPU)
backend_type = "axera_cpu"

# Later (Real NPU via gRPC):
backend_addr = "grpc://localhost:50050"  # real main_api
backend_type = "axera_npu"
```

#### Week 3+ (When Hardware Available)
```bash
# 1. Build real main_api on Axera hardware
# 2. Expose via gRPC server wrapper
# 3. Swap backend_addr in config
# 4. Drop-in replacement, Fluxibri logic unchanged
```

---

## What You Should Do RIGHT NOW

### Goal: Prompt with Axera Backend (CPU-based but working)

**Step 1: Stop current servers**
```bash
pkill -f axera_hybrid_server
pkill -f "cmd/axera_prompt"
```

**Step 2: Rebuild llama-cpp-python for ARM optimizations**
```bash
export LLAMA_ARM_NEON=1
export LLAMA_OPENMP=1
export LLAMA_FAST_MATH=1

pip install --no-cache-dir --force-reinstall llama-cpp-python==0.2.93
```

**Step 3: Update axera_hybrid_server.py**
```python
# Line 60: Detect CPU cores automatically
import os
n_threads = min(os.cpu_count() or 4, 8)  # Use up to 8 cores

# Line 64: Keep CPU-only but optimized
self.llm = Llama(
    model_path=str(self.model_path),
    n_ctx=2048,
    n_threads=n_threads,
    n_batch=512,  # Larger batch for better throughput
    verbose=False,
    n_gpu_layers=0,  # CPU only (but optimized)
)
```

**Step 4: Start server with verbose logging**
```bash
cd /home/codeai/fluxibri_core
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --api-port 9080 \
  --threads 8 \
  --verbose
```

**Step 5: Test prompting**
```bash
# Direct HTTP API call
curl -X POST http://localhost:9080/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Write a haiku about artificial intelligence",
    "max_tokens": 50,
    "temperature": 0.7
  }'

# Or via Fluxibri if integrated:
./fluxibri ask "Write a haiku about artificial intelligence"
```

---

## Expected Results (CPU-Based, Today)

**Without optimizations** (current):
- Throughput: 1.8-1.9 tok/s
- TTFT: ~800ms

**With ARM NEON + threading optimizations** (realistic after Step 2-3):
- Throughput: 2.8-3.5 tok/s  ← ~50% faster
- TTFT: ~600ms ← ~25% faster

**With real Axera NPU** (when hardware available):
- Throughput: 8-15 tok/s ← 5-8x faster
- TTFT: ~150ms ← near-instant

---

## The 3-Phase Real Integration

### Phase 1: CPU-Based Foundation (WEEK 1 - TODAY)
- Optimize llama-cpp-python for ARM
- Create adapter pattern in Fluxibri
- Test full pipeline: query → orchestrator → axera_hybrid_server → response
- **Status**: Can start immediately

### Phase 2: NPU Build Preparation (WEEK 2-3)
- Get access to Axera hardware or proper SDK
- Build real main_api with C++ NPU acceleration
- Create gRPC wrapper around main_api
- **Status**: Blocked on hardware availability

### Phase 3: NPU Integration (WEEK 4+)
- Swap backend_addr in config
- Validate steering metadata with real NPU
- Benchmark energy/latency improvements
- **Status**: Drop-in replacement via adapter pattern

---

## Decision Point

**Which path do you want?**

✅ **Path A (Recommended)**: Start Phase 1 TODAY with CPU optimizations + adapter pattern
- Time: 2-3 hours
- Result: Working Axera prompting (CPU-based, but architecture supports NPU later)
- No blockers

❓ **Path B**: Wait for real NPU hardware
- Time: TBD (depends on hardware availability)
- Result: True 5-8x speedup
- Current blocker: Axera SDK headers not in build env

🏃 **Path C (Fastest Quick Win)**: Just use Ollama or LocalAI that's already running
- Time: <5 minutes
- Result: Working prompting today (but not "Axera-branded")
- Loss: Miss opportunity to test Fluxibri integration architecture

---

## Recommendation

**Go with Path A** - it:
1. ✅ Lets you prompt with Axera backend TODAY
2. ✅ Creates architecture that supports real NPU swap
3. ✅ Provides baseline performance measurements for NPU benchmarking later
4. ✅ Validates Fluxibri orchestrator integration
5. ✅ Takes only 2-3 hours

**Then save Phase 2-3 for when you have actual Axera hardware.**

---

## Next Action

Reply with:
- **"Go Path A"** → I'll optimize CPU + implement adapter pattern today
- **"Wait for hardware"** → I'll prepare NPU build docs for when you have access
- **"Use Ollama"** → Let's just get something working quickly with existing tools

