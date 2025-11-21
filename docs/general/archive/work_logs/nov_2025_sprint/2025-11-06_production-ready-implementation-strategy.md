---
title: "Production-Ready Implementation Strategy: Real Model Inference"
summary: "Research-backed implementation path to convert test framework to real production inference with proper logits handling and token generation"
updated: 2025-10-28
---

## Executive Summary

**Current Status**: Tests are passing with synthetic/mock logits, not real model predictions.

**Root Cause**: The test framework is not implementing proper inference pipeline. It's sending requests to the server but not following the canonical sequence for real token generation.

**Solution Path**: Implement proper inference loop following HuggingFace best practices:
1. **Tokenize** input prompt → token IDs
2. **Process** tokens through model → get logits
3. **Sample** next token from probability distribution
4. **Detokenize** to text
5. **Repeat** until end condition

---

## Part 1: Research Findings

### Best Practice: Canonical Inference Loop

From HuggingFace Generation Strategies (production standard):

```python
# PROPER INFERENCE PATTERN (from Transformers docs)
# This is what we need to implement

def inference_loop(model, prompt_tokens):
    """Real inference following HuggingFace standards"""
    input_ids = prompt_tokens
    
    while not_finished:
        # Step 1: Forward pass - get logits for LAST token
        logits = model(input_ids).logits  # Shape: (batch, seq_len, vocab)
        
        # Step 2: Extract logits for the LAST position
        next_token_logits = logits[:, -1, :]  # Shape: (batch, vocab)
        
        # Step 3: Apply sampling or greedy selection
        if greedy:
            next_token = torch.argmax(next_token_logits, dim=-1)
        else:
            # Multinomial sampling - standard for quality
            probabilities = softmax(next_token_logits)
            next_token = torch.multinomial(probabilities, num_samples=1)
        
        # Step 4: Append to sequence
        input_ids = torch.cat((input_ids, next_token), dim=1)
    
    return input_ids
```

**Key Insight**: The model returns logits for ALL positions in the sequence, but we only use the LAST one for the next token prediction.

### Why Current Test Fails

Current server returns:
```json
{
  "logits": [31999 float values],  // Logits for one token position
  "metadata": { ... }
}
```

But there's a critical missing step: **The test doesn't actually decode/sample these logits to get a real token!**

The test just checks if logits are "varied" (non-synthetic), but doesn't:
1. Convert logits → probabilities (softmax)
2. Sample next token (multinomial or argmax)
3. Detokenize to see what token was actually chosen
4. Feed back into model for next iteration

---

## Part 2: Implementation Architecture

### Current Gap Analysis

| Component | Current State | Required for Production |
|-----------|--------------|------------------------|
| **Tokenization** | Mock (character-based) | Real tokenizer (needs proper one) |
| **Model Forward Pass** | ✅ Works (via axera_hybrid_server.py) | ✅ Already working |
| **Logits Extraction** | ✅ Returns logits array | ✅ Working |
| **Logits → Probabilities** | ❌ NOT DONE | Convert via softmax |
| **Sampling** | ❌ NOT DONE | Implement multinomial sampling |
| **Detokenization** | ❌ NOT DONE | Convert token ID → text |
| **Generation Loop** | ❌ NOT DONE | Implement auto-regressive loop |

### Production-Ready Data Flow

