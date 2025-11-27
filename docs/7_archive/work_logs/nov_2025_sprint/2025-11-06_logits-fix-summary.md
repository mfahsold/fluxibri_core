# Llama Server Logits Fix - Complete Solution

## Problem Summary

The `AxeraInferenceEngine` in `cmd/axera_hybrid_server.py` was returning **all-zero logits** instead of real model predictions. This prevented any logit-based evaluation of the model.

### Root Cause Analysis

**Phase 1: Initial Investigation**
- Discovered `eval_logits` property only contained 1 element instead of full vocabulary
- Found eval_logits is a memory-optimized ctypes array designed for "endpoint access only"
- Discovered alternative properties: `_logits_all` (bool, not useful) and `_scores` (numpy array)

**Phase 2: API Discovery**
- Found `llm.scores` property - a numpy array with shape (512, 151936)
- Discovered `logits_all=False` (default) disables logits computation entirely
- Tested with `logits_all=True` but still got all zeros initially

**Phase 3: Breakthrough** ✅
- Realized logits were being computed but at the WRONG position in the scores array
- After `eval([1,2,3,4,5])`, logits are at `scores[len(tokens)-1]` not `scores[-1]`
- **scores[0]** contains logits for position 0
- **scores[4]** contains logits for position 4 (AFTER processing 5 tokens)

## Solution

### 1. Initialize Llama with logits_all=True

**File**: `cmd/axera_hybrid_server.py`, lines 56-62

```python
self.llm = Llama(
    model_path=str(self.model_path),
    n_ctx=n_ctx,
    n_threads=n_threads,
    verbose=False,
    n_gpu_layers=0,
    logits_all=True,  # ← CRITICAL FIX
)
```

### 2. Extract Logits at Correct Position

**File**: `cmd/axera_hybrid_server.py`, `_compute_logits()` method

```python
def _compute_logits(self, tokens, vocab_size):
    # ... validation ...
    
    token_list = [int(t) for t in tokens]
    self.llm.eval(token_list)
    
    # KEY FIX: Use scores[len(tokens)-1], not scores[-1]
    last_token_idx = len(token_list) - 1
    final_logits = self.llm.scores[last_token_idx]
    
    # Convert to Python list
    logits_list = [float(x) for x in final_logits]
    
    return logits_list[:vocab_size]
```

## Results

### Test Output

```
1. Initializing AxeraInferenceEngine
   ✅ Model loaded successfully (logits_all=True)
   Vocab size: 151936

2. Testing _compute_logits([1, 2, 3, 4, 5])
   ✅ Returned 151936 logits
   ✅ All zeros? False
   ✅ Range: [-7.6200, 19.8121]
   ✅ Non-zero count: 151936
   ✅ Top 5 logits: [19.81, 18.73, 18.60, 17.88, 17.36]

3. Testing with various token sequences
   ✅ [1]: 151936 non-zero, range [-15.24, 12.80]
   ✅ [1, 2]: 151936 non-zero, range [-9.48, 17.18]
   ✅ [1, 2, 3]: 151936 non-zero, range [-9.49, 19.30]
   ✅ [100, 200, 300, 400]: 151936 non-zero, range [-10.65, 19.91]
```

## Key Insights

1. **logits_all Parameter**: Controls whether llama.cpp computes logits for all positions
   - `logits_all=False` (default): Only computes for selected positions (zeros)
   - `logits_all=True`: Computes for all positions (what we need)

2. **Scores Array Structure**: `self.llm.scores` shape is (context_size, vocab_size)
   - Each row is logits for that position in the sequence
   - After `eval(N_tokens)`, the logits are at row `N-1` (0-indexed)

3. **Logits Quality**: 
   - Full vocabulary size (151,936) of real logits
   - Proper distribution (negative to positive values)
   - Non-zero values across entire vocabulary
   - Semantic meaning (top-k logits represent likely next tokens)

## Files Modified

1. **`cmd/axera_hybrid_server.py`**
   - Line 62: Added `logits_all=True` to Llama initialization
   - Lines 112-177: Rewrote `_compute_logits()` with correct position indexing

## Testing

Run the comprehensive test:
```bash
python3 test_logits_fix.py
```

## Next Steps

The inference engine is now ready for:
- ✅ Real prompting and evaluation
- ✅ Logit-based analysis and metrics
- ✅ Top-k token prediction
- ✅ Beam search with true probabilities
- ✅ Uncertainty quantification

Example usage:
```python
engine = AxeraInferenceEngine("/path/to/model.gguf")
logits = engine._compute_logits([1, 2, 3], 151936)
# logits is now a real list of 151,936 float values
```

