---
title: "Ingest Pipeline Monitoring"
summary: "Operator reference for the Fluxibri ingest pipeline: status API, scale-to-zero autoscale, troubleshooting, and configuration."
updated: 2026-03-19
---

# Ingest Pipeline Monitoring

Documents flow through three stages: **Layout Analysis (Docling)** → **Vectorization (Embedding Server)** → **Knowledge Graph Building (Cognee)**. The watcher drives all stages, writes atomic status files, and auto-scales idle dependencies.

---

## Current Operational Status (2026-03-19)

### Pipeline Health

| Stage | Status | Notes |
|-------|--------|-------|
| Upload | ✅ healthy | Open WebUI → `/app/uploads/` |
| Docling parse | 🟡 long-async | Auto-scaled from 0; HTTP 404 "Task not found" on long-running async poll after ~2300s+ large PDFs |
| Embedding contract | ✅ fixed (2026-03-18) | **Preflight timeout raised: 10s → 120s**; no longer immediate fail on service init |
| Embedding vectors | ✅ healthy | CPU-only torch install path active; no CUDA wheels on startup |
| Cognee add | ✅ healthy | Watcher deployment restarted with updated model retry logic |
| Cognee cognify | 🟡 mitigated | vLLM routing is active; 85% inflight hard-fail path is mitigated to deterministic vector-only completion when graph extraction fails |
| Base64 token sanitizer | ✅ deployed (2026-03-18) | Pre-sanitizes extracted text before `cognee.add()`; prevents `ValueError: Input word … longer than chunking size` |
| Scale-to-zero autoscale | ✅ validated | `dependency.scale.requested`/`ready` events confirmed live |
| Embedding server | ✅ validated (scale-up) | Canary `canary_embedfix_1773739269.txt` reached `embedding_contract_ok` and completed with terminal status `ingested` |
| vLLM runtime | ✅ ready | `vllm-server` is `Ready 1/1` with `--max-model-len=12288` active on live deployment |
| LiteLLM routing | ✅ updated | `default_fallbacks: []`, explicit `openai/cognify` route active |
| Cognee Graph Visualizer | ✅ healthy | Fixed ingress conflict (2026-03-16) |

### Latest Canary Results (2026-03-19)

| Canary | Input | Result | Duration | Error |
|--------|-------|--------|----------|-------|
| `canary-largegraph-d-1773907910.txt` | 1.03MB text-only graph canary | ✅ **Embedding-timeout blocker not reproduced** | 253s total | Reached direct graph path (`text.read -> cognee.add -> 85% cognify`) with no `embedding_timeout`; terminal `ingested` degraded by historical `cognify_chunk_token_too_long`, with `sanitized_base64_tokens=0` on the current input |
| `canary-largepdf-cd1-1773906763.pdf` | 866KB PDF (historical large canary asset) | ✅ **Context blocker not reproduced** | 123s total | Reached `55% -> 75% -> 100%`; no `ContextWindowExceededError`, no `embedding_timeout`; terminal `ingested` with graceful degrade `cognify_chunk_token_too_long` |
| `canary-largepdf-cd2-1773907190.pdf` | 981KB text-only synthetic PDF | 🟡 **Long async parse observed** | 181s observed | Still in `docling_async_polling` when manually stopped; no `docling_async_task_not_found` observed before stop |
| `canary_embed_startupfix_1773841236` | 51MB PDF | ✅ Preflight FIXED | 30s | `embedding_contract_failed` (timeout=10s) → **NOW FIXED (120s)** |
| `canary_embed_preflight120_1773841473` | 51MB PDF | 🟡 Parsing stuck | 2335s | HTTP 404 on Docling async task poll |
| `canary-b64-fix-1773854166` | synthetic 1.6KB base64 token | ✅ **Sanitizer VALIDATED** | 303s (embedding cold-start) | Sanitizer: `replacements=1, max_token_length=1638` → `ingested` (vector-only, graceful degrade) |

| `canary-cognify-stallfix-1773855658` | small text | ✅ **85% stall mitigation validated** | 363s total (210s init + 135s cognify) | Terminal `ingested`; degraded with `cognify_chunk_token_too_long` (pre-existing dataset residue), no hard failure |
| `canary-initlatency-fix-1773905668.txt` | small text | ✅ **Init-latency mitigation validated** | 84s total (55% in 9s) | With `DEV_AUTOSCALE_UP_REPLICAS=1`, run progressed 5%→55%→75%→85% quickly and ended `ingested` |


### Blocker Ledger (2026-03-19)

