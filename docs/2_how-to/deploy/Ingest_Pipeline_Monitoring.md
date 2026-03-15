---
title: "Ingest Pipeline Monitoring & Status Transparency"
summary: "Real-time monitoring of document upload processing with transparent status tracking"
updated: 2026-03-14
---

# Ingest Pipeline Monitoring

The Fluxibri ingest pipeline provides real-time, transparent status updates as your documents are being processed through **Layout Analysis (Docling)** → **Vectorization (Cognee)** → **Knowledge Graph Building**.

## Why Monitoring Matters

Previously, documents would show `processing` for minutes or hours without any indication of what was happening inside. Now:

- **Live Heartbeats**: Status updates every 5 seconds during long operations
- **Process Metrics**: Worker CPU/RAM consumption, elapsed time, pages detected
- **Clear Substages**: `docling_incremental_preparing` → `docling_async_polling` → `docling_response_received`
- **Restart Resilience**: Interrupted jobs resume automatically when the watcher restarts
- **Async Timeout Recovery**: Async Docling status polling survives long-running jobs with bounded retries and explicit timeout recovery logic
- **Atomic Status Writes**: Status JSON updates are written via temp-file + replace to avoid partial/corrupt files on interruption
- **Embedding Contract Preflight**: Every ingest run validates embedding vector dimension contract before parsing/ingestion work starts

## Status API Fields

### Core Status
| Field | Type | Example | Meaning |
|-------|------|---------|---------|
| `filename` | string | `uuid_Document.pdf` | Original upload filename |
| `status` | enum | `processing`, `ingested`, `failed`, `pending_resume` | Current job state |
| `percentage` | integer | 55 | Progress estimate (0-100) |
| `pct` | integer | 55 | Compatibility alias for fast polling scripts |
| `updated_at` | ISO-8601 | `2026-03-07T16:16:30.123456` | Last status update timestamp |

### Transparency Fields (NEW)
| Field | Type | Example | Meaning |
|-------|------|---------|---------|
| `status_age_s` | float | 45.3 | Seconds since last update (detects stalls) |
| `is_live` | boolean | `true` | Status is recent (<30s old) |
| `is_stale` | boolean | `false` | Status is old (>30s, job may be stuck) |
| `is_quarantined` | boolean | `false` | Active-state status is stale beyond quarantine threshold and hidden from default list |
| `quarantine_reason` | string/null | `active_state_without_heartbeat_over_900s` | Why an entry was quarantined |
| `details.run_id` | string | `00350daa-ace0-4ea5-b00f-b7059a9cab24` | Correlation ID for one watcher pipeline run |
| `details.failure_code` | string/null | `llm_connection_error` | Classified failure reason for alerting/triage |
| `details.failure_code` | string/null | `embedding_dimension_contract_violation` | Preflight detected mismatch between configured and actual embedding dimensions |
| `current_step` | string | `docling_request_inflight` | Detailed substage identifier |
| `is_resuming` | boolean | `false` | Job was interrupted and is restarting |

### Detailed Telemetry (during active stages)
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

## Monitoring the API

### Get all jobs
```bash
curl http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status
```

Default behavior: quarantined stale active-state entries are excluded from the list response.

To include them for forensic inspection:

```bash
curl "http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status?include_quarantined=true"
```

Response:
```json
{
  "total_files": 1,
  "files": [
    {
      "filename": "2eca99f3-..._Document.pdf",
      "display_name": "Document.pdf",
      "status": "processing",
      "percentage": 55,
      "status_age_s": 2.1,
      "is_live": true,
      "is_stale": false,
      "current_step": "docling_request_inflight",
      "is_resuming": false,
      "updated_at": "2026-03-07T16:16:30.123456",
      "details": {
        "stage": "parsing",
        "substage": "docling_request_inflight",
        "parsing_elapsed_s": 120.5,
        ...
      },
      "history": [
        {
          "timestamp": "2026-03-07T16:16:10.000000",
          "message": "Layout-Analyse gestartet (Docling)...",
          "snippet": "First 80 characters of extracted text..."
        }
      ]
    }
  ]
}
```

### Get single job status
```bash
curl http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status/<filename>
```

### Poll for completion (shell script)
```bash
#!/bin/bash
FILENAME="uuid_Document.pdf"
while true; do
  STATUS=$(curl -s http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status/$FILENAME | jq -r '.status')
  AGE=$(curl -s http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status/$FILENAME | jq -r '.status_age_s')
  STEP=$(curl -s http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/status/$FILENAME | jq -r '.current_step')
  
  echo "[$STEP] Status: $STATUS (age: ${AGE}s)"
  
  if [ "$STATUS" = "ingested" ]; then
    echo "✅ Complete!"
    break
  elif [ "$STATUS" = "failed" ]; then
    echo "❌ Failed!"
    break
  fi
  
  sleep 5
done
```

