# Ingest Watcher - Automatic Document Processing

> Auto-ingest pipeline for OpenWebUI uploads → Open Brain (MCP-centric, Option 3)

## Overview

`ingest-watcher` übernimmt den kompletten Hintergrundfluss nach einem Upload in OpenWebUI.

### Zielbild

1. User lädt Datei im OpenWebUI hoch
2. Datei wird automatisch erkannt
3. Inhalt wird gechunkt
4. Chunks werden in Open Brain gespeichert
5. User sieht Fortschritt über die Status-API

## Aktuelle Architektur

```
OpenWebUI Upload (/app/backend/data/uploads)
   ↓
ingest-watcher
   ↓ POST /api/store_memory
mcp-open-brain
   ↓
PostgreSQL open_brain_chunks

Parallel (Feedback):
ingest-status-api (:8090)
```

## Wichtige Änderungen (März 2026)

- Upload-Pfad vereinheitlicht auf `/app/backend/data/uploads`
- Chunking erhöht auf größere, robustere Fenster
- Rekursive Ingestion von `*.ingest-status.json*` verhindert
- Fehlerantworten von Open Brain korrekt als Fehler behandelt
- ARM64-taugliche Compose-Healthchecks im Einsatz

## Konfiguration

### Environment Variablen

```bash
UPLOAD_DIR=/app/backend/data/uploads
MCP_BRAIN_URL=http://mcp-open-brain:8080
LITELLM_URL=http://litellm:4000
EMBEDDING_MODEL=multilingual-e5-large-instruct
ORG_ID=default_org
LOG_LEVEL=INFO
```

### Chunking

```python
CHUNK_SIZE = 2048
CHUNK_OVERLAP = 200
```

Das entspricht typischerweise grob 400–500 Tokens pro Chunk (je nach Textstruktur).

## Docker Compose Integration (relevant)

```yaml
ingest-watcher:
  build:
    context: ../../
    dockerfile: deploy/docker/ingest-watcher/Dockerfile
  environment:
    - UPLOAD_DIR=/app/backend/data/uploads
    - MCP_BRAIN_URL=http://mcp-open-brain:8080
    - EMBEDDING_MODEL=multilingual-e5-large-instruct
  volumes:
    - open-webui-data:/app/backend/data
```

## Ablauf im Detail

### 1) Dateierkennung

Watcher pollt den Upload-Ordner periodisch und sammelt nur echte Uploads:

- erlaubt: `.txt`, `.md`, `.pdf`, `.json`
- ausgeschlossen: versteckte Dateien
- ausgeschlossen: `*.ingest-status.json*`
- ausgeschlossen: bereits in SQLite als verarbeitet markierte Dateien

### 2) Verarbeitung

- Datei lesen
- Text in Chunks zerlegen
- je Chunk `POST /api/store_memory` senden
- Fortschritt in Status-Datei schreiben

### 3) Abschluss

- erfolgreich: Status `ingested`, Datei in `processed/`
- fehlgeschlagen: Status `failed`, Datei in `failed/` (oder verbleibt sichtbar mit Fehler)

## Status-Feedback

Der Watcher schreibt JSON-Statusdateien mit:

- `status`: pending/processing/ingested/failed
- `percentage`: Fortschritt
- `chunk_count`: Anzahl Chunks
- `error`: Fehlertext bei Problemen

Diese Daten werden über `ingest-status-api` für UI/Debug bereitgestellt:

- `GET http://localhost:8090/api/ingest/status`
- `GET http://localhost:8090/api/ingest/status/{filename}`

## Logging & Diagnose

```bash
cd deploy/compose
docker compose logs --since 10m ingest-watcher mcp-open-brain
```

Nützliche Muster:

- `Starting ingestion:`
- `Created X chunks`
- `MCP response: HTTP ...`
- `Successfully ingested ...`
- `API Error:`

## Fehlerbilder

### Upload bleibt auf `pending`

Mögliche Ursachen:

- Watcher nicht healthy
- Upload-Datei nicht im erwarteten Pfad
- Dateityp nicht unterstützt

### `failed` im Status

Mögliche Ursachen:

- Open Brain nicht erreichbar
- Datenbankfehler
- Parsing-Fehler im Quelldokument

### Keine Suchtreffer nach Ingestion

Mögliche Ursachen:

- Frage zu allgemein
- Dokumentinhalt sehr kurz
- Falscher org/user Kontext in der Suche

## Betriebs-Checkliste

```bash
cd deploy/compose

docker compose --profile open-brain --profile ui ps
curl -s http://localhost:8090/api/ingest/status | jq
curl -s http://localhost:4000/v1/models | jq '.data | length'
```

## Support-Dateien

- Watcher Implementierung: `/home/codeai/fluxibri_core/services/ingest_watcher.py`
- Status API: `/home/codeai/fluxibri_core/services/ingest_status_api.py`
- Open Brain Server: `/home/codeai/fluxibri_core/services/open-brain/mcp/server.py`