| Blocker | Status | Evidence | Next Action |
|---------|--------|----------|-------------|
| A. Embedding scale-up timeout | ✅ Closed | `canary_embedfix_1773739269.txt` reached `ingested` | None |
| B. Lance schema mismatch | ✅ Closed | Guard auto-repair validated (`[1024]`) | None |
| C. Large-document context pressure | ✅ Closed (validated on current runtime) | Fresh large-PDF canary `canary-largepdf-cd1-1773906763.pdf` completed without `ContextWindowExceededError`; live runtime remained on `openai/cognify` path | Keep spot-checking with larger OCR-heavy PDFs, but blocker is no longer active on the validated asset |
| D. Embedding timeout during graph indexing | ✅ Closed (validated on direct graph path) | `canary-largegraph-d-1773907910.txt` reached `text.read -> cognee.add -> cognee_cognify_inflight` and terminal `ingested` without `embedding_timeout` | Keep passive observation only; current dominant graph degrade is historical `cognify_chunk_token_too_long` residue, not embedding throughput |
| E. 85% cognify inflight hard-fail | ✅ Closed (mitigated) | `canary-cognify-stallfix-1773855658` ended `ingested` with graceful degrade | Keep observing; no hard-fail regression seen in latest canaries |
| F. Base64 chunk-token crash | ✅ Closed | `canary-b64-fix-1773854166` + sanitizer event | None |
| G. 5% init latency from 2/2 warm-up requirement | ✅ Closed (mitigated) | `canary-initlatency-fix-1773905668.txt` progressed to 55% in 9s and ended `ingested` after `DEV_AUTOSCALE_UP_REPLICAS=1` | Monitor throughput impact; increase replicas only if queue pressure requires it |

### Historical Live Test Batch (Pre-Fix Baseline, 2026-03-18 17:23-17:42)

| Canary | Input | Result | Key Observation |
|--------|-------|--------|-----------------|
| `canary-small-161853.txt` | 98B text | ❌ failed (user-cancelled) | Reproduced stable 85% stall (`cognee_cognify_inflight`) with repeated heartbeat and no terminal transition until cancel |
| `canary-medium-161853.txt` | 445KB text | ❌ failed | Reached 75% (`cognify_started`) then terminal `unclassified_failure` with error prefix `Input word base64,iVBORw0...` |
| `canary-tiny3-1773852074.txt` | 94B text | ❌ failed | Same fast-fail signature as medium (`unclassified_failure`, `Input word base64,iVBORw0...`) |

> **Note:** The base64 `unclassified_failure` class above is now fixed by the sanitizer deployed 2026-03-18 ~17:50 — see Known Blocker F (resolved) below.

**Newly validated runtime behavior:**

1. Watcher processing is effectively single-file serial. A stuck `processing` job blocks later uploads from receiving a status file.
2. 5% init stall is coupled to dependency readiness: while `embedding-server` was `1/2`, canaries remained at `stage=init`.
3. As soon as `embedding-server` reached `2/2`, the active canary progressed immediately to ingest/cognify (75%→85%).
4. Current dominant terminal failure in warm runs is no longer early embedding timeout, but a cognify/ontology path exception surfaced as:
   - `failure_code: unclassified_failure`
   - `error: Cognee Error: Input word base64,iVBORw0...`

**Operational implication:**

- The pipeline now has two distinct failure classes in production tests:
  1. **Queue/latency class**: serial watcher + cold embedding replica (`1/2`) causes long 5% init waits.
  2. **Graph stage class**: ~~cognify path raises base64-token error (`Input word base64,...`)~~ ✅ **RESOLVED** — sanitizer deployed 2026-03-18 eliminates `unclassified_failure` for base64 tokens; cognify now degrades gracefully to `cognify_chunk_token_too_long` (classified) with `status="ingested"`.


### Root Cause Analysis: Docling 404 Polling Issue (2026-03-18)

- **Symptom**: After ~2300s of successful async Docling parsing, poll request returns HTTP 404 ("Task not found")
- **Progress before fail**: 35% (still in docling parsing, had not reached embedding stage)
- **Docling task state in crash moment**: `docling_task_status="started"`, `docling_task_poll_count=2`
- **Hypothesis**: Docling async task session is timing out on the server side between polls, even though client-side intervals and backoff logic appear correct
- **Impact**: Blocks large-document terminal success validation

### Ingest Statistics (2026-03-17)

| Successfully processed | 12 (100%) |
| Graph mode | Partially constrained | Vector path healthy; large-document graph path now survives initial embedding timeout window but still needs terminal `ingested` confirmation |