## Interpreting Job States

### `processing` (In Progress)
- Job is actively being processed
- `is_live=true`: Heartbeat arrived recently (healthy)
- `is_stale=true`: No heartbeat in 30s (may be stuck)

**What to do if stale:**
- Wait a bit longer (Docling can take 10+ minutes for large PDFs)
- Cancel and retry if needed: `curl -X POST http://ingest-status-api.default.svc.cluster.local:8090/api/ingest/cancel/<filename>`

### `pending_resume` (Watcher Restarting)
- Job was interrupted by watcher crash/restart
- Automatically resumes processing
- **No user action needed**

### `ingested` (Complete)
- ✅ Document successfully processed
- Text extracted, vectorized, and knowledge graph built
- Ready for RAG queries in Open WebUI

### `failed` (Error)
- ❌ Processing stopped due to error
- Check `error` field for details
- File moved to `/app/uploads/failed/`
- **User can retry**: Upload again or contact admin

### `orphaned` (Recovery Failed)
- Job metadata exists but source file is missing
- Happens only after watcher restart if file was deleted
- Manual cleanup recommended

## Troubleshooting

### Canonical K3s checks (current production path)

```bash
# 1. Status API reachability + overview
kubectl exec -n default deploy/ingest-status-api -- \
  python3 - <<'PY'
import glob, json
files = sorted(glob.glob('/app/uploads/.status/*.status.json'))
print(f'status_files={len(files)}')
for path in files[-10:]:
    data = json.load(open(path))
    print(data.get('filename'), data.get('status'), data.get('pct'), data.get('substage'), data.get('updated_at'))
PY

# 2. Watcher progress / retries / failures
kubectl logs -n default deployment/ingest-watcher --since=20m | \
  rg -i 'docling\.async\.poll\.progress|retry|timeout|completed|failed|error|exception'

# 3. Docling polling health
kubectl logs -n default deployment/docling --since=20m | \
  rg -i '/v1/status/poll|/health| 5[0-9]{2} '
```

### Status directory contract

- Canonical status directory is `/app/uploads/.status`.
- Status API and watcher must both mount the same PVC subPath (`uploads`) and read/write in that directory.
- Do not use legacy paths like `/app/shared/.ingest-status` for live diagnostics.

### Stale-status quarantine (operator defaults)

- The API marks active-state entries (`processing`, `pending_resume`, `cancelling`) as quarantined when `status_age_s` exceeds `INGEST_STATUS_QUARANTINE_SECONDS` (default `900`).
- Quarantined entries are hidden from `/api/ingest/status` by default to reduce incident noise.
- Quarantined entries remain available via `include_quarantined=true` and via single-file lookups.

### Idempotency guarantees (runtime behavior)

- Original upload files remain under `/app/uploads/` (watcher copies to `processed/` or `failed/`, does not move source).
- Status files are updated atomically (temp file + `os.replace`) to avoid torn JSON writes after crash/restart.
- Per-file watcher lock files (`/app/uploads/.status/<filename>.lock`) prevent duplicate concurrent processing of the same file.
- Stale locks are reclaimed automatically after `FILE_LOCK_STALE_SECONDS` (default `7200`) to avoid permanent deadlocks after interrupted runs.
- Resume flow is bounded with `MAX_RESUME_RETRIES` and marks unrecoverable jobs as terminal `failed`.
- Resume restoration from archive paths is copy-based, preserving forensic artifacts and avoiding destructive moves.

### Embedding contract guardrail (runtime behavior)

- The watcher now runs an embedding preflight at pipeline start (`embedding.preflight.checked`).
- It probes `EMBEDDING_ENDPOINT` with `EMBEDDING_MODEL` and validates the returned vector length against `EMBEDDING_DIMENSIONS`.
- On mismatch, the run fails fast with `failure_code=embedding_dimension_contract_violation` before expensive parse/cognify work begins.
- This guardrail prevents partially-ingested datasets after silent embedding model/schema drift.

### Why long-running jobs still feel like a black box

Even with async polling, long PDF ingests can still look intransparent from the UI perspective. This is expected today and has specific technical causes:

1. Limited native progress metadata from Docling async API:
- The watcher receives frequent `task_status` updates, but `task_meta` is often sparse (`num_docs`, `num_processed` are `null`).
- Result: progress cannot be mapped to a reliable page-level percentage, so UI remains around coarse bands (for example ~35%) for long periods.

