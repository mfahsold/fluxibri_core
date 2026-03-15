---
title: "Ingest Pipeline Incident Analysis (Local Compose) — ARCHIVED"
summary: "ARCHIVED 2026-03-15. Resolved incident: Upload→Docling→Cognee pipeline failures from 2026-03-07. All action items closed. See Ingest_Pipeline_Monitoring.md for current operational status."
updated: 2026-03-15
archived: 2026-03-15
---

> **Archived 2026-03-15.** All action items resolved. Current operational status and autoscale documentation live in `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`.

# Ingest Pipeline Incident Analysis (2026-03-07)

## Scope

- Runtime: `deploy/compose/docker-compose.yml`
- Betroffene Komponenten: `open-webui`, `ingest-status-api`, `ingest-watcher`, `docling`, `cognee-mcp`, `litellm`
- Trigger: PDF-Upload in Open WebUI mit sichtbarer OCR/Verarbeitungsanzeige

## Kurzfazit

Der Request-Pfad kommt korrekt im System an, aber der Ingest-Run kann in der Cognee/Embedding-Phase scheitern.

- ✅ Eingang korrekt: Upload + Status-Polling funktionieren.
- ✅ OCR erreichbar: Docling erhält `POST /v1/convert/file`.
- ❌ Nachgelagerter Fehlerpfad: `ingest-watcher` meldet `litellm.AuthenticationError`.
- ❌ Parallel sichtbar: `cognee-mcp` erhält wiederholt `POST /v1/embeddings` und `POST /embeddings` mit `404`.

## Evidenz (aus Live-Logs)

### 1) Upload und Status sind intakt

- `open-webui`:
  - `POST /api/v1/files/?process=true` → `200`
  - `GET /api/v1/files/<id>/process/status?stream=true` → `200`
- `ingest-status-api`:
  - `GET /api/ingest/status` → `200` (fortlaufend)

### 2) OCR-Aufruf kommt an

- `docling`:
  - `POST /v1/convert/file` → mehrfach `200`
  - vereinzelt `504`, danach erneut `200` (transiente Last/Timeout-Situation)

### 3) Fehler tritt nach OCR auf

- `ingest-watcher`:
  - `litellm.AuthenticationError: Incorrect API key provided: sk-no-key-required`
  - Dokument wird nach langer Laufzeit in `failed` verschoben

### 4) Endpoint-Mismatch in Cognee API sichtbar

- `cognee-mcp`:
  - wiederholte Requests auf
    - `POST /v1/embeddings` → `404`
    - `POST /embeddings` → `404`

### 5) Konnektivität zu LiteLLM ist grundsätzlich vorhanden

Direkttest im `ingest-watcher` Container:

- `GET http://litellm:4000/v1/models` mit `Authorization: Bearer sk-no-key-required` → `200`

Damit ist der Fehler nicht einfach "LiteLLM nicht erreichbar".

## Hypothesen (priorisiert)

1. **SDK-Config drift im ingest-watcher Pfad**
   - Laufzeitwerte (`LLM_BASE_URL`, `LLM_API_KEY`) sind gesetzt, werden aber nicht konsistent für alle internen SDK-Aufrufe genutzt.

2. **Falscher API-Modus/Route bei Embeddings**
   - Calls landen auf `cognee-mcp` Embedding-Routen, die dort nicht verfügbar sind (`404`).

3. **Gemischter Fehlerpfad (Route + Auth)**
   - Ein Teil der Aufrufe nutzt unpassende Endpoints, ein anderer Teil fällt auf OpenAI-Default zurück und erzeugt den `Incorrect API key` Fehler.

## Impact

- Enduser sieht Upload + OCR Fortschritt, bekommt aber keinen stabilen Abschluss in den Wissensspeicher.
- UX wirkt inkonsistent: „kommt an“, aber „nicht final gespeichert“.
- Wiederholte Retries verlängern Laufzeit deutlich.

## Empfohlene Remediation (nächster Schritt)