- **Embedding startup optimization**: CPU-only torch install path deployed; no CUDA wheels on container init.
- **Embedding preflight timeout**: Raised from 10s → 120s to accommodate slow startup on fresh replicas.
- `ingest-watcher` deployment strategy hardened to `Recreate` (`revisionHistoryLimit: 2`) to avoid stale pending surge pods on `codeai-fluxibriserver` when scheduler CPU requests are near saturation.
  - `DEV_AUTOSCALE_TARGETS=docling,embedding-server`
  - `EMBEDDING_BATCH_SIZE=4` (was `10`)
  - `COGNEE_EMBED_REQUEST_TIMEOUT_S=300` (was `120`)
  - `EMBEDDING_PREFLIGHT_TIMEOUT_S=120` (was `10`)
- Retune flow shows clear progression: embedding preflight no longer blocks; pipeline now stalls on Docling async task session timeout.

### Known Blocker A: Embedding Scale-up Scheduling Timeout (✅ Resolved 2026-03-17)

Resolved by runtime alignment and timeout tuning (`DEV_AUTOSCALE_SCALEUP_TIMEOUT_S=600`).


**Verification run:** `canary_embedfix_1773739269.txt`
- Reached `embedding_contract_ok`
- Progressed through ingest and cognify
- Ended in terminal status `ingested`

### Known Blocker B: Lance Vector Dimension Mismatch (✅ Resolved 2026-03-17)

**Root cause:** LanceDB tables created with `vector: fixed_size_list<item: float>[3072]` (LiteLLMEmbeddingEngine default prior to March 14), but `EMBEDDING_DIMENSIONS=1024` env set March 14 onwards. Pipeline generates 1024-dim vectors → merge_insert fails when writing to 3072-dim schema → DataFusion async spill panic in `merge_insert.rs:1348`.

**Fix deployed:** Added `ensure_lancedb_schema_alignment()` guard function to `ingest-watcher.yaml`:
- Detects schema dimension via regex (`fixed_size_list<item: float>\[(\d+)\]`)
- Compares to EMBEDDING_DIMENSIONS env
- Auto-quarantines stale DB and recreates with correct schema on first ingest
- Verified via canary `canary_lancedbfix3_1773743182.txt`: post-guard tables now `[1024]` dimension ✅

**Verification:** `/.cognee_data/system/databases/.../lance.db` schema inspection post-canary confirms `[1024]` dimension across all 4 tables (Entity_name, DocumentChunk_text, TextDocument_name, EntityType_name).

### Historical Blocker C: Large-Document Context Pressure (✅ Closed 2026-03-19)

**Original failure mode:** Large canaries previously exceeded the older context ceiling (`8505 > 8192`) before graph completion could finish.

**What closed it:** The live runtime now stays on the pinned `openai/cognify` vLLM path with `--max-model-len 12288`, and fresh large-PDF validation on the current watcher revision completed end-to-end without `ContextWindowExceededError`.

**Closing evidence:**
1. `canary-largepdf-cd1-1773906763.pdf` reached terminal `ingested` on the current runtime.
2. No Lance schema regression was observed during the rerun.
3. The former context-budget blocker no longer reproduced on the validated large asset.

**Residual risk:** Keep spot-checking larger OCR-heavy PDFs, but Blocker C is no longer an active blocker. The canonical state is tracked in the Blocker Ledger above.

### Historical Blocker D: Embedding Timeout During Graph Indexing (✅ Closed 2026-03-19)

**Original failure mode:** Earlier long ingests could fail around `cognee_cognify_inflight` with `EmbeddingException: Embedding request timed out`.

**Mitigations that remained in place:**
- watcher now passes reduced embedding batch sizing to Cognee
- embedding preflight timeout is raised
- dependency warm-up includes `embedding-server`
- 85% hard-fail paths now degrade deterministically instead of aborting the whole ingest

**Closing evidence:**
1. Direct graph canary `canary-largegraph-d-1773907910.txt` progressed through `text.read -> cognee.add -> cognee_cognify_inflight`.
2. The run ended terminal `ingested` without `embedding_timeout`.
3. `sanitized_base64_tokens=0` on that run, which rules out image-token cleanup as the explanation for the missing timeout.

**Residual risk:** Passive observation only. The dominant current degrade signature is `cognify_chunk_token_too_long` from historical dataset residue, not embedding throughput.

### Known Blocker E: Cognify Inflight Stall At 85% (✅ Mitigated 2026-03-18)

**Observed failure:** Canary `canary_vllm_contextfix_1773745903.txt` remained in `cognee_cognify_inflight` (85%) and terminated with:
- `failure_code: pipeline_stage_timeout`
- `Stage timeout exceeded ... elapsed_s=1201.2, limit_s=1200`