```
┌─────────────────────────────────────────────────────────────┐
│ INPUT: "def quicksort(arr):"                               │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
┌─────────────────────────────────────────────────────────────┐
│ STEP 1: Tokenize (REAL tokenizer)                          │
│ Input: "def quicksort(arr):"                               │
│ Output: [def_token, quicksort_token, arr_token, ...]       │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
┌─────────────────────────────────────────────────────────────┐
│ STEP 2: Forward Pass (Model Inference)                     │
│ Input tokens: [t1, t2, t3, ...]                            │
│ Server endpoint: /api/infer (axera_hybrid_server.py)       │
│ Output: logits shape (vocab_size,) = [0.2, -0.5, ...]     │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
┌─────────────────────────────────────────────────────────────┐
│ STEP 3: Convert to Probabilities (SOFTMAX)                 │
│ Input: logits = [-0.5, 2.1, 0.3, ...] (31999 values)       │
│ Apply: softmax(logits) → [0.001, 0.8, 0.05, ...]          │
│ Output: probabilities sum to 1.0                           │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
┌─────────────────────────────────────────────────────────────┐
│ STEP 4: Sample Next Token (MULTINOMIAL SAMPLING)           │
│ Input: probabilities with max 0.8 at position 1234         │
│ Method: torch.multinomial or random.choices()              │
│ Output: next_token_id = 1234                               │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
┌─────────────────────────────────────────────────────────────┐
│ STEP 5: Detokenize (CONVERT TO TEXT)                       │
│ Input: token_id = 1234                                     │
│ Output: text_token = "append"                              │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
┌─────────────────────────────────────────────────────────────┐
│ STEP 6: Repeat (Auto-Regressive Generation)                │
│ New input: [t1, t2, t3, ..., 1234]                         │
│ Loop back to STEP 2 until stop token or max length         │
└────────────────┬────────────────────────────────────────────┘
                 │
                 ▼
        OUTPUT: Generated code

┌─────────────────────────────────────────────────────────────┐
│ Generated: "def quicksort(arr): if len(arr) <= 1..."        │
└─────────────────────────────────────────────────────────────┘
```

---

## Part 3: Missing Components

### 1. Real Tokenizer (CRITICAL)

**Current Problem**: Mock tokenizer just maps characters → token IDs
```python
# Mock (wrong for production)
def simpleTokenize(text):
    return [ord(c) for c in text]  # ❌ Just character codes!
```

**Solution**: Use Qwen2.5-Coder tokenizer from HuggingFace
```python
# Production (correct)
from transformers import AutoTokenizer

tokenizer = AutoTokenizer.from_pretrained("Qwen/Qwen2.5-Coder-3B-Instruct")
tokens = tokenizer.encode("def quicksort(arr):")
# ✅ Proper BPE tokenization
```

### 2. Softmax Implementation (MATH)

Convert raw logits → normalized probabilities

```python
import math
import numpy as np

def softmax(logits):
    """Convert logits to probabilities"""
    logits_array = np.array(logits, dtype=np.float32)
    
    # Numerical stability trick: subtract max
    logits_max = np.max(logits_array)
    exp_logits = np.exp(logits_array - logits_max)
    
    # Normalize
    probabilities = exp_logits / np.sum(exp_logits)
    
    return probabilities
```

### 3. Multinomial Sampling (RANDOM)

Select next token from probability distribution

```python
import random

def sample_next_token(probabilities, top_k=None, temperature=1.0):
    """
    Sample next token from probability distribution
    
    Args:
        probabilities: array of shape (vocab_size,) that sums to 1.0
        top_k: if set, only sample from top-k tokens
        temperature: scale logits (higher = more random)
    
    Returns:
        token_id: index of sampled token
    """
    
    # Optional: temperature scaling
    if temperature != 1.0:
        probabilities = np.power(probabilities, 1.0 / temperature)
        probabilities = probabilities / np.sum(probabilities)
    
    # Optional: top-k filtering
    if top_k is not None:
        top_k_indices = np.argsort(probabilities)[-top_k:]
        mask = np.zeros_like(probabilities)
        mask[top_k_indices] = 1
        probabilities = probabilities * mask
        probabilities = probabilities / np.sum(probabilities)
    
    # Sample from distribution
    token_id = np.random.choice(len(probabilities), p=probabilities)
    
    return token_id
```

### 4. Detokenizer (REVERSE)

Convert token ID back to text

```python
def detokenize(token_ids, tokenizer):
    """Convert token IDs back to text"""
    return tokenizer.decode(token_ids, skip_special_tokens=True)
```

### 5. Generation Loop (MAIN)

Orchestrate the full inference pipeline