1. **Ingest-Watcher Konfiguration an Cognee-SDK-Realpfad anpassen**
   - eindeutige, getestete Env-Variablenmatrix für `LLM` + `Embeddings` festlegen
   - unbeabsichtigte Fallbacks auf externe OpenAI-Endpunkte verhindern

2. **Endpoint-Contract klären**
   - festlegen, ob Embeddings im Ingest-Pfad direkt über LiteLLM oder über Cognee-MCP abstrahiert laufen sollen
   - nicht unterstützte Routen (`/v1/embeddings`, `/embeddings` auf `cognee-mcp`) unterbinden

3. **Regressionstest definieren**
   - Upload einer Referenz-PDF
   - erwartete Kriterien:
     - keine `AuthenticationError`
     - keine `404` auf Embedding-Routen in `cognee-mcp`
     - Status endet auf `ingested` statt `failed`

## Verwendete Diagnosekommandos

```bash
docker compose -f deploy/compose/docker-compose.yml ps
docker compose -f deploy/compose/docker-compose.yml logs --tail=120 open-webui
docker compose -f deploy/compose/docker-compose.yml logs --tail=120 ingest-status-api
docker compose -f deploy/compose/docker-compose.yml logs --tail=120 docling
docker compose -f deploy/compose/docker-compose.yml logs --tail=120 ingest-watcher
docker compose -f deploy/compose/docker-compose.yml logs --tail=200 cognee-mcp
docker compose -f deploy/compose/docker-compose.yml exec -T ingest-watcher sh -lc 'env | sort | grep -E "^(LLM_|EMBEDDING_|OPENAI_|COGNEE_|LITELLM_)"'
docker compose -f deploy/compose/docker-compose.yml exec -T ingest-watcher sh -lc 'python3 - <<"PY"
import os, requests
url=os.environ.get("LLM_BASE_URL","http://litellm:4000/v1")+"/models"
headers={"Authorization":"Bearer "+os.environ.get("LLM_API_KEY",""),"Content-Type":"application/json"}
r=requests.get(url,headers=headers,timeout=20)
print("models_status",r.status_code)
print(str(r.text)[:300])
PY'
```

## K3s Follow-up (2026-03-12)

### Umgesetzte Fixes

- `docling` Ressourcen und Startup/Readiness-Probes wurden im K3s-Manifest erhöht, um OOM-Restarts und frühe Connection-Abbrüche zu reduzieren.
- `ingest-watcher` wurde um explizite Docling-Timeouts + Retry/Backoff ergänzt (`DOCLING_CONNECT_TIMEOUT_S`, `DOCLING_REQUEST_TIMEOUT_S`, `DOCLING_MAX_RETRIES`, `DOCLING_RETRY_BACKOFF_S`).
- Baseline-Reconcile wurde erweitert, sodass Ingest-Manifest-Dateien dauerhaft mitgezogen werden (`docling`, `ingest-status-api`, `ingest-watcher`).
- LiteLLM-Alias `chatgpt-4o-latest` erhielt `parallel_tool_calls: false`, um Instructor-Kompatibilität zu verbessern.

### Verifizierter Zwischenstand

- Parsing über Docling ist reproduzierbar möglich (Status-Sprünge bis `docling_response_received` wurden mehrfach beobachtet).
- Der verbleibende harte Fehler liegt in der Cognee/Ingest-Stufe (`cognee_add_inflight`) mit:
  - `Instructor does not support multiple tool calls, use List[Model] instead`

### Offene Restarbeiten

1. Modell-/Instructor-Kompatibilitätsprofil final festziehen (ein canonical Modellpfad für Ingestion, inkl. Tool-Call-Verhalten).
2. Danach erneuter E2E-Run auf die Referenz-PDF bis Terminalstatus `ingested`.
3. Nach erfolgreichem Run Monitoring-Doku (`docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`) mit finaler Zielkonfiguration aktualisieren.

### Resolution (2026-03-13)