2. Queue-state and worker-state are not equivalent to user-visible completion:
- `task_status=started` confirms activity, not proximity to completion.
- Without detailed per-page counters, "started" over 20+ minutes feels like no movement, even while work continues.

3. Retry handovers can reset task identity without obvious UX continuity:
- On transient network or Docling restarts, watcher retries may create a new `task_id`.
- Technical continuity exists, but users can perceive this as a hidden restart if only the high-level status is shown.

4. Status files are job-centric, not stage-metric-centric:
- Current status model focuses on state transitions (`processing`, `failed`, `ingested`) and heartbeat timestamps.
- It does not yet persist richer SLO-style fields (pages/sec, chunks emitted, estimated remaining time).

5. Mixed historical and active entries can pollute operator intuition:
- Old failed entries and stale processing metadata can coexist with active jobs.
- If not filtered, this creates a "multiple active failures" impression even when only one job is truly live.

### What is already visible (and should be trusted)

- `updated_at` keeps advancing for live jobs.
- Watcher logs show continuous `docling.async.poll.progress` events with increasing `task_poll_count`.
- `pipeline.failed` and `pipeline.completed` events remain authoritative terminal markers.

### What is still missing for full transparency

- Stable per-page progress from Docling (`num_processed`/`num_docs` consistently populated).
- User-facing ETA and throughput metrics.
- Automatic stale-status quarantine to hide non-live entries by default.

### Operational recommendations until richer progress exists

- Treat increasing `task_poll_count` plus fresh `updated_at` as "alive and progressing".
- Use `is_live` / `status_age_s` as primary liveness signal, not percentage alone.
- Filter status views to active states when monitoring incidents.
- Keep watcher and docling logs side-by-side during long runs to avoid false stall diagnosis.

### March 2026 Incident: Intermittent Ingest Failures (Root Cause + Fix)

#### Phase 1: Instructor Multi-Tool-Call Error (17:22–17:55 UTC)

**Observed error signatures:**
- `Instructor does not support multiple tool calls, use List[Model] instead`
- `OpenAIException - Connection error`
- `Docling request error ... Failed to establish a new connection: [Errno 111] Connection refused` (directly after service restart)

**Root cause breakdown:**
1. **Structured-output incompatibility path** in local Compose routing for Cognee/Instructor when model aliasing was not fully aligned with local LiteLLM behavior.
2. **Transient startup race** between `ingest-watcher` and `docling` after restart, causing short `connection refused` windows.

**Applied fix in local Compose:**
- In `deploy/compose/litellm-config.yaml`
  - Added `parallel_tool_calls: false` for local eco routes.
  - Added explicit aliases for `gpt-4o-mini` and `openai/gpt-4o-mini` mapped to local Qwen backend.
- In `deploy/compose/docker-compose.yml`
  - Set `LLM_MODEL=openai/gpt-4o-mini` for `cognee-mcp` and `ingest-watcher`.

**Status:** Config changes applied at 17:55 UTC

#### Phase 2: LiteLLM Config Reload Failure (17:55–18:30+ UTC)

**Observed error:**
```
litellm.BadRequestError: OpenAIException - {'error': '/chat/completions: Invalid model name passed in model=gpt-4o-mini. Call `/v1/models` to view available models for your key.'}
```

**Symptoms:**
- New retries after Phase 1 fix still failing at `cognee_add_inflight`
- `/v1/models` endpoint returns only 4 IDs (missing `gpt-4o-mini` aliases)
- Cognee SDK exhausts 5 retry attempts, job marked `failed`

**Root Cause (Confirmed):**
**LiteLLM Config Reload Timing Issue** — Config changes not loaded by running container.

Evidence timeline:
- `17:24:18 UTC` — LiteLLM container started
- `17:55:46 UTC` — litellm-config.yaml modified (**31 minutes after start**)
- Config file mounted and present in container with correct aliases
- LiteLLM loads config **only at startup** (no hot-reload by default)
- Running container never picked up new model alias definitions

Verification commands used:
```bash
# Config exists in container WITH gpt-4o-mini aliases
docker exec fluxibri-litellm-local cat /app/config.yaml | grep "gpt-4o-mini"
# → Returns alias definitions ✅

# But runtime /v1/models endpoint missing them
curl http://localhost:4000/v1/models | jq '.data[].id'
# → Before restart (broken): missing "gpt-4o-mini" aliases ❌
# → After restart (expected): "eco", "qwen2.5-3b", "gpt-4o-mini", "openai/gpt-4o-mini", "text-embedding-3-small", "text-embedding-ada-002" ✅

# Container start time vs config modification time
docker inspect fluxibri-litellm-local --format='{{.State.StartedAt}}'
stat -c '%y' deploy/compose/litellm-config.yaml
# → Container started 31min BEFORE config change
```