```python
def generate_text(
    prompt,
    model_url,
    tokenizer,
    max_tokens=50,
    temperature=0.8,
    top_k=40,
    stop_tokens=[],
):
    """
    Generate text from prompt using real inference pipeline
    
    Args:
        prompt: input text
        model_url: HTTP endpoint (http://localhost:8000)
        tokenizer: HuggingFace tokenizer instance
        max_tokens: max new tokens to generate
        temperature: sampling temperature (higher = more random)
        top_k: top-k sampling parameter
        stop_tokens: stop generation if these tokens appear
    
    Returns:
        generated_text: complete prompt + generation
    """
    
    # Step 1: Tokenize prompt
    input_ids = tokenizer.encode(prompt)
    generated_tokens = []
    
    # Step 2: Generation loop (auto-regressive)
    for i in range(max_tokens):
        
        # Step 3: Request model inference
        tokens_to_send = input_ids + generated_tokens
        response = requests.post(
            f"{model_url}/api/infer",
            json={
                "tokens": tokens_to_send,
                "vocab_size": tokenizer.vocab_size,
            }
        )
        logits = response.json()["logits"]
        
        # Step 4: Convert logits → probabilities
        probabilities = softmax(logits)
        
        # Step 5: Sample next token
        next_token = sample_next_token(
            probabilities,
            top_k=top_k,
            temperature=temperature
        )
        generated_tokens.append(next_token)
        
        # Step 6: Check stop conditions
        if next_token in stop_tokens:
            break
        
        # Progress
        if (i + 1) % 10 == 0:
            partial_text = tokenizer.decode(
                input_ids + generated_tokens
            )
            print(f"Generated {i+1} tokens: {partial_text[:80]}...")
    
    # Step 7: Detokenize final output
    all_tokens = input_ids + generated_tokens
    generated_text = tokenizer.decode(all_tokens)
    
    return generated_text
```

---

## Part 4: Implementation Roadmap

### Phase 1: Dependency Setup (1-2 hours)

**Goal**: Get real tokenizer and dependencies installed

```bash
# Install HuggingFace transformers (real tokenizer)
pip install transformers torch

# Verify Qwen tokenizer loads
python3 -c "
from transformers import AutoTokenizer
tokenizer = AutoTokenizer.from_pretrained('Qwen/Qwen2.5-Coder-3B-Instruct')
print(f'Tokenizer loaded: vocab_size={tokenizer.vocab_size}')
"
```

**Checklist**:
- [ ] transformers library installed
- [ ] Tokenizer downloads successfully
- [ ] Vocabulary size is 32,000 (matches server)

### Phase 2: Update Test Framework (2-3 hours)

**Goal**: Replace mock tokenizer with real one

**Files to Update**:
1. `cmd/test_qwen_coder/main.go` → Add proper inference loop
   - Remove mock tokenizer
   - Add softmax implementation
   - Add multinomial sampling
   - Add detokenization
   - Add generation loop

**Key Changes**:
```go
// OLD (wrong)
func simpleTokenize(text string) []int {
    // Mock tokenization
}

// NEW (correct)
// Use subprocess to call Python tokenizer
func realTokenize(text string) []int {
    // Call: python3 -c "from transformers import..."
}
```

### Phase 3: Server Enhancement (1-2 hours)

**Goal**: Ensure server is truly running real inference

**Current Status**: axera_hybrid_server.py looks correct, but verify:

```python
# Check: Does server actually use model inference?
def infer(tokens):
    # Should call: logits = model.eval_logits(tokens)
    # NOT: return np.random.randn(...)
```

**Testing**:
```bash
# Send same tokens multiple times - should get DIFFERENT logits
curl -X POST http://localhost:8000/api/infer \
  -H "Content-Type: application/json" \
  -d '{"tokens": [101, 202, 303], "vocab_size": 32000}' | jq '.logits[0]'

curl -X POST http://localhost:8000/api/infer \
  -H "Content-Type: application/json" \
  -d '{"tokens": [101, 202, 303], "vocab_size": 32000}' | jq '.logits[0]'

# ✅ First and second should be IDENTICAL (deterministic)
# ❌ If different each time, server is using random number generator
```

### Phase 4: Integration Testing (2-3 hours)

**Goal**: Test full pipeline end-to-end