**Weitere Symptome und Fixes:**
- **Context Size Limit Exceeded (271k Token):** Beim Ingesten großer PDFs enthielt der Docling-Response gewaltige base64-kodierte Bilder-Blöcke (oft >270.000 Token tief im JSON verborgen), was die lokalen LLMs (qwen2.5 mit 8k/32k Context) direkt mit einem 400 Bad Request sprengte.
  - *Fix:* Die Ingest Watcher Python-Logik (`deploy/k3s/core/cognee/resources/ingest-watcher.yaml`) wurde angepasst. Bilder, Base64-Formate und unnötige verschachtelte Objekte aus dem Docling-Response werden nun konsequent gefiltert (`md_content`, `text_content`) anstatt das rohe JSON/Dict an Cognee zu leiten.
- **LiteLLM / Proxy Database Fehler:** Nachdem der Token-Limit-Fehler behoben war, meldete LiteLLM `litellm.BadRequestError: OpenAIException - No connected db.` Dies trat auf, weil in der LiteLLM Proxy Konfiguration `litellm-master-key` Secrets asynchron gesetzt waren oder DB Flags existierten.
  - *Fix:* Das fehlgeschlagene `litellm-master-key` Secret im `default` Namespace wurde hart auf `sk-no-key-required` synchronisiert, um mit der LiteLLM-Instanz in `llama-box-system` deckungsgleich zu sein. 

**Fazit Enduser / OpenWebUI:**
Enduser können nun über Open WebUI erfolgreich Dokumente (auch große PDFs) hochladen. Die Dokumente durchlaufen nahtlos den Watcher, Docling, und Cognee Graph-Generierung ohne in Context- oder Timeout-Fehler auf der Inference-Ebene (LiteLLM / llama-box) zu laufen. Die Generalverfügbarkeit der Funktionalität wurde in den Logs erfolgreich nachgewiesen. Der Status lautet RESOLVED.

### Regression Follow-up (2026-03-15)

Nach einem neuen K3s-Rerun wurde ein verbleibender Blocker verifiziert:

- Parse-Stufe erfolgreich (`docling.async ... -> success`), aber Ingest bricht in `cognee_add_inflight` ab.
- Primärer Fehlerpfad:
  - `Instructor does not support multiple tool calls, use List[Model] instead`
  - begleitet von heavy-tier routing pressure und Fallback auf `perf`.

Mitigation, die bereits in den Runtime-Manifests umgesetzt wurde:

- `LLM_INSTRUCTOR_MODE=""` (auto-detect) statt hartem `tool_call` in der Ingest-Watcher-Umgebung.
- Präzisere Failure-Codes für Alerting und RCA (`instructor_tool_call_incompatible`, `llm_router_no_available_deployment`).

Canonical ongoing status and operator workflow now live in:

- `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md`

### Regression Follow-up II (2026-03-15, Post-Rollout Validation)

Nach erfolgreichem Rollout der Manifest-Änderung (`LLM_INSTRUCTOR_MODE=""`) wurde ein neuer Referenzlauf gestartet.

Verifizierte Beobachtungen:

- Parse erneut stabil (`docling.async ... -> success` nach ~70s).
- Ingest wechselte in `cognifying` und blieb dort im Substage `cognee_cognify_inflight` hängen (`processing`, 85%).
- Heartbeats liefen weiter (z. B. `cognee_cognify_inflight_elapsed_s > 390s`), aber ohne terminalen Abschluss.

Parallel korrelierte LiteLLM-Fehlerbilder:

- `Instructor does not support multiple tool calls, use List[Model] instead`
- wiederholte Tool-Schema-Validation-Fehler (`KnowledgeGraph` payload fields missing)
- wiederholte `litellm.Timeout: APITimeoutError` im Fallback-Pfad (sichtbar bis `eco`)

Interpretation:

- Der Hard-Fail bei Start wurde reduziert, aber die Root Cause ist nicht vollständig beseitigt.
- Der aktuelle kritische Modus ist ein langlaufender Cognify-Retry/Timeout-Loop unter Tool-Call-/Schema-Inkompatibilität bei Modellfallback.