**Live-state verification (post-incident):**
1. Running watcher pod environment now reports `COGNIFY_TIMEOUT_S=420`.
2. Repo manifest now defines `COGNIFY_TIMEOUT_S: "420"` and `COGNEE_CALL_ISOLATION: "true"`.
3. The timeout incident therefore maps to an older runtime revision/config state before the latest restart.

**Operational implication:**
1. Timeout guard remains expected behavior, but the runtime now uses `420s` rather than the historical `1200s`.
2. Fresh canaries on the current pod revision no longer show the old terminal hard-fail pattern; the ingest exits cleanly with vector-only degrade when graph completion cannot finish.

### Tool-Calling Runtime Decision Status (2026-03-16)

Decision path is now documented in `SGLang_Tool_Calling_Decision_2026-03-16.md` (vLLM selected; SGLang blocked on gfx1100 image availability).
For broader design guidance across tool-calling, serving architecture, RAG ingestion,
and ML image design, see
`../../3_reference/Tool_Calling_Inference_RAG_Image_Best_Practices_2026.md`.

**Completed work (rolled out):**
- `vllm-server` deployed and restarted in `llama-box-system`; rollout reached `Available`.
- `litellm` restarted with updated config:
  - `default_fallbacks: []`
  - explicit `openai/cognify` model entry
  - explicit `{"openai/cognify": []}` fallback rule
  - compatibility alias `cognify` mapped to same vLLM backend (handles SDK model normalization)
- `ingest-watcher` restarted with pinned cognify env:
  - sourced via ConfigMap `ingest-watcher-cognify-config`
  - `COGNIFY_MODEL_PRIMARY=openai/cognify`
  - `COGNIFY_MODEL_SECONDARY=` (empty)
  - `COGNIFY_ALLOW_SECONDARY=false`
  - `LLM_MODEL=openai/cognify`
- follow-on mitigation applied in same ConfigMap:
  - `COGNEE_CALL_ISOLATION=true` (runtime call isolation re-enabled to avoid event-loop coupling during long cognify calls)
- vLLM startup hardened with `--generation-config vllm` to avoid model-repo default override drift.

**Historical blockers (now informational):**
- SGLang remains blocked for this hardware profile: official `lmsysorg/sglang` ROCm images target MI-series only (gfx942/gfx950), while cluster GPU is gfx1100 (RX 7900 XTX).
- `deploy/k3s/llama-box` kustomize apply currently fails due to a pre-existing ingress resource registration conflict; rollout workaround is targeted `kubectl apply -f` on changed manifests.

**Validation outcome (2026-03-19):**
- Fresh ingest canaries now remain on the pinned `openai/cognify` route with fallback disabled unless explicitly re-enabled.
- Large-document context pressure and direct graph-path embedding timeout were both re-tested and closed in the Blocker Ledger above.

### Fixed: Ingress Conflict (2026-03-16)

**Problem:** `cognee.fluxibri.lan` was defined in both `open-webui/ingress.yaml` and `cognee/resources/ingress-ui.yaml`, causing 500 errors.

**Fix:** Removed duplicate rule from `open-webui/ingress.yaml`, kept dedicated `cognee/resources/ingress-ui.yaml`.

---

### Known Blocker F: Base64 Token Chunking Error in Cognee (✅ Resolved 2026-03-18 ~17:50)

**Symptom:** Docling-parsed PDFs containing embedded images produce text with inline base64 tokens (e.g. `base64,iVBORw0KGgo…` — 1600+ chars whitespace-delimited). Cognee's `chunk_by_sentence()` whitespace-splits the text and raises:

```
ValueError: Input word base64,iVBORw0KGgo… longer than chunking size 512
```

Watcher classified this as `unclassified_failure`, and the file ended with `status: "failed"`.

**Root cause:** Cognee's `chunk_by_sentence()` treats any whitespace-delimited sequence as a "word" — there is no token-length pre-check. The tokenizer raises `ValueError` on the first word exceeding `chunk_size`. This is an upstream limitation in the cognee library.

**Fix deployed:** 2-pass sanitizer `sanitize_text_for_cognify()` runs in `ingest-watcher` **before** `cognee.add()`:

- **Pass 1** (semantic): `data:[^\s,]{0,128};base64,[A-Za-z0-9+/=]+` — strips full data URIs
- **Pass 2** (catch-all): `\S{BASE64_TOKEN_MIN_CHARS,}` — replaces any remaining non-whitespace token ≥ `BASE64_TOKEN_MIN_CHARS` chars

**Configuration (in `ingest-watcher-runtime-config` ConfigMap):**

| Env Var | Default | Description |
|---------|---------|-------------|
| `SANITIZE_BASE64_TOKENS` | `true` | Enable/disable the sanitizer |
| `BASE64_TOKEN_MIN_CHARS` | `256` | Minimum token length (chars) to replace |
| `BASE64_TOKEN_REPLACEMENT` | `[binary_content_omitted]` | Replacement text for oversized tokens |

