---
title: "OpenWebUI Document Upload & Chat Guide"
summary: "Aktueller Enduser-Guide für Upload, Ingest-Status und dokumentbasierte Chats"
updated: 2026-03-06
---

## OpenWebUI Document Upload & Chat Guide

Dieser Guide beschreibt den aktuellen Enduser-Flow für Dokument-Uploads in OpenWebUI mit automatischer Verarbeitung in Open Brain.

## Quick Start

1. OpenWebUI öffnen: `http://localhost:3000`
2. Datei über Upload-Funktion hochladen
3. Status prüfen: `pending` → `processing` → `ingested`
4. Frage zum Dokument im Chat stellen

## Unterstützte Dateitypen

| Typ | Status |
| --- | --- |
| `.txt` | ✅ |
| `.md` | ✅ |
| `.pdf` | ✅ |
| `.json` | ✅ |

Nicht direkt unterstützt: `.docx`, `.doc` (bitte vorher konvertieren).

## Enduser-Flow im Detail

### 1) Upload

- Datei in OpenWebUI auswählen und hochladen
- Nach erfolgreichem Upload wird eine Datei-ID erzeugt

### 2) Automatische Ingestion

Nach Upload startet im Hintergrund automatisch:

1. Datei lesen
2. Inhalt in Chunks zerlegen
3. Chunks in Open Brain speichern
4. Status kontinuierlich aktualisieren

### 3) Sichtbarer Verarbeitungsstatus

Statuswerte:

- `pending`: wartet auf Verarbeitung
- `processing`: wird verarbeitet
- `ingested`: erfolgreich verarbeitet
- `failed`: Verarbeitung fehlgeschlagen

Zusätzliche Felder:

- `percentage`: Fortschritt in Prozent
- `chunk_count`: Anzahl Chunks
- `error`: Fehlertext bei Fehlern

## Status-API

Für UI oder Debug:

- `GET http://localhost:8090/api/ingest/status`
- `GET http://localhost:8090/api/ingest/status/{filename}`

Beispiel:

```json
{
  "total_files": 5,
  "pending": 0,
  "processed": 5,
  "failed": 0,
  "files": [
    {
      "filename": "example.md",
      "status": "ingested",
      "percentage": 100,
      "chunk_count": 1
    }
  ]
}
```

## Chat mit Dokumentwissen

Sobald der Status `ingested` erreicht ist:

- zurück in den Chat wechseln
- eine konkrete Frage zum Dokument stellen

Beispielprompts:

- "Fasse mein hochgeladenes Dokument in 5 Punkten zusammen."
- "Welche Empfehlungen stehen im Dokument?"
- "Wo wird Energieeffizienz erwähnt?"

## Bekannte Verhaltensweisen

- Bei neuen Usern kann das OpenWebUI-Rechtemodell Uploads blockieren (`401`).
- Verarbeitung läuft asynchron; kurze Verzögerung nach Upload ist normal.
- Alte rekursive Status-Artefakte werden inzwischen gefiltert und nicht mehr ingestiert.

## Troubleshooting (Enduser)

### Upload erfolgreich, aber noch keine Antwort

1. 30–90 Sekunden warten
2. Status-API prüfen
3. Frage erneut stellen

### Status bleibt auf `pending`

1. Administrator soll `ingest-watcher` prüfen
2. Administrator soll `mcp-open-brain` prüfen
3. Administrator soll `ingest-status-api` prüfen

### Status ist `failed`

1. Fehlerfeld aus Status-API prüfen
2. Datei neu hochladen
3. PDF notfalls als TXT exportieren und erneut testen

## Troubleshooting (Admin)

```bash
cd deploy/compose
docker compose --profile open-brain --profile ui ps
curl -s http://localhost:8090/api/ingest/status | jq
docker compose logs --since 10m ingest-watcher mcp-open-brain
```

Modellverfügbarkeit prüfen:

```bash
curl -s http://localhost:4000/v1/models | jq '.data | length'
```

## Glossar

| Begriff | Bedeutung |
| --- | --- |
| Ingestion | Hintergrundverarbeitung nach Upload |
| Chunk | Textabschnitt für Speicherung/Suche |
| Embedding | Vektor-Repräsentation eines Textes |
| RAG | Antwortgenerierung mit externer Wissensbasis |
| Open Brain | Persistente Wissensschicht mit RLS |

