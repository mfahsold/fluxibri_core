---
title: "Ingest Pipeline Monitoring"
summary: "Operator reference for the Fluxibri ingest pipeline: status API, scale-to-zero autoscale, troubleshooting, and configuration."
updated: 2026-03-16
---

# Ingest Pipeline Monitoring

Documents flow through three stages: **Layout Analysis (Docling)** → **Vectorization (Embedding Server)** → **Knowledge Graph Building (Cognee)**. The watcher drives all stages, writes atomic status files, and auto-scales idle dependencies.

---

## Current Operational Status (2026-03-16)

### Pipeline Health

| Stage | Status | Notes |
|-------|--------|-------|
| Upload | ✅ healthy | Open WebUI → `/app/uploads/` |
| Docling parse | ✅ healthy | Auto-scaled from 0 at ingest start |
| Cognee add | ✅ healthy | Watcher deployment restarted with updated model retry logic |
| Cognee cognify | 🟡 route pinned, E2E verification pending | `openai/cognify` now visible in authenticated LiteLLM `/v1/models`; fallback env empty |
| Scale-to-zero autoscale | ✅ validated | `dependency.scale.requested`/`ready` events confirmed live |
| Embedding server | ✅ healthy | Auto-scaled from 0 at ingest start |
| vLLM runtime | ✅ running | `vllm-server` ready (Qwen3-8B, `/health` probes green) |
| LiteLLM routing | ✅ updated | `default_fallbacks: []`, explicit `openai/cognify` route active |
| Cognee Graph Visualizer | ✅ healthy | Fixed ingress conflict (2026-03-16) |

### Ingest Statistics (2026-03-16)

| Metric | Value |
|--------|-------|
| Total ingested files | 11 |
| Successfully processed | 11 (100%) |
| Graph mode | `graph_degraded_vector_only` (fallback) |

### Known Blocker: Cognify Tool-Call Schema Incompatibility

When `heavy` tier is unavailable and LiteLLM falls back to `perf` or `eco`, those models respond with plain text instead of the `tool_calls` payload Cognee/Instructor expects. This stalls `cognee_cognify_inflight` for 300–600 s before timing out.

**Symptoms:** status stuck at ~85% with advancing `elapsed_s` heartbeat; LiteLLM logs show `Instructor does not support multiple tool calls, use List[Model] instead`.

**Mitigation:** `LLM_INSTRUCTOR_MODE=""` (auto-detect) is set; failure codes `instructor_tool_call_incompatible` and `llm_router_no_available_deployment` make alerting precise. Treat a prolonged `cognee_cognify_inflight` stall as an active blocker — check `heavy` availability first, correlate `run_id` from the status file with LiteLLM logs.

**Pending:** pin Cognee ingest path to `heavy` tier only; disable fallback for ingest workloads.

### Tool-Calling Runtime Decision Status (2026-03-16)

Decision path is now documented in `SGLang_Tool_Calling_Decision_2026-03-16.md`.

**Completed work (rolled out):**
- `vllm-server` deployed and restarted in `llama-box-system`; rollout reached `Available`.
- `litellm` restarted with updated config:
  - `default_fallbacks: []`
  - explicit `openai/cognify` model entry
  - explicit `{"openai/cognify": []}` fallback rule
- `ingest-watcher` restarted with pinned cognify env:
  - `COGNIFY_MODEL_PRIMARY=openai/cognify`
  - `COGNIFY_MODEL_FALLBACK=` (empty)
  - `LLM_MODEL=openai/cognify`
- vLLM startup hardened with `--generation-config vllm` to avoid model-repo default override drift.

**Current blockers:**
- SGLang remains blocked for this hardware profile: official `lmsysorg/sglang` ROCm images target MI-series only (gfx942/gfx950), while cluster GPU is gfx1100 (RX 7900 XTX).
- `deploy/k3s/llama-box` kustomize apply currently fails due to a pre-existing ingress resource registration conflict; rollout workaround is targeted `kubectl apply -f` on changed manifests.

**Pending validation:**
- Run a fresh ingest and confirm no fallback to `openai/perf` in watcher add/cognify retries.
- Verify cognify completion path under load (no prolonged `cognee_cognify_inflight` stalls).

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
3. Polls readiness up to `DEV_AUTOSCALE_SCALEUP_TIMEOUT_S` (default 360 s). On ready: emits `dependency.scale.ready`.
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

**Common causes:** `heavy` tier unavailable (see [Known Blocker](#known-blocker-cognify-tool-call-schema-incompatibility)); LiteLLM auth error; embedding model offline.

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

Set in `deploy/k3s/core/cognee/resources/ingest-watcher.yaml` and `ingest-status-api.yaml`.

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
| `DEV_AUTOSCALE_SCALEUP_TIMEOUT_S` | `360` | Max wait for dependency readiness after scale-up |
| `DEV_AUTOSCALE_IDLE_COOLDOWN_S` | `180` | Idle dwell before scale-down to 0 |
| `DEV_AUTOSCALE_SCALE_DOWN_ON_IDLE` | `true` | Scale ingest dependencies to 0 when idle |
| `STATUS_SNIPPET_MAX_CHARS` | `0` | Status-history snippet cap (0 = disabled) |
| `LLM_INSTRUCTOR_MODE` | `""` | Instructor mode (`""` = auto-detect; recommended for mixed tiers) |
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