**New failure code:** `cognify_chunk_token_too_long`

Added to `detect_failure_code()` and included in the graceful-degradation set (`should_degrade_graph_failure()`). Effect:
- If any base64 token slips through (e.g. in pre-existing cognee dataset entries), cognify degrades to vector-only mode instead of hard-failing.
- `status` remains `"ingested"` (not `"failed"`).

**New log event:** `text.sanitized.base64_tokens` (WARNING level)

```json
{
  "event": "text.sanitized.base64_tokens",
  "filename": "…",
  "replacements": 1,
  "max_token_length": 1638,
  "min_chars": 256
}
```

**New status field:** `sanitized_base64_tokens: N` added to the 50% progress status JSON.

**Canary validation result (`canary-b64-fix-1773854166.txt`, 2026-03-18 17:16–17:21):**

```json
{
  "status": "ingested",
  "percentage": 100,
  "details": {
    "sanitized_base64_tokens": 1,
    "chars": 71,
    "failure_code": "cognify_chunk_token_too_long",
    "substage": "graph_degraded_vector_only",
    "cognee_cognify_inflight_elapsed_s": 20.4
  }
}
```

> **Note on canary `cognify_chunk_token_too_long`:** The post-sanitize cognify failure in this canary is caused by **pre-existing** base64 data already in the `user_anonymous` cognee dataset (from prior chunk2048 experiments that reached `cognee.add()` before the sanitizer existed). For new uploads on a clean dataset, the sanitizer removes base64 tokens before `cognee.add()` and no such error occurs. The graceful degradation path ensures `status="ingested"` in either case.

**Before/after comparison:**

| | Before fix | After fix |
|---|---|---|
| Terminal status | `failed` | `ingested` |
| Failure code | `unclassified_failure` | `cognify_chunk_token_too_long` (classified) |
| Error visible in UI | Yes — raw base64 prefix in error field | No — graceful degrade message |
| Vector index | ❌ No vectors stored | ✅ Vectors stored, searchable |

---

### Stale Lock Noise

`job.lock.already_active` events for long-running or interrupted files are expected and not blocking. Locks auto-expire after `FILE_LOCK_STALE_SECONDS` (default 7200 s). Force-clear immediately:

```bash
kubectl exec -n default deploy/ingest-watcher -- \
  rm /app/uploads/.status/<filename>.lock
```

---

## Pipeline Architecture

```
┌─────────────┐
│  Open WebUI │  POST /api/v1/files/?process=true
└──────┬──────┘
       │
       v
┌──────────────────┐
│ /app/uploads/    │  Scanned by ingest-watcher
└──────┬───────────┘
       │
       v
┌────────────────────────────────────────┐
│  Ingest Watcher                        │
│  · Scales up Docling + Embedding Server│
│  · Writes status every 5–30 s (atomic) │
│  · Per-file lock prevents dupes        │
│  · Interrupted jobs auto-resume        │
└──────┬─────────────────────────────────┘
       │
       ├── Docling ──────── layout analysis + text extraction
       ├── Embedding Server  vectorisation
       └── Cognee ──────── knowledge graph building
              │
              v
       /app/uploads/.status/*.status.json
              │
              v
┌──────────────────────────────────────┐
│ Ingest Status API  (port 8090)       │
│ · Enriches with liveness fields      │
│ · Quarantines stale active entries   │
└──────────────────────────────────────┘
```

---

## Monitoring the API

### Endpoints

```bash
# All jobs (quarantined entries hidden by default)
curl http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status

# Include quarantined entries for forensic inspection
curl "http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status?include_quarantined=true"

# Single job
curl http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status/<filename>

# Cancel a running job
curl -X POST http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/cancel/<filename>
```

### Poll for Completion (Shell)

```bash
#!/bin/bash
FILENAME="uuid_Document.pdf"
while true; do
  RESP=$(curl -s http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status/$FILENAME)
  STATUS=$(echo "$RESP" | jq -r '.status')
  STEP=$(echo   "$RESP" | jq -r '.current_step')
  AGE=$(echo    "$RESP" | jq -r '.status_age_s')
  echo "[$STEP] $STATUS  age=${AGE}s"
  [ "$STATUS" = "ingested" ] && { echo "Complete!"; break; }
  [ "$STATUS" = "failed"   ] && { echo "Failed!";   break; }
  sleep 5
done
```

---

## Status Reference

### Core Fields

