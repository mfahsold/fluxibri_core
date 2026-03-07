---
title: "Ingest Pipeline Incident Analysis (Local Compose)"
summary: "Analyse des Fehlermodus in der Upload→Docling→Cognee Pipeline vom 2026-03-07 inklusive Evidenz, Hypothesen und Next Steps."
updated: 2026-03-07
---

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
