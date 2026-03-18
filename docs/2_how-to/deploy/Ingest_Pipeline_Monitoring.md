---
title: "Ingest Pipeline Monitoring"
summary: "Operator reference for the Fluxibri ingest pipeline: status API, scale-to-zero autoscale, troubleshooting, and configuration."
updated: 2026-03-18
---

# Ingest Pipeline Monitoring

Documents flow through three stages: **Layout Analysis (Docling)** → **Vectorization (Embedding Server)** → **Knowledge Graph Building (Cognee)**. The watcher drives all stages, writes atomic status files, and auto-scales idle dependencies.

---

## Current Operational Status (2026-03-18)

### Pipeline Health

| Stage | Status | Notes |
|-------|--------|-------|
| Upload | ✅ healthy | Open WebUI → `/app/uploads/` |
| Docling parse | 🟡 long-async | Auto-scaled from 0; HTTP 404 "Task not found" on long-running async poll after ~2300s+ large PDFs |
| Embedding contract | ✅ fixed (2026-03-18) | **Preflight timeout raised: 10s → 120s**; no longer immediate fail on service init |
| Embedding vectors | ✅ healthy | CPU-only torch install path active; no CUDA wheels on startup |
| Cognee add | ✅ healthy | Watcher deployment restarted with updated model retry logic |
| Cognee cognify | 🟡 blocked | Tool-calling requires vLLM/SGLang; llama.cpp fallback does not produce structured `tool_calls` JSON |
| Scale-to-zero autoscale | ✅ validated | `dependency.scale.requested`/`ready` events confirmed live |
| Embedding server | ✅ validated (scale-up) | Canary `canary_embedfix_1773739269.txt` reached `embedding_contract_ok` and completed with terminal status `ingested` |
| vLLM runtime | ✅ ready | `vllm-server` is `Ready 1/1` with `--max-model-len=12288` active on live deployment |
| LiteLLM routing | ✅ updated | `default_fallbacks: []`, explicit `openai/cognify` route active |
| Cognee Graph Visualizer | ✅ healthy | Fixed ingress conflict (2026-03-16) |

### Latest Canary Results (2026-03-18)

| Canary | Input | Result | Duration | Error |
|--------|-------|--------|----------|-------|
| `canary_embed_startupfix_1773841236` | 51MB PDF | ✅ Preflight FIXED | 30s | `embedding_contract_failed` (timeout=10s) → **NOW FIXED (120s)** |
| `canary_embed_preflight120_1773841473` | 51MB PDF | 🟡 Parsing stuck | 2335s | HTTP 404 on Docling async task poll |

### Root Cause Analysis: Docling 404 Polling Issue (2026-03-18)

- **Symptom**: After ~2300s of successful async Docling parsing, poll request returns HTTP 404 ("Task not found")
- **Progress before fail**: 35% (still in docling parsing, had not reached embedding stage)
- **Docling task state in crash moment**: `docling_task_status="started"`, `docling_task_poll_count=2`
- **Hypothesis**: Docling async task session is timing out on the server side between polls, even though client-side intervals and backoff logic appear correct
- **Impact**: Blocks large-document terminal success validation

### Ingest Statistics (2026-03-17)

| Metric | Value |
|--------|-------|
| Total ingested files | 12 |
| Successfully processed | 12 (100%) |
| Graph mode | Partially constrained | Vector path healthy; large-document graph path now survives initial embedding timeout window but still needs terminal `ingested` confirmation |

### Runtime Robustness Update (2026-03-18)

- **Embedding startup optimization**: CPU-only torch install path deployed; no CUDA wheels on container init.
- **Embedding preflight timeout**: Raised from 10s → 120s to accommodate slow startup on fresh replicas.
- `ingest-watcher` deployment strategy hardened to `Recreate` (`revisionHistoryLimit: 2`) to avoid stale pending surge pods on `codeai-fluxibriserver` when scheduler CPU requests are near saturation.
- Validation complete: watcher now runs as a single healthy replica (`Running 1/1`) with no residual pending watcher pod.
- Runtime tuning rolled out for large ingest stability:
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

### Known Blocker C: Large-Document Cognify Validation Still Pending

**Latest failure reference:** canary `canary_asyncio_validation_1773750777.txt` failed at `8505 > 8192`.

**Current symptom:** Large inputs are not yet re-validated against the current live context limit.

**Root cause status:** Previous failures were caused by insufficient context budget. Runtime has since been raised to `12288`; pending item is proof-by-canary on current revision.

**Current cluster state:**
1. `vllm-server` is deployed with `--max-model-len 12288`
2. `ingest-watcher` is deployed and `Ready 1/1`
3. `ingest-watcher-cognify-config` reports `COGNEE_CALL_ISOLATION=false`

**What the latest canary proved:**
1. Lance schema repair did not regress
2. Pipeline reached Cognify on the live cluster
3. Historical hard blocker was context length (`8505 > 8192`)
4. The asyncio/event-loop hypothesis remains secondary because this run never got past the context gate