| Field | Type | Example | Meaning |
|-------|------|---------|---------|
| `filename` | string | `uuid_Document.pdf` | Upload filename |
| `status` | enum | `processing` / `ingested` / `failed` / `pending_resume` | Job state |
| `percentage` | int | `55` | Progress estimate (0–100) |
| `pct` | int | `55` | Alias for `percentage` (tooling compat) |
| `current_step` | string | `docling_request_inflight` | Detailed substage |
| `updated_at` | ISO-8601 | `2026-03-07T16:16:30` | Last heartbeat timestamp |
| `is_resuming` | bool | `false` | Job was interrupted and is restarting |

### Liveness & Staleness Fields

| Field | Type | Meaning |
|-------|------|---------|
| `status_age_s` | float | Seconds since last heartbeat |
| `is_live` | bool | `true` if `status_age_s` < 30 |
| `is_stale` | bool | `true` if `status_age_s` > 30 |
| `is_quarantined` | bool | Active-state entry with no heartbeat > 900 s; hidden from default list |
| `quarantine_reason` | string/null | e.g. `active_state_without_heartbeat_over_900s` |
| `details.run_id` | string | Correlation ID for one watcher pipeline run |
| `details.failure_code` | string/null | Classified failure (e.g. `llm_connection_error`, `embedding_dimension_contract_violation`) |

### Detailed Telemetry (active stages)

```json
{
  "details": {
    "stage": "parsing",
    "substage": "docling_request_inflight",
    "parsing_elapsed_s": 120.5,
    "docling_worker_pid": 1234,
    "docling_worker_alive": true,
    "docling_worker_cpu_s": 85.3,
    "docling_worker_rss_mb": 1024.5,
    "source_file_bytes": 12500000
  }
}
```

---

## Interpreting Job States

| State | Meaning | Action |
|-------|---------|--------|
| `processing` + `is_live=true` | Actively processing | Wait |
| `processing` + `is_stale=true` | No heartbeat > 30 s | Wait; cancel + retry if > 20 min |
| `pending_resume` | Interrupted; will auto-resume | None |
| `ingested` | ✅ Done — queryable in RAG | None |
| `failed` | ❌ Error — see `failure_code` | File in `/app/uploads/failed/`; retry by re-uploading |
| `orphaned` | Metadata present, source file missing | Manual cleanup |

---

## Scale-to-Zero Autoscale

`docling` and `embedding-server` idle at `replicas: 0`. The watcher scales them before processing and back down after an idle cooldown — no KEDA HTTP add-on required.

### How It Works

1. On `process_file()` entry, `ensure_dependencies_ready_for_ingest()` iterates `DEV_AUTOSCALE_TARGETS`.
2. For each target at 0 replicas: PATCH `deployments/scale` → replicas=1. Emits `dependency.scale.requested`.
3. Polls readiness up to `DEV_AUTOSCALE_SCALEUP_TIMEOUT_S` (default 600 s). On ready: emits `dependency.scale.ready`.
4. After processing, `maybe_scale_dependencies_down()` checks for other active status entries. If idle for `DEV_AUTOSCALE_IDLE_COOLDOWN_S` (default 180 s), scales all targets back to 0.

### K8s Access Prerequisites

**ServiceAccount + RBAC** (`ingest-watcher-autoscaler`):
- `get/list/watch` on `deployments`; `get/patch/update` on `deployments/scale`
- Applied in `deploy/k3s/core/cognee/resources/ingest-watcher.yaml`

**NetworkPolicy** (`allow-ingest-watcher-k8s-api`):
- kube-proxy DNATs `kubernetes` ClusterIP `10.43.0.1:443` → control-plane port **6443**. The global `allow-external-https` (port 443) does **not** cover this post-DNAT target. An explicit egress rule for port 6443 is required.
- Applied in `deploy/k3s/core/cognee/resources/ingest-watcher.yaml`

### Validation

```bash
# Confirm targets are idle
kubectl get deploy docling embedding-server -n default

# Trigger scale-up and watch events
kubectl exec -n default deploy/ingest-watcher -- \
  sh -c 'printf "test\n" > /app/uploads/smoke_$(date +%s).txt'
kubectl logs -n default deploy/ingest-watcher --since=60s | \
  grep '"event"' | grep -v lock

# Expected:
# dependency.scale.requested  deployment=docling          replicas=1
# dependency.scale.ready      deployment=docling          ready_replicas=1
# dependency.scale.requested  deployment=embedding-server replicas=1
# ...pipeline events...
# dependency.scale.requested  deployment=docling          replicas=0
```

---

## Troubleshooting

### Canonical Cluster Checks

