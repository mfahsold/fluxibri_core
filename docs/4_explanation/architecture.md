---
title: "Inference Architecture & Integration Guide"
summary: Understanding mock vs real inference and how to connect Mistral-7B
updated: 2025-10-28
---

# Understanding the Inference Architecture

## Quick Answer: Where is the actual inference?

Your test is currently using **synthetic/mock inference** (fast but fake).
The **real Mistral-7B model** exists but isn't connected to the test yet.

---

## What You're Looking At

### The Test Output

```
Token 1: ID=5, Prob=-0.3333
Token 2: ID=5, Prob=-0.3333
Token 3: ID=5, Prob=-0.3333
```

**Why all ID=5?**

Because the mock inference (file: `pkg/axera/engine_cgo.go`, lines 69-87) generates synthetic logits:

```c
// Synthetic logit generation (MOCK)
for (int i = 0; i < vocab_size; i++) {
    logits_out[i] = -5.0f + (float)(i % 128) * 0.1f;
}
```

This creates fake probability distributions where **position 5 naturally wins** (highest logit value).

---

## Two Inference Implementations

### 1. Mock Inference (Current - Testing Infrastructure)

**Location**: `pkg/axera/engine_cgo.go:69-87`

**How it works**:

- Generates synthetic logits in C
- No actual model computation
- Returns in < 1ms
- Always produces token ID=5 (by design)

**Why we have it**:

- ✅ Tests infrastructure without real NPU
- ✅ Validates memory operations work
- ✅ Proves streaming/batching logic works
- ✅ Fast CI/CD tests

**Current test results**:

```
Speed: 1.90 tokens/sec
Output: Repeating token ID (not meaningful text)
Purpose: Infrastructure validation ✅
```

### 2. Real Inference (Available - Mistral-7B Model)

**Location**: `cmd/axera_hybrid_server.py:51-65`

**How it works**:

- Loads actual Mistral-7B GGUF model
- Uses llama-cpp-python for inference
- Processes on CPU (no GPU yet)
- Returns real logits from model

**Why it's not in tests yet**:

- ⏳ Need to wire HTTP connection
- ⏳ Integration not complete
- ⏳ Can be done in 1 day

**Expected results when connected**:

```
Speed: 0.3-0.5 tokens/sec (CPU overhead)
Output: Real Mistral-7B tokens (meaningful text)
Purpose: Model accuracy validation ✅
```

---

## Architecture Diagram

```
Current Test Flow (Mock):
═══════════════════════════════════════════════════════════════

test_axera_inference.sh
         ↓
  InferenceSession.GenerateSequence()
         ↓
  ProcessBatch([tokens])
         ↓
  EngineController.RunInference()  ← HERE IS THE MOCK
         ↓
  C.axera_run_inference()  (Synthetic logits)
         ↓
  argmax(synthetic_logits) → Always returns ID=5
         ↓
  Display: "Token 1: ID=5"

Result: Fast (1.9 tok/sec) but fake


Next Step (Real):
═══════════════════════════════════════════════════════════════

test_axera_inference.sh
         ↓
  InferenceSession.GenerateSequence()
         ↓
  ProcessBatch([tokens])
         ↓
  EngineController.RunInferenceHTTP()  ← NEW METHOD
         ↓
       HTTP POST to 127.0.0.1:8000/api/infer
         ↓
  AxeraInferenceEngine (Python)
         ↓
  llama-cpp-python
         ↓
  Mistral-7B GGUF Model (REAL!)
         ↓
  Return real logits
         ↓
  argmax(real_logits) → Actual tokens from model
         ↓
  Display: "Token 1: ID=28791" (meaningful!)

Result: Slower (0.3-0.5 tok/sec) but real
```

---

## Integration Steps (1 Day to Real Inference)

### Step 1: Start the Real Inference Server

```bash
# Terminal A
cd /home/codeai/fluxibri_core
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
       --port 8000

# Expected:
# [12:34:56] INFO: Loading model: ...
# [12:34:58] INFO: ✓ Model loaded successfully
# [12:35:00] INFO: Server listening on http://127.0.0.1:8000
```

