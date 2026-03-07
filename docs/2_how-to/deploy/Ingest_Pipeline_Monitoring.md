---
title: "Ingest Pipeline Monitoring & Status Transparency"
summary: "Real-time monitoring of document upload processing with transparent status tracking"
updated: 2026-03-07
---

# Ingest Pipeline Monitoring

The Fluxibri ingest pipeline provides real-time, transparent status updates as your documents are being processed through **Layout Analysis (Docling)** → **Vectorization (Cognee)** → **Knowledge Graph Building**.

## Why Monitoring Matters

Previously, documents would show `processing` for minutes or hours without any indication of what was happening inside. Now:

- **Live Heartbeats**: Status updates every 5 seconds during long operations
- **Process Metrics**: Worker CPU/RAM consumption, elapsed time, pages detected
- **Clear Substages**: `docling_request_started` → `docling_request_inflight` → `docling_response_received`
- **Restart Resilience**: Interrupted jobs resume automatically when the watcher restarts

## Status API Fields

### Core Status
| Field | Type | Example | Meaning |
|-------|------|---------|---------|
| `filename` | string | `uuid_Document.pdf` | Original upload filename |
| `status` | enum | `processing`, `ingested`, `failed`, `pending_resume` | Current job state |
| `percentage` | integer | 55 | Progress estimate (0-100) |
| `updated_at` | ISO-8601 | `2026-03-07T16:16:30.123456` | Last status update timestamp |

### Transparency Fields (NEW)
| Field | Type | Example | Meaning |
|-------|------|---------|---------|
| `status_age_s` | float | 45.3 | Seconds since last update (detects stalls) |
| `is_live` | boolean | `true` | Status is recent (<30s old) |
| `is_stale` | boolean | `false` | Status is old (>30s, job may be stuck) |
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
curl http://localhost:8090/api/ingest/status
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
curl http://localhost:8090/api/ingest/status/<filename>
```

### Poll for completion (shell script)
```bash
#!/bin/bash
FILENAME="uuid_Document.pdf"
while true; do
  STATUS=$(curl -s http://localhost:8090/api/ingest/status/$FILENAME | jq -r '.status')
  AGE=$(curl -s http://localhost:8090/api/ingest/status/$FILENAME | jq -r '.status_age_s')
  STEP=$(curl -s http://localhost:8090/api/ingest/status/$FILENAME | jq -r '.current_step')
  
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
- Cancel and retry if needed: `curl -X POST http://localhost:8090/api/ingest/cancel/<filename>`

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
# 1. Check Docling health
docker compose -f deploy/compose/docker-compose.yml exec -T ingest-watcher \
  curl -s http://docling:5001/health | jq

# 2. Check Docling memory
docker stats --no-stream fluxibri-docling

# 3. Check worker logs
docker compose -f deploy/compose/docker-compose.yml logs --tail=100 docling
```

**Common causes:**
- Large PDF (>500 pages) takes hours to parse
- Docling OOM: Increase memory limit in docker-compose.yml
- Network timeout: Restart Docling service

### Job stuck on "ingesting" or "cognifying"
```bash
# 1. Check Cognee SDK logs
docker compose -f deploy/compose/docker-compose.yml logs --tail=100 ingest-watcher | grep -i cognee

# 2. Check embedding server
docker compose -f deploy/compose/docker-compose.yml exec -T ingest-watcher \
  curl -s http://embedding-server:8000/v1/models | jq

# 3. Check LiteLLM logs
docker compose -f deploy/compose/docker-compose.yml logs --tail=100 litellm | grep -i error
```

**Common causes:**
- LiteLLM authentication error: Check `LLM_API_KEY` environment variable
- Embedding model offline: Restart `embedding-server`
- Out of memory: Reduce batch size in `ingest_watcher.py`

### Cancelled job won't restart
```bash
# 1. Remove cancel signal
docker compose -f deploy/compose/docker-compose.yml exec -T ingest-watcher \
  rm /app/uploads/.status/<filename>.cancel

# 2. Mark for resume
docker compose -f deploy/compose/docker-compose.yml exec -T ingest-watcher \
  sh -c 'echo "{\"status\": \"pending_resume\"}" > /app/uploads/.status/<filename>.status.json'

# 3. Restart watcher
docker compose -f deploy/compose/docker-compose.yml restart ingest-watcher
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
| `DOCLING_HEARTBEAT_INTERVAL` | `5` | Heartbeat frequency (seconds) |
| `INGEST_STATUS_STALE_SECONDS` | `30` | Threshold for `is_stale=true` |
| `DEFAULT_INGEST_USER` | `anonymous` | Fallback user ID |
| `ORG_DATASET_NAME` | `org_shared` | Shared knowledge graph dataset |

Set in `deploy/compose/docker-compose.yml` under `ingest-watcher` and `ingest-status-api` services.

## Related Documentation

- [Document Upload & RAG](../deploy/Open_WebUI_RAG_Setup.md)
- [Cognee Integration](../../4_explanation/Cognee_Integration_Strategy.md)
- [LLM Inference Stack](../../3_reference/LLM_Inference_Stack_Guide.md)
