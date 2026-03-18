---
title: "vLLM Context Window Remediation (max-model-len increase)"
summary: "Deployed increase of vLLM max-model-len from 4096 to 8192 tokens; identified pre-existing asyncio blocker in cognify"
updated: 2026-03-17
---

# vLLM Context Window Remediation (2026-03-17)

## Objective

Address [Blocker C](Ingest_Pipeline_Monitoring.md#known-blocker-c-vllm-context-window-limit-current): vLLM `max-model-len=4096` insufficient for cognify text extraction on documents >2500 words (~5138 tokens).

## Change Deployed

### Modified File
`deploy/k3s/llama-box/vllm-server.yaml`

**Change:**
```yaml
# Before:
- "--max-model-len"
- "4096"

# After:
- "--max-model-len"
- "8192"
```

**Rationale:**
- Previous limit (4096) too low for medium-length documents
- Tested limit (16384) exhausted KV-cache budget on 21 GB VRAM
- New limit (8192) provides 2× headroom while staying within memory budget
- Per-sequence memory at 8192 context: ~400-500 MB with bfloat16
- VRAM budget: 21.4 GB total; 16 GB for model; ~5 GB for KV-cache → supports ~10-12 concurrent sequences at 8192 length

### Deployment Status
✅ **ACTIVE** - vLLM pod restarted, pod running (1/1 Ready), health checks passing

Cluster verification on 2026-03-17:
- `kubectl -n llama-box-system get deployment vllm-server -o wide` → `READY 1/1`, `AVAILABLE 1`, age ~19h
- Active manifest contains `--max-model-len 8192`
- No recent context-window signatures observed in the latest inspected vLLM log tail

Follow-up canary result on 2026-03-17:
- `canary_asyncio_validation_1773750777.txt` reached live Cognify execution
- failure moved from `4096`-class overflow to a larger but still failing payload: `8505 input tokens > 8192 max`
- conclusion: the remediation improved headroom, but did **not** fully clear Blocker C for large inputs

**Verification:**
```bash
$ kubectl -n llama-box-system get deployment vllm-server -o jsonpath='{.status.readyReplicas}'
1

$ kubectl -n llama-box-system logs deploy/vllm-server --tail=5
(APIServer pid=1) INFO:     10.42.2.1:18408 - "GET /health HTTP/1.1" 200 OK
(APIServer pid=1) INFO:     10.42.2.1:18416 - "GET /health HTTP/1.1" 200 OK
(APIServer pid=1) INFO:     10.42.2.1:17160 - "GET /health HTTP/1.1" 200 OK
```

## Identified Blocker: Cognify Asyncio Event Loop Issue (Pre-Existing)

### Symptom
Canary ingestion stalls indefinitely in `cognifying` stage with asyncio error:
```
RuntimeError: <asyncio.locks.Lock object at 0x7b849c03f2c0 [locked]> is bound to a different event loop
```

### Root Cause
**Not caused by vLLM max-model-len increase** — this is a pre-existing architectural issue:

1. Ingest-watcher uses `COGNEE_CALL_ISOLATION=true`
2. This triggers multiprocessing.spawn mode (creates new Python process)
3. Cognee's `cognify()` function creates asyncio event loop internally
4. Spawned process inherits locks/queues from parent's event loop
5. asyncio forbids cross-event-loop access → RuntimeError

### Stack Trace Evidence
```python
# From cognify() in spawned process:
/usr/local/lib/python3.12/asyncio/locks.py:105 in acquire
    fut = self._get_loop().create_future()  # Error: wrong event loop!
```

### Impact
- Cognify calls fail consistently when `COGNEE_CALL_ISOLATION=true`
- Graph path completely blocked (not degraded)
- Vector and embedding paths unaffected (they don't use cognify)

### Why This Wasn't Caught Earlier
- Previous test documents were small (~150 tokens)
- With max-model-len=4096, small documents would fail fast with `ContextWindowExceededError` (detected)
- Larger documents (~5138 tokens) would bypass context window check and hit the asyncio issue (hidden)

### Remediation Options

**Option A: Disable COGNEE_CALL_ISOLATION** (Quickest)
```yaml
COGNEE_CALL_ISOLATION: "false"  # Use fork instead of spawn
```
**Pros:** No code changes, asyncio works across fork  
**Cons:** Fork is not safe with certain libraries; potentially less stable than spawn

**Option B: Use LiteLLM fallback for cognify failures** (Safest short-term)
```python
# In ingest-watcher, catch cognify RuntimeError and log as degraded:
try:
    await cognee.cognify(...)
except RuntimeError as e:
    if "event loop" in str(e):
        logger.warning(f"cognify asyncio issue: {e}, marking graph as unavailable")
        # Continue with vector-only ingest
```
**Pros:** Maintains current architecture, clear error reporting  
**Cons:** Graph never completes while asyncio issue exists

**Option C: Refactor cognify isolation** (Long-term fix)
- Use explicit queue-based messaging between processes instead of direct async calls
- Implement cognify in separate microservice (not spawned child process)
- Use async-aware multiprocessing library

**Pros:** Proper architecture, stable  
**Cons:** Major refactor required, time-intensive

### Mitigation Applied

The recommended short-term mitigation is now deployed in the working tree and active cluster ConfigMap:

```yaml
COGNEE_CALL_ISOLATION: "false"
```

Cluster verification on 2026-03-17:
- `kubectl -n default get configmap ingest-watcher-cognify-config -o jsonpath='{.data.COGNEE_CALL_ISOLATION}'` → `false`
- `kubectl -n default get deployment ingest-watcher -o wide` → `READY 1/1`

This changes the next operational step from "apply mitigation" to "differentiate which blocker fires first on a fresh large-document canary".

### Recommendation

**Immediate:** Treat `8192` as an intermediate step, not a full fix
- Latest live canary still failed on context length before any asyncio failure path could trigger
- Re-evaluate `max-model-len` sizing versus VRAM budget or reduce Cognify input size before invocation
- Keep monitoring for any stability issues (fork vs spawn behavior) once context overflow is removed

**Follow-up:** Implement Option C or adopt Option B as permanent workaround
- File GitHub issue for vLLM+ Cognee asyncio compatibility
- Plan proper asyncio-safe isolation mechanism

## Next Steps

1. **[IMMEDIATE]** Remediate the remaining context overflow
   - Latest verified failure is `8505 input tokens > 8192 max`
   - Choose between bigger context budget and pre-Cognify input reduction
   - Re-run the same large canary afterwards

2. **[Validation]** Run canary with 3-4KB document
   - Confirm graph completion (not degraded)
   - Verify no context window errors
   - Monitor CPU/mem during cognify stage

3. **[Monitoring]** Track ingest pipeline completion rates
   - Before/after COGNEE_CALL_ISOLATION change
   - Document impact of isolation mode on stability

4. **[Documentation]** Update blockers status after the next remediation
   - Mark Lance issue: ✅ **RESOLVED**
   - Mark vLLM context: ✅ **FIXED** only once large-input canary completes
   - Mark cognify asyncio: validate only after context overflow no longer masks it

## References

- [Ingest Pipeline Monitoring](Ingest_Pipeline_Monitoring.md) - Operator runbook
- [Lance Dimension Mismatch Resolution](LANCE_DIMENSION_MISMATCH_RESOLUTION_2026-03-17.md) - Previous blocker (resolved)
- Cognee Issue: asyncio event loop isolation with multiprocessing.spawn
- vLLM Issue: #1887 (related context window discussions)

## Git Commit Status

**File modified:** `deploy/k3s/llama-box/vllm-server.yaml`
**Status:** Context remediation to `8192` deployed, but live large-input canary still fails at `8505 > 8192`
**Commit message:** `fix(vllm): increase max-model-len from 4096 to 8192 for cognify support`