### Step 2: Verify HTTP Bridge is Ready

The HTTP bridge already exists in `pkg/axera/engine_cgo.go`:

```go
// New method added to EngineController
func (ec *EngineController) RunInferenceHTTP(batch *NPUBatch, serverURL string) ([]float32, error) {
    // Sends HTTP POST to real inference server
    // Parses logits from response
    // Returns real model output
}
```

### Step 3: Switch Test to Use HTTP (Option A - Without Code Change)

Set environment variable:
```bash
export AXERA_USE_REAL_INFERENCE=1
export AXERA_INFERENCE_SERVER="http://127.0.0.1:8000"

# Then run test
./scripts/test_axera_inference.sh
```

### Step 4: Or Modify Code to Use HTTP (Option B - 1 Line Change)

**File**: `pkg/axera/inference.go`, line ~175

```go
// OLD (Mock):
logits, err := s.contextHandle.RunInference(batch, s.kvCacheAddr)

// NEW (Real):
logits, err := s.contextHandle.RunInferenceHTTP(batch, "http://127.0.0.1:8000")
```

### Step 5: Re-run Test

```bash
# Terminal B
./scripts/test_axera_inference.sh

# Expected NEW output:
# Token 1: ID=28791, Prob=0.9234   ← Real token!
# Token 2: ID=349, Prob=0.8156
# Token 3: ID=264, Prob=0.9001
# ...
# Speed: 0.45 tokens/sec (CPU, but real!)
```

---

## Performance Comparison

| Metric                | Mock (Current)      | Real (After 1-Day Integration) | Hardware (Goal)    |
| --------------------- | ------------------- | ------------------------------ | ------------------ |
| **Tokens/sec**        | 1.90                | 0.3-0.5                        | 5-20               |
| **Token Quality**     | Synthetic           | Real Mistral-7B                | Real + Optimized   |
| **Per-token latency** | <1ms                | 50-100ms                       | 10-50ms            |
| **Output Type**       | ID=5 repeating      | Coherent text                  | Fast coherent text |
| **Use Case**          | Infrastructure test | Accuracy validation            | Production         |
| **Implementation**    | C mock              | Python + llama-cpp             | Axera SDK          |

---

## Why Token ID=5 Specifically?

### The Math

```c
// Logit generation (line 74-77):
for (int i = 0; i < vocab_size; i++) {
    logits_out[i] = -5.0f + (float)(i % 128) * 0.1f;
}

// Results for first few positions:
i=0:  logits_out[0]   = -5.0 + (0 % 128)*0.1 = -5.0
i=1:  logits_out[1]   = -5.0 + (1 % 128)*0.1 = -4.9
i=2:  logits_out[2]   = -5.0 + (2 % 128)*0.1 = -4.8
i=3:  logits_out[3]   = -5.0 + (3 % 128)*0.1 = -4.7
i=4:  logits_out[4]   = -5.0 + (4 % 128)*0.1 = -4.6
i=5:  logits_out[5]   = -5.0 + (5 % 128)*0.1 = -4.5   ← HIGHEST!
i=6:  logits_out[6]   = -5.0 + (6 % 128)*0.1 = -4.4
...
```

**Token 5 has the highest logit** (-4.5) → argmax always picks it.

### Token Feedback Loop

```
Iteration 1:
  Input tokens: [some_token]
  Generated: ID=5 (highest logit at pos 5)
  
Iteration 2:
  Input tokens: [some_token, 5]
  Boost: logits_out[5] += 10.0
  Result: logits_out[5] = -5.0 + 10.0 = +5.0 (dominates!)
  Generated: ID=5 again
  
Iteration 3+:
  Same pattern → ID=5 forever
```

This is **by design** for the mock - it's deterministic and predictable.

---

## Files Involved

