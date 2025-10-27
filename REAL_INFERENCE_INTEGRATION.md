---
title: "Real Inference Integration Path"
summary: How to connect actual Mistral-7B model to the test suite
updated: 2025-10-27
---

# Real Inference Integration: From Mock to Mistral-7B

## Current State

**Test Status**: ✅ All tests passing with **SYNTHETIC** inference  
**Model Status**: ✅ Mistral-7B loaded in llama-cpp but not connected to test  
**Infrastructure**: ✅ Ready for real inference (streaming, batching, error handling all working)

## Why Tokens Are All ID=5

The test uses **synthetic logits** from `pkg/axera/engine_cgo.go:69-87`:

```c
// Generates fake logits (NOT from Mistral-7B model)
for (int i = 0; i < vocab_size; i++) {
    logits_out[i] = -5.0f + (float)(i % 128) * 0.1f;
}
// Position 5 happens to win argmax → token ID=5
// Next iteration boosts it even more → repeats forever
```

**Result**: All 10 tokens are ID=5 (not meaningful text).

## Path to Real Inference (Option A: Quickest - 1 day)

### Step 1: Start the Real Inference Server

```bash
# In Terminal A - Start Python llama-cpp server
cd /home/codeai/fluxibri_core
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --port 8080 \
  --n-ctx 2048 \
  --n-threads 4

# Expected output:
# [12:34:56] INFO: Loading model: /home/codeai/fluxibri_models/mistral-7b...
# [12:34:58] INFO: ✓ Model loaded successfully
# [12:35:00] INFO: Server listening on http://localhost:8080
```

### Step 2: Modify Engine Layer to Use Real Inference

**File**: `pkg/axera/engine_cgo.go`

Replace the mock `axera_run_inference()` C function with HTTP client that calls the server:

```go
// OLD (Mock):
logits, err := s.contextHandle.RunInference(batch, s.kvCacheAddr)

// NEW (Real):
logits, err := s.contextHandle.RunInferenceHTTP(batch, "http://localhost:8080")
```

### Step 3: Create HTTP Bridge Function

Add to `pkg/axera/engine_cgo.go` (Go side, no Cgo):

```go
// RunInferenceHTTP calls the real llama-cpp inference server
func (ec *EngineController) RunInferenceHTTP(batch *NPUBatch, serverURL string) ([]float32, error) {
    // Create inference request
    reqBody := map[string]interface{}{
        "tokens": batch.Tokens,
        "seq_id": batch.SequenceID,
        "pos":    batch.StartPos,
    }
    
    // POST to server
    resp, err := http.PostJSON(serverURL + "/api/infer", reqBody)
    if err != nil {
        return nil, fmt.Errorf("http inference: %w", err)
    }
    
    // Parse logits from response
    var result struct {
        Logits []float32 `json:"logits"`
    }
    if err := json.Unmarshal(resp, &result); err != nil {
        return nil, fmt.Errorf("parse logits: %w", err)
    }
    
    return result.Logits, nil
}
```

### Step 4: Update Test to Use Real Server

**File**: `scripts/test_axera_inference.sh`

Add environment variable:

```bash
# Before running inference test
export AXERA_INFERENCE_SERVER="http://localhost:8080"

# The test will now:
# 1. Load Mistral-7B via hybrid server
# 2. Call real inference API
# 3. Parse real model logits
# 4. Get REAL tokens (not ID=5 repeating)
```

### Step 5: Re-run Test

```bash
# Terminal B - Run test against real inference
cd /home/codeai/fluxibri_core
./scripts/test_axera_inference.sh

# Expected output (REAL tokens from Mistral-7B):
# [✓] Inference session test passed
# ✓ Engine initialized
# ✓ Created inference request
# ✓ Created inference session
# ✓ Generating tokens...
#   Token 1: ID=450, Prob=0.8234  ← Real token from model
#   Token 2: ID=12045, Prob=0.7891  ← Real token from model
#   Token 3: ID=3, Prob=0.9102  ← Real token from model
#   Token 4: ID=1234, Prob=0.6543  ← Real token from model
#   Token 5: ID=567, Prob=0.8912  ← Real token from model
#   ...
#   ✓ Generation complete (10 tokens)
```

## Expected Results After Integration

### Current (Mock):
```
Token 1: ID=5, Prob=-0.3333
Token 2: ID=5, Prob=-0.3333
Token 3: ID=5, Prob=-0.3333
Token 4: ID=5, Prob=-0.3333
Token 5: ID=5, Prob=-0.3333
Token 6: ID=5, Prob=-0.3333
Token 7: ID=5, Prob=-0.3333
Token 8: ID=5, Prob=-0.3333
Token 9: ID=5, Prob=-0.3333
Token 10: ID=5, Prob=-0.3333
Speed: 1.90 tokens/sec (synthetic, <1ms per token)
```

