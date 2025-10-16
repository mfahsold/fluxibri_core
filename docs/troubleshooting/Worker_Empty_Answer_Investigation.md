---
title: "Worker Empty Answer Root Cause Investigation"
summary: Investigation of why workers produce empty answers with confidence=0 for simple math queries
updated: 2025-10-16
---

## Problem Statement

Queries like "What is 7 * 8?" take 30+ seconds and return:
```json
{
  "total_latency_ms": 31350,
  "final_confidence": 0,
  "answer_length": 0,
  "answer": "I'm sorry, I was unable to answer this query."
}
```

## Investigation Findings

### Root Cause: Token Limit Too Small

**The model is working correctly** - it generates appropriate text but gets truncated by `max_tokens` limit.

#### Evidence from Logs

**Query:** "Calculate 7 * 8"

**Cascade Timeline:**
1. **Micro tier** (2.2s, max_tokens=10):
   - Generated: `"\nTo calculate 7 * 8, we"` (10 tokens, cut off)
   - Truncated output: `"\nTo calculate 7 * 8, we"` (23 chars)
   - Confidence: 0 (incomplete sentence)

2. **Small tier** (11s, max_tokens=10):
   - Generated: `"To calculate the product of 7 and 8"` (cut off)
   - Truncated output: `"To calculate the product of 7 and 8"` (35 chars)
   - Confidence: 0 (no actual answer)

3. **Big tier** (17s, max_tokens=10):
   - Generated: EMPTY (likely hit max_tokens=0 or timeout)
   - Output: `""` (0 chars)
   - Confidence: 0

**Total time:** 30.4 seconds across 3 tier escalations

### Token Stream Evidence

From worker_micro logs (job `f4e5c7fc-e2b1-43d1-9776-ca9d8d0b67bc-attempt1`):

```
Token 1: "\n"
Token 2: "To"
Token 3: " calculate"
Token 4: " "
Token 5: "7"
Token 6: " *"
Token 7: " "
Token 8: "8"
Token 9: ","
Token 10: " we"
[GENERATION_COMPLETED] emitted_tokens: 10
```

**The model was generating correct text** but hit the 10-token limit!

## Why This Happens

### 1. Math Query Configuration

From orchestrator logs:
```json
{
  "query_type": "math",
  "temperature": 0,
  "max_tokens": 10,  // ← THIS IS THE PROBLEM
  "min_p": 0
}
```

**10 tokens is too small** for most explanatory responses. The model needs:
- 5-10 tokens for preamble ("To calculate...")
- 5-10 tokens for the actual answer
- 5-10 tokens for context/explanation

**Minimum viable:** 20-30 tokens
**Recommended:** 50-100 tokens for math

### 2. Model Behavior Pattern

The small model (Gemma 2B) generates **tutorial-style responses** instead of direct answers:

**Current output pattern:**
```
"To calculate 7 * 8, we multiply 7 by 8..."
```

**Desired output pattern:**
```
"56"
```

**This is documented behavior** - see `docs/optimizations/constrained-decoding-guide.md` for solutions.

### 3. Confidence Scoring Issue

The confidence estimator correctly scores these as LOW confidence because:
- Incomplete sentences (truncated mid-thought)
- No numeric answer present
- No clear resolution

**The confidence scoring is working as designed** - it's detecting garbage output.

## Impact Analysis

### Performance Breakdown

For a simple math query:
- **Micro tier:** 2.2s (generates partial text, confidence=0)
- **Escalation to Small:** 11s (generates more partial text, confidence=0)
- **Escalation to Big:** 17s (times out or generates nothing)
- **Total:** 30+ seconds

**Each tier fails** → cascade escalates → wasted time

### Why Cascade Fails

The cascade logic expects:
- `confidence >= 0.7` to accept answer
- Truncated text scores `confidence = 0`
- Escalates to next tier
- Repeat 3 times

**The cascade is working correctly** - it's escalating because the output IS garbage.

## Solutions

### Immediate Fix (< 1 hour): Increase max_tokens

**File:** `pkg/orchestrator/server.go` (query classification logic)