**Next validation after remediation:** rerun a large-document canary and confirm end-to-end graph completion without:
1. `ContextWindowExceededError`
2. `different event loop` / asyncio lock failures
3. Lance schema regression

**Current status:** remediation applied; live re-validation required.

### Known Blocker D: Embedding Service Timeout During Graph Indexing (🟡 Mitigated, Long-Run Validation Active)

**Discovered:** During first large-document canary (`canary_context_chunking_1773751649.txt`), pipeline reached `cognee_cognify_inflight` stage (85% progress, graph edges extracted successfully), then failed with: `EmbeddingException: Embedding request timed out. Check EMBEDDING_ENDPOINT connectivity. (Status code: 422)`.

**Root cause (identified & verified):** 
- Cognee's `LiteLLMEmbeddingEngine` has hardcoded `asyncio.wait_for(timeout=30.0)` per embedding request (not configurable in running code)
- Cognee's default batch_size is 36 when `EMBEDDING_BATCH_SIZE` env is NOT set
- Ingest-watcher was NOT passing `EMBEDDING_BATCH_SIZE` to Cognee, causing it to use the default 36
- With batch_size=36 and 30-second per-request timeout: ~34 items/second throughput requirement is too aggressive under network jitter or embedding-server pod cold-start latency
- Cognee internal graph element vectorization (metadata like "is_part_of", "contains") batched at 36 items → ~30+ concurrent embedding calls → overwhelming per-request latency

**Mitigation deployed (2026-03-17):**
- `EMBEDDING_BATCH_SIZE: "10"` added to `ingest-watcher` ConfigMap
- Reduces per-request requirement to ~12 items/second (2.8x safety margin)
- Aligns with prior mitigation documented in `Embedding_Performance_Guide.md` (batch_size 36→10, >95% success rate)
- Watcher pod restarted and config verified live

**Latest live evidence (2026-03-18):**
- Prior large canary `canary_cognify_1773835417.txt` failed with `EmbeddingException` (422 timeout).
- After runtime retune (`batch=6`, embed timeout patch `240s`, autoscale includes `embedding-server`), follow-up canary `canary_cognify_retune_1773836423.txt` advanced to `85%` and remained active without immediate timeout failure.

**Current status:** mitigation improved early failure behavior; terminal success/failure boundary for large canaries is still under observation.

### Known Blocker E: Cognify Stage Timeout At 1200s (🟡 Config Drift Corrected, Re-Validation Pending 2026-03-17)

**Observed failure:** Canary `canary_vllm_contextfix_1773745903.txt` remained in `cognee_cognify_inflight` (85%) and terminated with:
- `failure_code: pipeline_stage_timeout`
- `Stage timeout exceeded ... elapsed_s=1201.2, limit_s=1200`

**Live-state verification (post-incident):**
1. Running watcher pod environment now reports `COGNIFY_TIMEOUT_S=1800`.
2. Repo manifest also defines `COGNIFY_TIMEOUT_S: "1800"`.
3. The timeout incident therefore maps to an older runtime revision/config state before the latest restart.

**Operational implication:**
1. Timeout guard is still expected behavior, but limit is now 1800s instead of 1200s.
2. Next canary must be re-run against the current pod revision before any further timeout tuning.

**Next validation gate (required):**
1. Re-run large canary on current watcher revision.
2. Confirm no terminal `pipeline_stage_timeout` at 1200s.
3. If timeout still occurs near 1800s, increase `COGNIFY_TIMEOUT_S` based on observed p99 stage duration and keep failure classification unchanged.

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
  - `COGNEE_CALL_ISOLATION=false`
- vLLM startup hardened with `--generation-config vllm` to avoid model-repo default override drift.

**Current blockers:**
- SGLang remains blocked for this hardware profile: official `lmsysorg/sglang` ROCm images target MI-series only (gfx942/gfx950), while cluster GPU is gfx1100 (RX 7900 XTX).
- `deploy/k3s/llama-box` kustomize apply currently fails due to a pre-existing ingress resource registration conflict; rollout workaround is targeted `kubectl apply -f` on changed manifests.

**Pending validation:**
- Run a fresh ingest and confirm retries remain on `openai/cognify` unless `COGNIFY_ALLOW_SECONDARY=true` is explicitly enabled.
- Re-remediate large-document context handling; latest live canary failed at `8505 input tokens > 8192 max` before any asyncio failure could be observed.

### Fixed: Ingress Conflict (2026-03-16)

**Problem:** `cognee.fluxibri.lan` was defined in both `open-webui/ingress.yaml` and `cognee/resources/ingress-ui.yaml`, causing 500 errors.

**Fix:** Removed duplicate rule from `open-webui/ingress.yaml`, kept dedicated `cognee/resources/ingress-ui.yaml`.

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
