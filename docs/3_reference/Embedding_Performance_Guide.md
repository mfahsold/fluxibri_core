---
title: "Embedding Performance & Stability Guide"
summary: "Mitigations and validation steps for stable large-document embedding ingestion"
updated: 2026-03-07
---

# Embedding Performance & Stability Guide

**Status:** Active Mitigation (2026-03-07)  
**Priority:** Medium (affects large document processing)  
**Severity:** Low (workaround available)

---

## Problem Statement

When processing large documents (>100 pages) through Open WebUI's RAG pipeline, embedding generation fails with "Server disconnected" errors:

```
ERROR: Server disconnected
ERROR: list index out of range
INFO: embeddings generated 5 for 98 items  ← Only 5% complete
```

**Impact:**
- Documents can't be fully indexed for Q&A
- Processing appears to complete but RAG queries return incomplete results
- No user-visible error (silent failure)

---

## Root Cause Analysis

### Technical Flow

1. Open WebUI chunks document into 98 segments (500 chars each)
2. Sends batch embedding request to LiteLLM proxy
3. LiteLLM forwards to embedding-server
4. **Connection timeout during large batch processing**
5. Open WebUI receives partial results (5/98)
6. Index mismatch → "list index out of range"

### Contributing Factors

| Factor | Default | Issue |
|--------|---------|-------|
| Batch Size | 36 chunks | Too large for slow embedding models |
| LiteLLM Timeout | 10s | Insufficient for 36 × 1024-dim embeddings |
| Network Buffer | Default | Small batches exceed TCP window |
| Retry Logic | 2 attempts | Too few for transient failures |

---

## Mitigations Implemented (2026-03-07)

### 0. Direct RAG Embedding Endpoint (Hotfix) ✅

**Change:** OpenWebUI RAG embeddings bypass LiteLLM and call embedding-server directly.

**File:** `deploy/compose/docker-compose.yml`

```yaml
RAG_OPENAI_API_BASE_URL: "http://embedding-server:8000/v1"
```

**Why:**
- Eliminates LiteLLM router cooldown/404 edge cases for embeddings
- Keeps chat/completions on LiteLLM, but routes RAG embeddings to the stable backend
- Removes the `429/404 -> embeddings generated 0/Y -> list index out of range` chain

---

### 1. Reduced Batch Size ✅

**Change:** `EMBEDDING_BATCH_SIZE: 36 → 10`

**Rationale:**
- Smaller batches complete within timeout window
- Reduces memory pressure on embedding-server
- More granular progress tracking

**File:** `deploy/compose/docker-compose.yml`

```yaml
# Before
- EMBEDDING_BATCH_SIZE=36

# After (70% size reduction)
- EMBEDDING_BATCH_SIZE=10
```

---

### 2. Increased LiteLLM Retries ✅

**Change:** Retry logic `2 → 5 attempts` with `5s backoff`

**Rationale:**
- Transient network issues are common in Docker networks
- Exponential backoff prevents thundering herd
- 5 retries = ~31s total wait (acceptable for background task)

**File:** `deploy/compose/litellm-config.yaml`

```yaml
router_settings:
  num_retries: 5        # up from 2
  retry_after: 5        # up from 3
  timeout: 300          # 5min for large batches
  request_timeout: 300  # per-request limit
```

---

### 3. Extended Healthcheck Timeouts ✅

**Change:** LiteLLM readiness probe `10s → 30s`

**Rationale:**
- Embedding requests can take 20-30s for large batches
- Prevents premature container restart during processing
- Aligns with new 300s timeout setting

**File:** `deploy/compose/docker-compose.yml`

```yaml
healthcheck:
  timeout: 30s         # up from 10s
  start_period: 30s    # up from 10s
```

---

## Verification Steps

### 1. Check Embedding Server Health

```bash
curl http://localhost:8001/health
# Expected: {"status": "ok", "model": "multilingual-e5-large-instruct"}
```

### 2. Monitor Batch Processing

```bash
docker compose logs -f open-webui | grep embedding
# Should see: "embeddings generated 98 for 98 items" (not 5/98)
```

### 3. Test Large Document Upload

1. Upload PDF >100 pages
2. Wait for ingestion modal to show 100%
3. Check logs for completion:

```bash
docker compose logs open-webui | tail -20
# Expected: "save_docs_to_vector_db:1622 - embeddings generated 98 for 98 items"
```

---

## Alternative Solutions (Not Implemented)

### Option A: Direct Embedding Server (Bypass LiteLLM)

**Pros:**
- Eliminates proxy layer latency
- Simpler debugging (one less service)
- Works with OpenWebUI's OpenAI-style embedding calls (`/v1/embeddings`)

**Cons:**
- Embedding traffic is no longer centralized in LiteLLM logs
- Separate config path for chat (LiteLLM) and embeddings (embedding-server)

**Verdict:** ✅ Implemented as local-runtime stability hotfix

---

### Option B: Async Embedding Queue

**Pros:**
- Decouples HTTP request from processing
- Enables progress tracking
- Supports cancellation

**Cons:**
- Requires Redis/message queue
- Complex state management
- Overkill for local dev setup

**Verdict:** ❌ Defer to cluster mode

---

### Option C: Increase Docker Network MTU

**Pros:**
- Reduces packet fragmentation
- Improves throughput for large payloads

**Cons:**
- Requires host-level configuration
- Breaks portability (laptop vs. server)
- Marginal impact (batch size is primary bottleneck)

**Verdict:** ❌ Not worth the complexity

---

## Monitoring & Alerting

### Key Metrics

```bash
# Embedding success rate
docker compose logs open-webui | grep "embeddings generated" | \
  awk '{total+=$9; success+=$7} END {print success/total*100"%"}'

# Expected: >95%
```

### Log Patterns to Watch

| Pattern | Severity | Action |
|---------|----------|--------|
| `Server disconnected` | WARNING | Check LiteLLM health |
| `NotFoundError: OpenAIException - Not Found` (LiteLLM embedding) | ERROR | Route RAG embeddings direct to embedding-server |
| `list index out of range` | ERROR | Verify batch size |
| `embeddings generated X for Y` where X < Y | ERROR | Increase retries |
| `timeout` | WARNING | Increase request_timeout |

---

## Future Improvements

### Short-term (Q2 2026)

- [ ] Add Prometheus metrics for embedding latency
- [ ] Implement retry backoff visualization in UI
- [ ] Add health endpoint for embedding pipeline

### Long-term (Q3 2026)

- [ ] Migrate to cluster mode with dedicated embedding workers
- [ ] Implement async queue for large document processing
- [ ] Add real-time progress tracking for multi-document uploads

---

## References

- **Issue:** Embedding batch disconnect during large document ingestion
- **Fix Commit:** feat(ingest): reduce embedding batch size and increase retries (2026-03-07)
- **Related:** Expert Mode v1.3 Cancellation Hardening
- **Doc:** `docs/2_how-to/ARCHITECTURE_DECISION_RAG_AND_DOCUMENTS.md`

---

**Last Updated:** 2026-03-07  
**Maintainer:** Fluxibri Core Team  
**Status:** Active Monitoring