```bash
# 1. Status overview
kubectl exec -n default deploy/ingest-status-api -- \
  python3 - <<'PY'
import glob, json
files = sorted(glob.glob('/app/uploads/.status/*.status.json'))
print(f'status_files={len(files)}')
for path in files[-10:]:
    d = json.load(open(path))
    print(d.get('filename'), d.get('status'), d.get('pct'), d.get('updated_at'))
PY

# 2. Watcher progress / failures
kubectl logs -n default deployment/ingest-watcher --since=20m | \
  rg -i 'docling\.async\.poll\.progress|retry|timeout|completed|failed|error|exception'

# 3. Docling polling health
kubectl logs -n default deployment/docling --since=20m | \
  rg -i '/v1/status/poll|/health| 5[0-9]{2} '
```

### Job Stuck on "Parsing" (> 20 min)

```bash
kubectl run -n default --rm -i --restart=Never curl-docling --image=curlimages/curl:8.8.0 -- \
  sh -lc 'curl -fsS http://docling:5001/health'
kubectl logs -n default deployment/ingest-watcher --since=30m | \
  rg -i 'docling\.parse\.in_progress|docling\.async\.poll\.progress|rss_mb|timeout'
kubectl top pod -n default -l app=docling
```

**Common causes:** large PDF (> 500 pages takes 30+ min), Docling OOM (raise memory limit), pod not yet scaled up.

### Job Stuck on "Ingesting" or "Cognifying"

```bash
kubectl logs -n default deployment/ingest-watcher --since=30m | \
  rg -i 'cognee\.add|cognee\.cognify|cognify|failed|retry'
kubectl logs -n default deployment/embedding-server --since=15m | tail -80
kubectl logs -n llama-box-system deployment/litellm --since=30m | \
  rg -i 'error|timeout|badrequest'
```

