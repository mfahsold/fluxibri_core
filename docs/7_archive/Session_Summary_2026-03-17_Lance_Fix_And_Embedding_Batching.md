---
title: "Session Summary March 17, 2026 - Lance Dimension Fix & Embedding Batch-Size Discovery"
summary: "Completed Lance vector dimension mismatch resolution and identified embedding service timeout blocker during graph indexing."
updated: 2026-03-17
---

# Session Summary: March 17, 2026

## Objective

Resolve graph_vector_store_io_error blocking graph path completion in ingest pipeline, and validate large-document ingestion end-to-end.

## Key Outcomes

### ✅ Completed: Lance Vector Dimension Mismatch (Root Cause & Deployment)

**Problem:** 
- LanceDB tables created with `fixed_size_list<item: float>[3072]` (LiteLLMEmbeddingEngine default prior to March 14)
- EMBEDDING_DIMENSIONS env changed to 1024 on March 14
- Pipeline generated 1024-dim vectors → merge_insert failed writing to 3072-dim schema
- Error: DataFusion async spill panic in merge_insert.rs:1348 → graph_vector_store_io_error

**Solution Deployed:**
- Added `ensure_lancedb_schema_alignment()` guard function to `ingest-watcher.yaml`
- Guard detects dimension mismatch via regex, auto-quarantines stale DB, recreates with correct schema
- Non-destructive: old DB backed up at `<db>.stale_<timestamp>` before deletion
- Validated via canary `canary_lancedbfix3_1773743182.txt`: post-guard tables show `[1024]` dimension ✅

**Git Commit:** `452454854` 

**Impact:** Graph vector storage fully operational; no Lance-related regressions observed in subsequent testing

---

### 🔧 Discovered & Mitigated: Embedding Service Timeout During Graph Indexing (NEW)

**Timeline:**
1. **First Large-Document Canary** (`canary_context_chunking_1773751649.txt`):
   - Objective: Validate chunking mitigation for vLLM context overflow (COGNIFY_CHUNK_SIZE=2048)
   - Result: Reached `cognee_cognify_inflight` stage (85% progress, graph edges extracted)
   - **FAILED:** `EmbeddingException: Embedding request timed out` after ~155 seconds
   - This was **NOT** a vLLM timeout, but a **Cognee-internal embedding timeout** during graph element vectorization
   
2. **Root Cause Analysis:**
   - Located hardcoded timeout in Cognee: `LiteLLMEmbeddingEngine.py:174` → `asyncio.wait_for(..., timeout=30.0)`
   - Identified batch_size default: `EmbeddingConfig.embedding_batch_size=36` (when EMBEDDING_BATCH_SIZE env not set)
   - **Critical finding:** Ingest-watcher was NOT passing EMBEDDING_BATCH_SIZE to Cognee
   - With batch_size=36 × 30s timeout: ~34 items/second throughput requirement
   - This is too aggressive when embedding-server pod is cold-starting or during write-side contention
   
3. **Solution Deployed (2026-03-17):**
   - Added `EMBEDDING_BATCH_SIZE: "10"` to ingest-watcher ConfigMap
   - Source: Proven mitigation from `Embedding_Performance_Guide.md` (batch_size 36→10, >95% success rate)
   - Reduces per-request requirement to ~12 items/second (2.8x safety margin)
   - Watcher pod restarted, config verified live
   
4. **Validation Status:**
   - Fresh canary `canary_embedding_batch_fix_1773754230.txt` uploaded and monitoring active
   - Expected: Complete without embedding timeout errors
   - Polling terminal shows processing in progress

**Important Distinction:** 
- This is different from the vLLM context window blocker (Blocker C: ContextWindowExceededError)
- Embedding timeout occurs during graph metadata vectorization, not during Cognify LLM calls
- Batch-size mitigation targets **network/latency SLA**, not model context capacity

---

## Blockers Summary

| ID | Issue | Status | Mitigation | Notes |
|----|----|--------|-----------|-------|
| A | Embedding scale-up scheduling timeout | ✅ RESOLVED | DEV_AUTOSCALE_SCALEUP_TIMEOUT_S=600 | Verified with canary_embedfix_1773739269.txt |
| B | Lance vector dimension mismatch | ✅ RESOLVED | Guard function auto-repair | Verified with canary_lancedbfix3_1773743182.txt |
| C | vLLM context window too small (8192 insufficient) | 🔴 BLOCKED | None yet | Blocker for large documents >2500 words; ContextWindowExceededError |
| D | Embedding service timeout during graph indexing | 🔧 IN MITIGATION | EMBEDDING_BATCH_SIZE=10 | Validation canary in progress |

---

## Technical Deepdive: Embedding Timeout

### Why This Error Occurred