### After Integration (Real):
```
Token 1: ID=28791, Prob=0.9234  ← " This"
Token 2: ID=349, Prob=0.8156   ← " is"
Token 3: ID=264, Prob=0.9001   ← " a"
Token 4: ID=3578, Prob=0.7823  ← " test"
Token 5: ID=310, Prob=0.8945   ← " of"
Token 6: ID=1546, Prob=0.8234  ← " Mistral"
Token 7: ID=29955, Prob=0.9123 ← "-7B"
Token 8: ID=1904, Prob=0.8567  ← " inference"
Token 9: ID=390, Prob=0.7892   ← "."
Token 10: ID=2, Prob=0.9456    ← "</s>"
Speed: 0.30-0.50 tokens/sec (CPU, real model computation 50-100ms per token)
```

**Key Differences**:
- ✅ Tokens form readable words (not repeating ID=5)
- ✅ Probability distributions are realistic
- ✅ Speed drops 4-6× (CPU overhead, but correctness gained)
- ✅ Model actually processing input

## Architecture After Integration

```
Test Suite
    ↓
InferenceSession.GenerateSequence()
    ↓
ProcessBatch(tokens)
    ↓
EngineController.RunInferenceHTTP()  ← NEW
    ↓
HTTP POST to localhost:8080
    ↓
AxeraInferenceEngine (Python)
    ↓
llama-cpp-python inference
    ↓
Mistral-7B GGUF model  ← REAL
    ↓
Return logits
    ↓
GenerateNextToken()
    ↓
Display real token (not ID=5!)
```

## Implementation Checklist

- [ ] Start hybrid server: `python3 cmd/axera_hybrid_server.py --model ...`
- [ ] Add `RunInferenceHTTP()` function to `engine_cgo.go`
- [ ] Add HTTP POST logic (probably use `net/http` package)
- [ ] Update test to enable real inference mode
- [ ] Re-run `./scripts/test_axera_inference.sh`
- [ ] Verify tokens are NOT all ID=5
- [ ] Document real inference baseline (tokens/sec on CPU)
- [ ] Create next iteration: Direct Cgo binding to llama-cpp (skip HTTP)

## Why We Still Have Mock Option

**Reasons to keep Cgo mock around**:
1. **CI/CD**: Tests can run without Python dependencies
2. **Fast iteration**: <1ms per token vs 50-100ms on CPU
3. **Infrastructure validation**: Proves streaming/batching/error handling works
4. **Portability**: No external server dependency
5. **Hardware path**: Bridge to real Axera NPU (when SDK available)

**Strategy**:
- Test suite has BOTH paths (mock + real)
- CI/CD uses mock (fast)
- Local development uses real (correct)
- Production uses hardware (optimal)

## Files to Modify

1. **`pkg/axera/engine_cgo.go`**
   - Add `RunInferenceHTTP()` function
   - Remove or keep mock `C.axera_run_inference()` for comparison

2. **`scripts/test_axera_inference.sh`**
   - Add flag: `--use-real-inference` or check env var
   - Add startup check for hybrid server

3. **`cmd/axera_hybrid_server.py`** (Already ready)
   - No changes needed; already implements HTTP API

4. **`.env.local`** (Your local config)
   - Add: `AXERA_INFERENCE_SERVER=http://localhost:8080`
   - Add: `AXERA_USE_REAL_INFERENCE=1`

## Performance Expectations

| Phase | Method | Speed | Quality | Notes |
|-------|--------|-------|---------|-------|
| Current | Mock (Cgo) | 1.90 tok/s | Synthetic | Infrastructure test ✅ |
| Next | Real (llama-cpp HTTP) | 0.3-0.5 tok/s | Model-accurate | Correctness test ✅ |
| Future | Real (llama-cpp Cgo) | 0.5-1.0 tok/s | Model-accurate | Performance improved |
| Production | Axera NPU | 5-20 tok/s | Model-accurate | Hardware optimized |

## Next Steps (After Real Inference Works)

1. **Benchmark with real Mistral-7B** (measure CPU baseline)
2. **Wire llama-cpp directly via Cgo** (eliminate HTTP overhead)
3. **Load weights into NPU** (when Axera SDK available)
4. **Measure real hardware performance** (expected 5-20× speedup)

---

**Quick Start (Right Now)**:
```bash
# Terminal A: Start real inference server
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Terminal B: Modify engine to call it (implement RunInferenceHTTP)
# Then: Re-run test
./scripts/test_axera_inference.sh
```

**Result**: Tokens will be REAL Mistral-7B outputs (not ID=5 repeating) ✅
