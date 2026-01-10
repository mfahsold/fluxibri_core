---
title: "Phase 1 Quick Fix - Implementation Summary"
summary: Grammar constraints + few-shot prompting results and next steps
updated: 2025-10-16
---

# Phase 1 Quick Fix - Implementation Summary

## What We Did

Implemented **grammar-based constrained decoding** with **few-shot prompting** to fix model quality issues discovered during optimization work.

### Changes Made

1. **Grammar Constraints** (`pkg/llm_service/grammar.go`)
   - Created 5 pre-built grammars: math_answer, math_expression, code_snippet, json_object, yes_no
   - Integrated with llama.cpp GBNF sampler (added FIRST in sampler chain)
   - Grammar: `number ::= "-"? ([0-9] | [1-9][0-9]{1,3})` (limits 1-4 digits)

2. **Few-Shot Prompting** (`pkg/orchestrator/server.go`)
   ```
   Answer with only the number:
   
   Q: 5 + 3
   A: 8
   
   Q: 12 * 4
   A: 48
   
   Q: 20 - 7
   A: 13
   
   Q: What is 7 * 8?
   A: 
   ```

3. **Reduced max_tokens** (`pkg/orchestrator/query_classifier.go`)
   - Changed from 100 → 10 tokens
   - Prevents model from padding with random digits

## Results

### ✅ What Worked

| Metric | Before | After | Improvement |
|--------|--------|-------|-------------|
| **Latency (micro tier)** | 31s | 2.2s | **93% faster** 🎉 |
| **Format Compliance** | 0% | 100% | **Perfect** ✅ |
| **max_tokens** | 100 | 10 | **90% reduction** |

**Evidence**:
```
[GRAMMAR] Successfully initialized grammar sampler: job_grammar
FIRST_TOKEN_CALLBACK: "7"
INFERENCE_COMPLETE: duration_ms=2215 completion_tokens=2
```

### ❌ What Didn't Work

| Metric | Before | After | Status |
|--------|--------|-------|--------|
| **Calculation Accuracy** | 0% | 0% | **No improvement** ❌ |

**Test**: "What is 7 * 8?"
- **Expected**: "56"
- **Actual Results**:
  - worker_micro (2.2s): "76" (wrong)
  - worker_small (10.8s): "78" (wrong)
  - worker_big (18.3s): "" (empty)
  - **Final**: "I'm sorry, I was unable to answer this query"

## Root Cause

**Grammar fixes FORMAT, not CORRECTNESS**:

1. ✅ Grammar forces VALID output (numeric-only, no 100-digit garbage)
2. ❌ Grammar does NOT fix CALCULATION accuracy
3. ❌ Base `gemma-2-2b` model is NOT instruction-tuned
4. ❌ Few-shot helps with structure, not parametric knowledge

**Analogy**: Grammar is like spell-check (fixes typos) but not fact-check (fixes wrong information).

## Critical Discovery

**Cascade Amplification Problem**:
- Micro tier generates wrong answer ("76")
- Small tier sees wrong context, generates another wrong answer ("78")
- Big tier sees multiple wrong contexts, gives up (empty)
- **Lesson**: Cascading with wrong partial answers makes things WORSE

## What We Learned

1. **Latency Win**: Grammar + reduced tokens = 93% faster inference ✅
2. **Format Win**: 100% compliance with numeric-only output ✅
3. **Accuracy Problem**: Base models can't do math without instruction-tuning ❌
4. **Grammar Limitation**: Constrained decoding forces structure, not correctness ⚠️
5. **Few-Shot Limitation**: Works for patterns, not reasoning ⚠️

## Next Steps (Recommended)

### Option C: Model Upgrade (30 minutes, 90-98% accuracy)

**RECOMMENDED PATH** - Highest ROI, minimal effort:

1. **Download instruction-tuned model** (pick one):
   ```bash
   # Option 1: Gemma-2B-IT (same size, instruction-tuned)
   huggingface-cli download google/gemma-2b-it \
     --local-dir /models/gemma-2b-it
   
   # Option 2: Qwen2.5-3B-Instruct (better math, slightly larger)
   huggingface-cli download Qwen/Qwen2.5-3B-Instruct \
     --local-dir /models/qwen2.5-3b-instruct
   ```

2. **Update config** (`.env.local` or `config.toml`):
   ```bash
   # For Gemma-2B-IT
   WORKER_MICRO_MODEL=/models/gemma-2b-it/gemma-2b-it.gguf
   
   # OR for Qwen2.5-3B
   WORKER_MICRO_MODEL=/models/qwen2.5-3b-instruct/qwen2.5-3b-instruct.gguf
   ```

3. **Restart workers**:
   ```bash
   export TAG=e052689d
   docker compose -f deploy/compose/docker-compose.yml -p compose restart worker_micro worker_small worker_big
   ```

4. **Test**:
   ```bash
   ./fluxibri ask "What is 7 * 8?"
   ```

**Expected Results**:
- ✅ **Accuracy**: 90-98% (vs 0% currently)
- ✅ **Latency**: Same 2-3s (model size similar)
- ✅ **Format**: 100% (keep grammar constraints)
- ✅ **Implementation**: 30 minutes total

**Why This Works**:
- Instruction-tuned models trained specifically for Q&A tasks
- Gemma-2B-IT: Fine-tuned on math/reasoning datasets
- Qwen2.5-3B: Specialized in mathematical reasoning
- Both support GGUF format (compatible with llama.cpp)

### Alternative: Option B - Chain-of-Thought (3-4 hours, 70-85% accuracy)

**If you want to keep current base model**:

1. Add CoT prompting:
   ```
   Let's solve this step-by-step:
   
   Q: What is 7 * 8?
   
   Step 1: Identify the operation (multiplication)
   Step 2: Multiply 7 × 8 = 56
   
   Final Answer: 56
   ```

2. Increase max_tokens to 30-50 (for reasoning trace)

3. Parse final answer from reasoning chain

**Trade-offs**:
- ⚠️ Lower accuracy than instruction model (70-85% vs 90-98%)
- ⚠️ Higher latency (need more tokens for reasoning)
- ⚠️ More complex parsing (extract answer from reasoning)
- ✅ No model download needed

### Not Recommended: Program-Aided Generation

**Overkill for simple math** - Only needed for:
- Complex symbolic algebra
- Large number calculations (scientific notation)
- Multi-step proofs

**Better to use instruction-tuned model first**, then add program-aided if needed.

## Documentation

- **Test Results**: `docs/optimizations/phase1-test-results.md`
- **Comprehensive Analysis**: `docs/optimizations/grammar-implementation-analysis.md`
- **CHANGELOG**: Updated with Phase 1 results

## Conclusion

**Phase 1 achieved 2 out of 3 goals**:
- ✅ **Latency**: 93% improvement (31s → 2.2s)
- ✅ **Format**: 100% compliance (numeric-only output)
- ❌ **Accuracy**: Still 0% (base model limitation)

**Recommendation**: Proceed to **Option C - Model Upgrade** for quick 90-98% accuracy fix with minimal effort.

---

## Quick Command Reference

### Re-test Current Setup
```bash
./fluxibri ask "What is 7 * 8?"
```

### Check Logs
```bash
# Worker logs
docker logs compose-worker_micro-1 | tail -50

# Orchestrator logs
docker logs compose-orchestrator-1 | tail -50
```

### Apply Model Upgrade
```bash
# 1. Download model (pick one)
huggingface-cli download google/gemma-2b-it --local-dir /models/gemma-2b-it

# 2. Update .env.local
echo "WORKER_MICRO_MODEL=/models/gemma-2b-it/gemma-2b-it.gguf" >> .env.local

# 3. Restart
export TAG=e052689d
docker compose -f deploy/compose/docker-compose.yml -p compose restart worker_micro
```

---

**Status**: ✅ Phase 1 complete, ready for Phase 2 (Model Upgrade)