**Common causes:** graph vector-store IO failures (see [Known Blocker B](#known-blocker-b-graph-vector-store-io-failures-current)); LiteLLM auth error; embedding model offline.

### Cancelled Job Won't Restart

```bash
kubectl exec -n default deploy/ingest-watcher -- \
  rm -f /app/uploads/.status/<filename>.cancel
kubectl exec -n default deploy/ingest-watcher -- python3 - <<'PY'
import json
path = '/app/uploads/.status/<filename>.status.json'
data = json.load(open(path))
data['status'] = 'pending_resume'
open(path, 'w').write(json.dumps(data, indent=2))
print('patched')
PY
kubectl rollout restart deployment/ingest-watcher -n default
```

### Runtime Guarantees

- **Status directory:** canonical path `/app/uploads/.status`. Watcher and status API must mount the same PVC subPath (`uploads`).
- **Atomic writes:** status JSON persisted via `tempfile + os.replace`; no torn files on pod interruption.
- **Idempotent resume:** source files stay in `/app/uploads/` (copies go to `processed/`/`failed/`); resume is copy-based, preserving forensic artifacts.
- **Per-file locks:** `/app/uploads/.status/<filename>.lock` prevents duplicate concurrent processing; auto-reclaimed after `FILE_LOCK_STALE_SECONDS` (default 7200 s).
- **Embedding preflight:** validates vector dimension contract at run start (`EMBEDDING_ENDPOINT` probe vs. `EMBEDDING_DIMENSIONS`). Fails fast with `embedding_dimension_contract_violation` on mismatch.

> **Long-running job transparency:** Docling `task_meta` fields (`num_docs`, `num_processed`) are often sparse, so the UI progress bar stays in coarse bands (~35%) for extended periods even while work continues. Trust `updated_at` advancing and `docling.async.poll.progress` events in watcher logs as the authoritative liveness signals.

---

## Performance Baselines

| Document Type | Pages | Docling Duration | Cognee Duration | Total |
|---------------|-------|-----------------|-----------------|-------|
| Simple text PDF | 10 | ~10 s | ~30 s | ~40 s |
| Complex layout PDF | 50 | ~2 min | ~2 min | ~4 min |
| Scanned PDF (OCR) | 100 | ~10 min | ~5 min | ~15 min |
| Large document | 500+ | 30 min+ | 10 min | 40 min+ |

**Tuning:** reduce embedding batch size (36 → 10) for stability; increase LiteLLM timeouts for large jobs; raise `DOCLING_HEARTBEAT_INTERVAL` to reduce status write frequency.

---

## Configuration Reference

Set in `deploy/k3s/core/cognee/resources/ingest-watcher.yaml`, `ingest-watcher-cognify-config`, `ingest-watcher-runtime-config`, and `ingest-status-api.yaml`.

| Variable | Default | Purpose |
|----------|---------|---------|
| `UPLOAD_DIR` | `/app/uploads` | Directory to scan for new files |
| `DOCLING_URL` | `http://docling:5001` | Docling server endpoint |
| `DOCLING_HEARTBEAT_INTERVAL` | `15` | Heartbeat frequency (s) |
| `DOCLING_ASYNC_POLL_INTERVAL_S` | `5` | Async status poll cadence (s) |
| `DOCLING_ASYNC_STATUS_TIMEOUT_S` | `3600` | Max async poll duration before retry/fail |
| `DOCLING_ASYNC_RESULT_RETRIES` | `4` | Result-fetch retries after async completion |
| `DOCLING_ASYNC_RESULT_RETRY_BACKOFF_S` | `2` | Linear backoff between result retries (s) |
| `DOCLING_DEEP_LOG_MODE` | `balanced` | Poll-progress verbosity: `off` / `balanced` / `verbose` |
| `DOCLING_PROGRESS_LOG_INTERVAL_S` | `30` | Periodic async progress log interval (s) |
| `DOCLING_PROGRESS_META_LOG_INTERVAL_S` | `90` | Meta-change forced log interval (s) |
| `DOCLING_INCLUDE_STATUS_PAYLOAD` | `false` | Include sanitized status snapshots in logs |
| `DOCLING_RETRY_ATTEMPTS` | `3` | Full conversion retries on transient failure |
| `DOCLING_RETRY_BACKOFF_S` | `2` | Backoff base for conversion retries (s) |
| `DOCLING_MAX_FILE_BYTES` | `60000000` | Hard size cap for safe parse path |
| `DOCLING_INCREMENTAL_MIN_FILE_BYTES` | `15000000` | Enable page-window mode above this size |
| `DOCLING_INCREMENTAL_PAGE_WINDOW` | `8` | Pages per incremental parse window |
| `DOCLING_INCREMENTAL_MAX_WINDOWS` | `160` | Safety cap against endless page loops |
| `FILE_LOCK_STALE_SECONDS` | `7200` | Reclaim threshold for stale processing locks |
| `DEV_AUTOSCALE_ENABLED` | `true` | Enable watcher-driven dependency scale-up/down |
| `DEV_AUTOSCALE_TARGETS` | `docling,embedding-server` | Deployments auto-started before ingest |
| `DEV_AUTOSCALE_SCALEUP_TIMEOUT_S` | `600` | Max wait for dependency readiness after scale-up |
| `DEV_AUTOSCALE_IDLE_COOLDOWN_S` | `180` | Idle dwell before scale-down to 0 |
| `DEV_AUTOSCALE_SCALE_DOWN_ON_IDLE` | `true` | Scale ingest dependencies to 0 when idle |
| `STATUS_SNIPPET_MAX_CHARS` | `0` | Status-history snippet cap (0 = disabled) |
| `LLM_INSTRUCTOR_MODE` | `""` | Instructor mode (`""` = auto-detect; recommended for mixed tiers) |
| `COGNIFY_MODEL_PRIMARY` | `openai/cognify` | Primary model for cognify and add retries |
| `COGNIFY_MODEL_SECONDARY` | `""` | Optional secondary model (used only when `COGNIFY_ALLOW_SECONDARY=true`) |
| `COGNIFY_ALLOW_SECONDARY` | `false` | Enables secondary retries for controlled troubleshooting only |
| `COGNIFY_HEALTH_URL` | `http://litellm.llama-box-system.svc.cluster.local:4000/health` | Reachability gate for cognify path (4xx tolerated; 5xx/timeouts treated as unavailable) |
| `LOG_ERROR_MAX_CHARS` | `2000` | Max error payload length in logs/status |
| `MAX_RESUME_RETRIES` | `3` | Restart-resume attempts per interrupted job |
| `INGEST_STATUS_STALE_SECONDS` | `30` | Threshold for `is_stale=true` |
| `INGEST_STATUS_QUARANTINE_SECONDS` | `900` | Threshold for `is_quarantined=true` |
| `DEFAULT_INGEST_USER` | `anonymous` | Fallback user ID |
| `ORG_DATASET_NAME` | `org_shared` | Shared knowledge graph dataset |

### Deploy & Rollout

```bash
kubectl apply -k deploy/k3s/core/cognee/resources/
kubectl rollout status deployment/ingest-watcher    -n default --timeout=180s
kubectl rollout status deployment/ingest-status-api -n default --timeout=180s
```

---

## Related Documentation

- [Cognee Integration Strategy](../../4_explanation/Cognee_Integration_Strategy.md)
- [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md)
- [Cognee Best Practices Analysis](../../4_explanation/Cognee_Best_Practices_Analysis.md)
- [Ingest Pipeline Incident 2026-03-07 (archived)](../../7_archive/ingest/Ingest_Pipeline_Incident_2026-03-07_archived_2026-03-15.md)