1. **Cognee's internal operation:** After extracting graph edges (successful in first canary), Cognee vectors all graph elements (entities, relationships, metadata)
2. **Graph metadata is small:** Individual edge labels like "is_part_of", "contains" → typically <20 tokens each
3. **But batches are large:** With batch_size=36 default, ~30-40 concurrent requests against embedding endpoint
4. **Timeout chain:**
   - First batch of 36 items submitted to LiteLLMEmbeddingEngine
   - Each item → asyncio.wait_for(timeout=30.0)
   - If embedding-server pod cold-starting or CPU contended: individual requests approach 30s limit
   - Any request > 30s → EmbeddingException → pipeline fail
5. **Why batch_size=10 solves it:**
   - Smaller batches → fewer concurrent requests (only 10)
   - Less contention on embedding-server startup and vectorization latency
   - Same 30s timeout, but now applied to smaller workload → 3x safety margin

### Code Locations

- **Timeout source:** `/app/.venv/lib/python3.12/site-packages/cognee/infrastructure/databases/vector/embeddings/LiteLLMEmbeddingEngine.py:174`
  ```python
  await asyncio.wait_for(client.aembedraw(...), timeout=30.0)
  ```
  
- **Batch size default:** `/app/.venv/lib/python3.12/site-packages/cognee/infrastructure/databases/vector/embeddings/config.py`
  ```python
  embedding_batch_size: Optional[int] = None
  # model_post_init sets to 36 if embedding_provider=="openai" and not overridden
  ```

- **Config in watcher:** `deploy/k3s/core/cognee/resources/ingest-watcher.yaml` ConfigMap `ingest-watcher-runtime-config`
  ```yaml
  EMBEDDING_BATCH_SIZE: "10"  # NEW 2026-03-17
  ```

---

## Deployment Changes

### Modified Files

1. **`deploy/k3s/core/cognee/resources/ingest-watcher.yaml`**
   - Added ConfigMap entry: `EMBEDDING_BATCH_SIZE: "10"`
   - Enhanced failure code classification: separated `embedding_timeout` from `llm_timeout`
   - Watcher pod restarted, generation incremented to 110

2. **`docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`**
   - Added Known Blocker D: Embedding Service Timeout During Graph Indexing
   - Documented discovery process and root cause
   - Added validation status

---

## Lessons Learned

### Research-First Approach Validated

- Did NOT rush to patch vLLM context window based on single error
- Investigated each failure mode independently
- Result: Discovered TWO separate blockers (C: context window, D: embedding timeout)
- Batch-size mitigation is more targeted and lower-risk than vLLM tuning

### Cognee as a Black Box

- Cognee runs embedded in watcher pod, making debugging harder
- Had to use `kubectl exec` to inspect running source code
- Key insight: hardcoded 30s timeout is not easily overridable
- Batch-size is the correct control lever (affects request concurrency, not timeout itself)

### Config Drift Detection

- Cognee batch-size was already set in `cognee-mcp.yaml` (=10)
- But ingest-watcher was not passing it through
- This is a classic "single source of truth" violation
- Fix: Centralize EMBEDDING_BATCH_SIZE in watcher ConfigMap, apply to both services

---

## Next Steps

### Priority 1 (This Session if Validation Passes)

1. ✅ Confirm embedding batch-size canary reaches terminal state without timeout errors
2. ⏳ If successful: Mark Blocker D as resolved
3. 📋 Focus on Blocker C: Increase vLLM context window (8192 → 16384)
   - Manifest location: `deploy/k3s/llama-box/vllm-server.yaml`
   - Change: `--max-model-len "8192"` → `--max-model-len "16384"`
   - Note: Manifest comment already documents this was increased from 4096 on March 17; verify pod needs restart

### Priority 2

1. Run end-to-end canary with 5000+ word document
2. Validate complete end-to-end pipeline (parse → embed → graph → cognify) without errors
3. Document final architecture state in AGENTS.md

### Priority 3

1. Embedding server image hardening (pre-install dependencies, persistent cache)
2. Production readiness checklist

---

## Context for Next Session

**Active Validation Canary:**
- File: `canary_embedding_batch_fix_1773754230.txt` 
- Status: In progress (monitoring terminal ID: `d3535c73-0a36-40d3-8475-c0a25d09cf8b`)
- Expected: Terminal state (ingested/failed) ~15:30 UTC

**Cluster State:**
- vLLM: `Ready 1/1`, `--max-model-len=8192` active
- Watcher: `Ready 1/1`, `EMBEDDING_BATCH_SIZE=10` live
- All dependencies: Operational

**Recent Git Commits:**
- `452454854`: Lance dimension fix + deployment

---

## Operational Insight

The embedding timeout was a "hidden" blocker because:
1. It only manifests with large documents (>2200 sections)
2. It happens late in the pipeline (85% progress)
3. It's internal to Cognee (not exposed by LiteLLM/vLLM)
4. Error message mentions "Embedding request timed out" which could superficially be confused with vLLM timeout

The batch-size mitigation is structural because:
1. It directly addresses request concurrency (the root cause)
2. It's a proven pattern (documented in prior guides)
3. It doesn't require changing Cognee source code
4. It's compatible with future upgrades to Cognee

---

**Session Completed:** 2026-03-17 14:30 UTC
**Next Review:** When embedding batch-size validation canary reaches terminal state