**Mitigation Strategy:**
1. **Immediate:** Restart LiteLLM container to load current config
   ```bash
   docker compose -f deploy/compose/docker-compose.yml restart litellm
   ```
2. **Verification:** Confirm `/v1/models` includes `gpt-4o-mini` aliases post-restart
3. **Process Fix:** Always include container restart in LiteLLM config change workflow
4. **Documentation:** Update deployment runbooks with restart requirement

**Best Practice (Community Standard):**
LiteLLM requires explicit service restart after config file changes:
```bash
# CORRECT pattern
docker compose restart litellm

# INSUFFICIENT (common mistake)
# - Edit config file
# - Assume volume mount = live reload ❌
```

**Operational note:**
- After any restart, wait for Docling health before triggering retries:
```bash
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:5005/health
```
Expected: `200`.

**Verification pattern:**
- Monitor top job progress and ensure percentage advances over time.
- Confirm `/v1/models` contains all required aliases
- Check logs for absence of "Invalid model name" errors

**Readability note (all personas):**
- **Beginner:** Prüfe nur, ob `gpt-4o-mini` in `/v1/models` sichtbar ist.
- **Developer:** Prüfe zusätzlich Alias-Mapping und `model_group` in LiteLLM-Logs.
- **Operator:** Verankere `restart litellm` als Pflichtschritt nach jeder Config-Änderung.

#### Phase 3: Startup Hardening & Idempotency (post-incident)

After the incident analysis, the local compose stack was hardened to reduce startup races and log noise:

- `ingest-watcher` now waits for healthy dependencies via Compose conditions:
  - `docling: service_healthy`
  - `litellm: service_healthy`
  - `embedding-server: service_healthy`
- LiteLLM startup debug noise reduced by removing `--detailed_debug` from local compose command.
- Open WebUI local defaults hardened:
  - Explicit localhost CORS origins instead of wildcard
  - Explicit `USER_AGENT` to avoid startup warning

Expected result:
- Fewer transient `connection refused` errors during cold start.
- Cleaner startup logs (focus on actionable errors).

Known benign warnings (local profile):
- SearXNG may still log startup messages for upstream engines (`ahmia`, `torch`) being set inactive.
- This is non-blocking for local search as configured active engines remain healthy.

### Job stuck on "parsing" for >20 minutes
```bash
# 1. Check Docling health in-cluster
kubectl run -n default --rm -i --restart=Never curl-docling --image=curlimages/curl:8.8.0 -- \
  sh -lc 'curl -fsS http://docling:5001/health'

# 2. Check watcher parsing telemetry
kubectl logs -n default deployment/ingest-watcher --since=30m | \
  rg -i 'docling\.parse\.in_progress|docling\.async\.poll\.progress|rss_mb|timeout'

# 3. Check Docling pod resource pressure
kubectl top pod -n default -l app=docling
```

**Common causes:**
- Large PDF (>500 pages) takes hours to parse
- Docling OOM: Increase memory limit in docker-compose.yml
- Network timeout: Restart Docling service

### Job stuck on "ingesting" or "cognifying"
```bash
# 1. Check Cognee SDK stage logs
kubectl logs -n default deployment/ingest-watcher --since=30m | rg -i 'cognee\.add|cognee\.cognify|cognify|failed|retry'

# 2. Check embedding server readiness
kubectl logs -n default deployment/embedding-server --since=15m | tail -80

# 3. Check LiteLLM errors in llama-box-system
kubectl logs -n llama-box-system deployment/litellm --since=30m | rg -i 'error|timeout|badrequest'
```

**Common causes:**
- LiteLLM authentication error: Check `LLM_API_KEY` environment variable
- Embedding model offline: Restart `embedding-server`
- Out of memory: Reduce batch size in `ingest_watcher.py`

### Cancelled job won't restart
```bash
# 1. Remove cancel signal
kubectl exec -n default deploy/ingest-watcher -- \
  rm -f /app/uploads/.status/<filename>.cancel

# 2. Patch status file to pending_resume
kubectl exec -n default deploy/ingest-watcher -- \
  python3 - <<'PY'
import json
path = '/app/uploads/.status/<filename>.status.json'
data = json.load(open(path))
data['status'] = 'pending_resume'
open(path, 'w').write(json.dumps(data, indent=2))
print('patched', path)
PY

# 3. Restart watcher to force immediate rescan
kubectl rollout restart deployment/ingest-watcher -n default
```