```bash
# 1. Start server
python3 cmd/axera_hybrid_server.py --model ~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf &

# 2. Run new test with real generation
./cmd/test_qwen_coder/test_qwen_coder \
  -server http://localhost:8000 \
  -prompt "def quicksort(arr):" \
  -max-tokens 20

# Expected output:
# Input: "def quicksort(arr):"
# Generated: "def quicksort(arr): if len(arr) <= 1: return arr; ..."
# ✅ Should produce coherent Python code (not garbage)
```

### Phase 5: Validation & Metrics (1-2 hours)

**Goal**: Verify production readiness

**Metrics to Track**:
- [ ] Token generation latency (should be 0.5-2 sec per token on ARM CPU)
- [ ] Output coherence (manual inspection of generated code)
- [ ] Stop token detection (model stops at natural break points)
- [ ] Memory usage (should not exceed 5 GB)
- [ ] Vocabulary coverage (all sampled tokens in 0-31999 range)

**Pass Criteria**:
- ✅ Generated code is syntactically valid (Python/JS/SQL/Go)
- ✅ Generation stops at reasonable points
- ✅ Repeated runs produce different outputs (not deterministic)
- ✅ No memory leaks over 100+ generations
- ✅ Latency acceptable for interactive use

---

## Part 5: Research References

### HuggingFace Transformers (Standard Practice)
- **Source**: https://huggingface.co/docs/transformers/generation_strategies
- **Key Pattern**: Greedy search vs. sampling (softmax + multinomial)
- **Implementation**: See `generate.py` example in custom generation section

### llama-cpp-python
- **Source**: https://github.com/abetlen/llama-cpp-python/blob/main/llama_cpp/llama.py
- **Key Property**: `model.eval_logits` returns numpy array of shape `(n_tokens, vocab_size)`
- **Pattern**: Extract last row → apply softmax → sample

### llama.cpp C++ Implementation
- **Pattern**: Forward pass → get logits → apply sampling strategy
- **Reference**: Main example implementation in llama.cpp repository

### Sampling Strategies
- **Greedy Search**: `argmax(logits)` - deterministic, may repeat
- **Top-k Sampling**: Only sample from top-k highest probability tokens
- **Nucleus (Top-p) Sampling**: Sample from smallest set of tokens with cumulative probability ≥ p
- **Temperature Scaling**: Control randomness via logit scaling

---

## Part 6: Quick Start Command

Once Phase 1-5 complete:

```bash
# Full production test
python3 cmd/test_qwen_coder/test_qwen_coder_production.py \
  --model ~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf \
  --server http://localhost:8000 \
  --test-cases 10 \
  --max-tokens 50 \
  --temperature 0.7

# Expected: Real generated code samples, not synthetic logits
```

---

## Critical Success Factors

1. **Proper Tokenizer**: Must use Qwen's BPE tokenizer, not mock character codes
2. **Softmax Stability**: Use max-trick to prevent overflow: `softmax(x - max(x))`
3. **Vocabulary Match**: Server vocab_size (32,000) must match tokenizer vocab_size
4. **Deterministic Testing**: Same tokens → same logits (proves real inference)
5. **Generation Loop**: Must be auto-regressive (feed each generated token back)

---

## Timeline Estimate

| Phase | Tasks | Time | Risk |
|-------|-------|------|------|
| 1 | Dependencies | 1-2h | Low |
| 2 | Test Framework | 2-3h | Medium (requires Go+Python integration) |
| 3 | Server Verify | 1-2h | Low (mostly validation) |
| 4 | Integration | 2-3h | Medium (debugging pipeline) |
| 5 | Validation | 1-2h | Low |
| **TOTAL** | | **8-12h** | **Medium** |

**Estimated**: Ready for production by end of week (Q4 2025)

---

## Next Immediate Action

**👉 START HERE**: Verify server is deterministic

```bash
# Run this exact command twice
curl -X POST http://localhost:8000/api/infer \
  -H "Content-Type: application/json" \
  -d '{"tokens": [101, 202, 303], "vocab_size": 32000}' | jq '.logits | .[0:3]'

# Copy the first 3 logits values
# Run again - they should be IDENTICAL

# ✅ If identical → Server uses real inference
# ❌ If different → Server uses random generation (needs fixing)
```

This will determine if server is already production-ready or needs debugging.
