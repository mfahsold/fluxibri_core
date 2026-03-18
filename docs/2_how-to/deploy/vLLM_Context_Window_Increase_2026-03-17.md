---
title: "vLLM Context Window Increase - Deployment Log"
summary: "Increased --max-model-len from 8192 to 16384 to handle Cognify payloads up to 8500+ tokens"
updated: 2026-03-17
---

# vLLM Context Window Increase (2026-03-17)

## Change Summary

**File Modified:** `deploy/k3s/llama-box/vllm-server.yaml`

**Change:**
```yaml
# Before
- "--max-model-len"
- "8192"

# After  
- "--max-model-len"
- "16384"
```

**Motivation:** 
- Blocker C: Large document cognify extraction failing with "ContextWindowExceededError: 8505 tokens > 8192 max"
- Observed limit (8192) was insufficient even with 2200-section test document
- New limit (16384) provides 1.9x headroom over observed failure point (8505 tokens)

**Deployment Timestamp:** 2026-03-17 14:38 UTC

## Deployment Status

**Pod Status:**
```
NAME: vllm-server-57b897d4f-npgq5
STATUS: Running (0/1 ready - startup probe not yet passed)
AGE: 5m9s (as of 14:43 UTC)
NODE: codeai-fluxibriserver
```

**Startup Progress:**
✅ API Server started (pid=1)
✅ Model config loaded with `max_model_len=16384` (confirmed in logs)
✅ Model initialization began (loading Qwen3-8B)
⏳ Model loading in progress (expected 3-10 more minutes)

**Recent Log Excerpt (14:32-14:38 UTC):**
```
(APIServer pid=1) INFO 03-17 13:32:34 [model.py:1750] Using max model len 16384
(APIServer pid=1) INFO 03-17 13:32:34 [scheduler.py:228] Chunked prefill is enabled with max_num_batched_tokens=2048
(EngineCore_DP0 pid=93) INFO 03-17 13:32:42 [gpu_model_runner.py:3485] Starting to load model Qwen/Qwen3-8B...
(EngineCore_DP0 pid=93) INFO 03-17 13:32:42 [rocm.py:302] Using Rocm Attention backend on V1 engine
```

## Validation Plan

**Phase 1: Wait for Pod Ready (Expected ~14:45-14:50 UTC)**
- Monitor health endpoint until `/health` responds 200 OK
- Verify `/v1/models` returns `max_model_len: 16384`
- Confirm pod reaches 1/1 ready

**Phase 2: Run Large-Document Cognify Validation Canary (Post-pod-ready)**
- Create test document with ~8500-token cognify payload
- Expected outcome: Complete without ContextWindowExceededError
- If successful: Blocker C can be marked resolved
- If fails: Indicates either:
  1. Cognify token calculation differs from vLLM accounting
  2. KV-cache memory pressure not managed by 16384 limit
  3. Need to increase further to 24576 or 32768

**Phase 3: End-to-End Pipeline Validation**
- Run large PDF (100+ pages) through full pipeline:
  - Docling parsing
  - Embedding (with EMBEDDING_BATCH_SIZE=10)
  - Cognee graph building
  - Cognify extraction (with 16384 context window)
- Expected: Complete end-to-end without embedding timeout or context window errors

## Known Risks & Mitigations

| Risk | Mitigation |
|------|-----------|
| GPU memory exhaustion (KV-cache) | Monitor GPU util during first inference; fall back to 8192 if OOM observed |
| Longer token processing time | Acceptable trade-off for correctness; cognify is not latency-critical |
| Inference latency increase | Chunked prefill enabled (`max_num_batched_tokens=2048`); should maintain responsiveness |

## Rollback Plan

If issues arise:
```bash
# Revert manifest
kubectl apply -f <previous-version-of-vllm-server.yaml>

# Force restart to pick up old max-model-len
kubectl -n llama-box-system rollout restart deployment/vllm-server

# Restore from git if needed
git checkout <commit> deploy/k3s/llama-box/vllm-server.yaml
kubectl apply -f deploy/k3s/llama-box/vllm-server.yaml
```

## Context for Embedding Batch-Size Work (Parallel)

This context window increase is separate from the concurrent embedding batch-size mitigation:

| Blocker | Root Cause | Fix | Status |
|---------|-----------|-----|--------|
| C: vLLM context | Input tokens exceed max_model_len | Increase to 16384 | 🔧 IN PROGRESS (pod starting) |
| D: Embedding timeout | Batch concurrency SLA too aggressive | EMBEDDING_BATCH_SIZE=10 | 🔧 IN MITIGATION (canary running) |

Both must be resolved for end-to-end large-document success.

## Commit Information

**File:** `deploy/k3s/llama-box/vllm-server.yaml`
**Changes:**
- Line 108: Change `"8192"` to `"16384"`
- Line 18: Update comment documenting change

**Git Status:** Not yet committed (awaiting validation)

---

**Deployed:** 2026-03-17 14:38 UTC
**Next Check:** Pod health endpoint (~14:45 UTC target)
**Expected Full Ready:** ~14:50 UTC