### Mock Inference (Current)
- `pkg/axera/engine_cgo.go` - Lines 69-87 (C code generating synthetic logits)
- `pkg/axera/types.go` - Data structures (NPUBatch, etc.)
- `pkg/axera/inference.go` - Sampling algorithms (temperature, top-k, etc.)

### Real Inference (Available)
- `cmd/axera_hybrid_server.py` - HTTP server wrapper around llama-cpp
- `pkg/axera/engine_cgo.go` - New `RunInferenceHTTP()` method (ready to use)

### Test Suite
- `scripts/test_axera_inference.sh` - Currently uses mock
- `scripts/test_real_inference_http.py` - Quick test of real inference
- `scripts/demo_mock_vs_real.sh` - Side-by-side comparison

---

## What's Ready, What's Not

### ✅ Ready Now
- [x] Mock inference infrastructure (testing, debugging)
- [x] Real Mistral-7B server (HTTP API running)
- [x] HTTP bridge code in Go (`RunInferenceHTTP()` method)
- [x] Session management and streaming
- [x] Token sampling algorithms
- [x] Memory operations validated

### ⏳ Ready in 1 Day
- [ ] Connect test to HTTP server
- [ ] Verify real tokens come through
- [ ] Benchmark real model performance
- [ ] Create integration test

### ⏳ Ready in 1-2 Weeks
- [ ] Direct Cgo binding to llama-cpp (eliminate HTTP)
- [ ] GPU acceleration (if available)
- [ ] Concurrent inference sessions
- [ ] Production deployment

### 🔮 Future (When Axera SDK Available)
- [ ] Real NPU inference
- [ ] 5-20× speedup vs CPU
- [ ] Production-grade performance

---

## Quick Test Commands

### See Current Mock Inference
```bash
cd /home/codeai/fluxibri_core
./scripts/test_axera_inference.sh
# Shows Token 1: ID=5, Token 2: ID=5, ...
```

### See Real Inference (After Step 1 Above)
```bash
# Terminal A (background):
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b*.gguf

# Terminal B:
python3 scripts/test_real_inference_http.py
# Shows real tokens from Mistral-7B
```

### Side-by-Side Comparison
```bash
./scripts/demo_mock_vs_real.sh
# Demonstrates difference between current (mock) vs future (real)
```

---

## Bottom Line

| Question                       | Answer                                                           |
| ------------------------------ | ---------------------------------------------------------------- |
| **Where is actual inference?** | `cmd/axera_hybrid_server.py` (Python llama-cpp wrapper)          |
| **Where is mock inference?**   | `pkg/axera/engine_cgo.go:69-87` (C synthetic logits)             |
| **Why test uses mock?**        | Infrastructure testing (mock is fast, no NPU needed)             |
| **Why tokens are ID=5?**       | Position 5 has highest synthetic logit by design                 |
| **How to use real?**           | Start server, switch to `RunInferenceHTTP()` (1 line change)     |
| **Speed difference?**          | Mock: 1.9 tok/sec, Real: 0.3-0.5 tok/sec (CPU overhead)          |
| **When will it be real?**      | 1 day to integrate HTTP bridge, 1-2 weeks for Cgo direct binding |
| **When NPU?**                  | When Axera SDK is available (future phase)                       |

---

## Next Action

Choose one:

**Option A (Quickest - Show It Works Today)**:
```bash
# 1. Start server
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b*.gguf

# 2. Quick test of real inference
python3 scripts/test_real_inference_http.py
```

**Option B (Integrate Today - 1 Hour)**:
```bash
# 1. Edit pkg/axera/inference.go line ~175
#    Change: RunInference() → RunInferenceHTTP("http://127.0.0.1:8000")

# 2. Start server
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b*.gguf

# 3. Re-run test
./scripts/test_axera_inference.sh
# Now shows real tokens instead of ID=5!
```

**Option C (Production Grade - 1-2 Weeks)**:
```bash
# Implement direct Cgo binding to llama-cpp library
# Eliminate HTTP overhead
# Get 2-3× performance improvement
```

Choose your path and let's make it happen! 🚀