## Performance Baselines

| Document Type | Pages | Docling Duration | Cognee Duration | Total |
|---|---|---|---|---|
| Simple text PDF | 10 | ~10s | ~30s | ~40s |
| Complex layout PDF | 50 | ~2min | ~2min | ~4min |
| Scanned PDF (OCR) | 100 | ~10min | ~5min | ~15min |
| Large document | 500+ | 30min+ | 10min | 40min+ |

**Tuning:**
- Increase `DOCLING_HEARTBEAT_INTERVAL` in docker-compose.yml to reduce status writes
- Reduce embedding batch size (36→10 recommended for stability)
- Increase LiteLLM timeouts for large documents

## Architecture

```
┌─────────────┐
│  Open WebUI │  (Upload: POST /api/v1/files/?process=true)
└──────┬──────┘
       │
       v
┌──────────────────┐
│ Upload Directory │  (/app/uploads/*.pdf)
│  /app/uploads/   │
└──────┬───────────┘
       │
       v
┌─────────────────────────────────────┐
│  Ingest Watcher (services/...py)    │
│  - Monitors /uploads directory      │
│  - Scans for interrupted jobs       │
│  - Writes status every 5-30 seconds │
└──────┬──────────────────────────────┘
       │
       ├─> Docling ────> [Worker metrics via /proc]
       │
       ├─> Cognee.add() ─> [Async heartbeat]
       │
       └─> Cognee.cognify() ─> [Async heartbeat]
       │
       v
┌──────────────────────┐
│ Status Directory     │
│ /app/uploads/.status│  (JSON status files)
└──────┬───────────────┘
       │
       v
┌──────────────────────────────────────┐
│ Ingest Status API (Flask)            │
│ - Reads status files                 │
│ - Enriches with derived fields       │
│ - Returns via HTTP (CORS enabled)    │
└──────────────────────────────────────┘
```

## Configuration

### Available Environment Variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `UPLOAD_DIR` | `/app/uploads` | Where to scan for files |
| `DOCLING_URL` | `http://docling:5001` | Docling server endpoint |
| `DOCLING_HEARTBEAT_INTERVAL` | `15` | Heartbeat frequency (seconds) |
| `DOCLING_ASYNC_POLL_INTERVAL_S` | `5` | Async status poll cadence |
| `DOCLING_ASYNC_STATUS_TIMEOUT_S` | `3600` | Max async poll duration before retry/fail |
| `DOCLING_ASYNC_RESULT_RETRIES` | `4` | Result-fetch retries after async completion |
| `DOCLING_ASYNC_RESULT_RETRY_BACKOFF_S` | `2` | Linear backoff step between result retries |
| `DOCLING_RETRY_ATTEMPTS` | `3` | Full conversion retries on transient failure |
| `DOCLING_RETRY_BACKOFF_S` | `2` | Backoff base for conversion retries |
| `DOCLING_MAX_FILE_BYTES` | `60000000` | Hard size cap for safe parse path |
| `DOCLING_INCREMENTAL_MIN_FILE_BYTES` | `15000000` | Enable page-window mode above this size |
| `DOCLING_INCREMENTAL_PAGE_WINDOW` | `8` | Pages per incremental parse window |
| `DOCLING_INCREMENTAL_MAX_WINDOWS` | `160` | Safety cap against endless page loops |
| `FILE_LOCK_STALE_SECONDS` | `7200` | Reclaim threshold for stale per-file processing locks |
| `LOG_ERROR_MAX_CHARS` | `2000` | Max error payload length persisted in watcher logs/status |
| `MAX_RESUME_RETRIES` | `3` | Restart-resume attempts per interrupted job |
| `INGEST_STATUS_STALE_SECONDS` | `30` | Threshold for `is_stale=true` |
| `DEFAULT_INGEST_USER` | `anonymous` | Fallback user ID |
| `ORG_DATASET_NAME` | `org_shared` | Shared knowledge graph dataset |

Set for K3s in `deploy/k3s/core/cognee/resources/ingest-watcher.yaml` and `deploy/k3s/core/cognee/resources/ingest-status-api.yaml`.

### Deployment and rollout (K3s)

```bash
kubectl apply -k deploy/k3s/core/cognee/resources/
kubectl rollout status deployment/ingest-watcher -n default --timeout=180s
kubectl rollout status deployment/ingest-status-api -n default --timeout=180s
```

## Related Documentation

- Document Upload & RAG
- [Cognee Integration](../../4_explanation/Cognee_Integration_Strategy.md)
- [LLM Inference Stack](../../3_reference/LLM_Inference_Stack_Guide.md)