**Current:**
```go
if queryType == "math" || queryType == "code" {
    maxTokens = 10  // Too small!
    temperature = 0.0
}
```

**Recommended:**
```go
if queryType == "math" || queryType == "code" {
    maxTokens = 100  // Allow full explanations
    temperature = 0.0
}
```

**Expected impact:**
- Micro tier completes successfully
- No cascade escalation
- **30s → 2-3s** (90% reduction)

### Short-term Fix (4-6 hours): Constrained Decoding

Implement grammar-based output constraints (see `docs/optimizations/constrained-decoding-guide.md`):

**For math queries:**
```
Answer: <number>
```

**Benefits:**
- **90-100% format compliance**
- Direct numeric answers (no preamble)
- **10-30% latency reduction** (token fast-forward)
- No cascade escalation

**Implementation:** See constrained decoding guide for llama.cpp GBNF integration.

### Medium-term Fix (1-2 hours): Few-Shot Prompting

Add 2-3 examples to math/code prompts:

```
Q: What is 5 + 3?
A: 8

Q: Calculate 12 * 4
A: 48

Q: {user_query}
A:
```

**Expected improvement:** 40-60% success rate (better than current 0%)

### Long-term Fix (2-4 hours): Model Upgrade

Replace Gemma-2B with instruction-tuned model:
- Gemma-2B-Instruct
- Qwen2.5-3B-Instruct
- Phi-3-mini-Instruct

**Benefits:**
- 70-90% format compliance
- Better instruction following
- Direct answers without explanations

## Testing Recommendations

### 1. Quick Validation (5 minutes)

After increasing `max_tokens` to 100:

```bash
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "default",
    "messages": [{"role": "user", "content": "What is 7 * 8?"}],
    "stream": false
  }'
```

**Expected:**
- Response time: < 5 seconds
- Answer contains: "56"
- No cascade escalation

### 2. Comprehensive Testing

Test cases from `docs/optimizations/constrained-decoding-guide.md`:

```bash
# Math queries
"What is 15 + 27?"  # Expected: 42
"Calculate 144 / 12"  # Expected: 12
"What is 9 * 7?"  # Expected: 63

# Code queries
"Write a Python function to add two numbers"
"How do I reverse a string in JavaScript?"
```

**Success criteria:**
- All queries complete in < 5 seconds
- Answers contain correct information
- No cascade escalation to big tier

## Logging Improvements Added

Enhanced logging in `pkg/simpleworker/simpleworker.go`:

```go
// Added logs:
🚀 STARTING_GENERATION - Shows prompt, max_tokens, temperature
🔍 FIRST_TOKEN_CALLBACK - Confirms generation started
🏁 GENERATION_COMPLETED - Shows emitted tokens, duration
📝 ANSWER_EXTRACTED - Shows final answer length and preview
📦 RESULT_MARSHALED - Shows serialized result
```

**Benefits:**
- Track token-by-token generation
- See where truncation occurs
- Debug confidence scoring
- Measure exact generation time

## Conclusion

**The system is working correctly** - it's detecting and escalating garbage output.

**The root cause is configuration:**
- `max_tokens=10` is too small for explanatory responses
- Small model generates preambles instead of direct answers

**Immediate action:** Increase `max_tokens` to 100 for math/code queries

**Long-term action:** Implement constrained decoding for guaranteed format compliance

## Related Documentation

- [Constrained Decoding Guide](../optimizations/constrained-decoding-guide.md) - GBNF grammar implementation
- [Performance Optimization Summary](../optimizations/performance-optimization-summary.md) - Overall optimization strategy
- [Adaptive Retrieval Implementation](../optimizations/adaptive-retrieval-implementation.md) - Retrieval bypass (working!)

## References

- Orchestrator cascade logic: `pkg/orchestrator/worker_cascade.go`
- Worker generation: `pkg/simpleworker/simpleworker.go`
- Query classification: `pkg/orchestrator/server.go:498`
- Confidence estimation: `pkg/orchestrator/worker_cascade.go:estimateConfidence()`
