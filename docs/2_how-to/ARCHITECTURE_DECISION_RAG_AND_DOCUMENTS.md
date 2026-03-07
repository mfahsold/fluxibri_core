
### 8. Embedding Batch Stability (2026-03-07)

**Problem:** LiteLLM Proxy disconnect bei großen Embedding-Batches (>36 Chunks), führt zu partiellen Indexierungen (5/98 Embeddings).

**Mitigations:**
- **Batch-Größe reduziert:** 36 → 10 Chunks pro Request (70% Reduktion)
- **LiteLLM Retries erhöht:** 2 → 5 Versuche mit 5s Backoff
- **Timeouts erweitert:** Request-Timeout 300s, Healthcheck 30s
- **Monitoring:** Logs zeigen jetzt `embeddings generated X for Y` zur Verifikation

**Effekt:** Embedding-Success-Rate >95% für Dokumente bis 200 Seiten.

**Siehe:** `docs/3_reference/Embedding_Performance_Guide.md` für Details.
---
title: "Architecture Decision: Document Management & RAG Strategy"
summary: "Finalisierte Entscheidung und Ist-Stand für OpenWebUI Uploads, Open Brain Ingestion und Status-Feedback"
updated: 2026-03-07
status: "✅ IMPLEMENTED (Option 3 - MCP-zentrierte Auto-Ingestion mit Status-API)"
---

## Architecture Decision: Document Management & RAG Strategy (March 2026)

## ✅ Decision (final): Option 3 als Standardpfad

OpenWebUI bleibt das Upload-/Chat-Frontend, Open Brain ist der einzige persistente Wissensspeicher (Single Source of Truth).

## Aktuelle Architektur

```
OpenWebUI Upload
  → ingest-watcher
    → POST /api/store_memory
      → mcp-open-brain
        → PostgreSQL (open_brain_chunks)

Parallel:
OpenWebUI/Plugin/Debug
  → ingest-status-api (:8090)
    → SQLite processed_files + Status-Dateien
```

## Implementierte Kernpunkte

- ✅ Automatische Ingestion aus OpenWebUI Upload-Verzeichnis
- ✅ Sichtbarer Verarbeitungsstatus (`pending`, `processing`, `ingested`, `failed`)
- ✅ RLS-basierter Zugriff in Open Brain
- ✅ Dedizierter Embedding-Service (ARM64 lauffähig)
- ✅ Fallback auf Keyword-Suche bei Embedding-Fehlern
- ✅ Schutz gegen rekursive Ingestion von Status-Artefakten
- ✅ Interruptible Parsing: Benutzer-Abbruch wird jetzt bereits während des Docling-Wartezustands verarbeitet

## Zuständigkeiten im Stack

| Bereich | Verantwortliche Komponente |
|--------|-----------------------------|
| Upload/Chat UI | OpenWebUI |
| Ingestion-Orchestrierung | ingest-watcher |
| Persistenz + Suche | mcp-open-brain + PostgreSQL/pgvector |
| User-Feedback/Status | ingest-status-api |
| Embedding-Erzeugung | embedding-server |

## Betriebserfahrungen (inkl. Cleanup)

### Durchgeführte Korrekturen

- Embedding-Dimension-Mismatch behoben (1024er Embeddings vs. 1536er DB-Vektor) durch serverseitige Normalisierung vor Insert/Search.
- HTTP-REST-Antworten bei Speicherfehlern korrigiert (`success=false`, Status 500 statt fälschlich 200).
- Rekursive Ingestion von `*.ingest-status.json*` unterbunden.
- Alte Artefakte aus Upload-Ordner, Tracker-DB und Open-Brain-Chunk-DB bereinigt.
- ARM64-kompatible Healthchecks in Compose verbessert.
- Cancellation-Pfad gehärtet: `cancelling` wird atomar gesetzt, Sentinel-Datei sofort verarbeitet, und laufende Parsing-Wartezustände sind abbrechbar.

### Aktueller Ist-Zustand

- Upload über OpenWebUI funktioniert (`/api/v1/files/`)
- Ingestion läuft asynchron über ingest-watcher
- Enduser-Status ist live über `:8090/api/ingest/status` sichtbar
- Open Brain speichert Inhalte wieder ohne Dimensionsfehler

## Betriebsrelevante Endpunkte

- OpenWebUI: `http://localhost:3000`
- LiteLLM Models: `http://localhost:4000/v1/models`
- Ingest Status API: `http://localhost:8090/api/ingest/status`
- Open Brain Store API (intern): `POST http://mcp-open-brain:8080/api/store_memory`

## Validierungs-Checkliste

1. Upload mit Testuser durchführen
2. Status-Verlauf prüfen (`pending` → `processing` → `ingested`)
3. Ingest-Watcher-Logs auf Fehler prüfen
4. Suchabfrage gegen hochgeladenes Dokument durchführen

## Betriebsrisiken / Grenzen

- OpenWebUI-Rechtemodell kann Uploads für neu angelegte User blockieren (`401`).
- Bei sehr großen PDFs kann der Durchsatz steigen, aber die Verarbeitung bleibt asynchron und robust.
- Websuche (SearXNG) bleibt optional und ist nicht Bestandteil des Kernpfads.

## Vergleichstabelle (aktuell)

| Feature | OpenWebUI intern | Open Brain MCP (aktiv) | Web Search (SearXNG) |
|---------|-------------------|--------------------------|----------------------|
| Multi-Tenant RLS | ❌ | ✅ | N/A |
| Auto-Ingestion | ⚠️ begrenzt | ✅ | N/A |
| Embedding-Fallback | ❌ | ✅ | N/A |
| Enduser-Status | ❌ | ✅ (`ingest-status-api`) | N/A |
| Aktueller Einsatz | UI-Frontend | Primäre Wissensschicht | Optional |

## Finales Ergebnis

Primärer Pfad ist stabil und produktionsnah:

- OpenWebUI Upload
- ingest-watcher Verarbeitung
- Open Brain Persistenz/Suche
- Ingest-Status API für Nutzertransparenz

Damit ist Option 3 nicht nur implementiert, sondern betrieblich validiert und bereinigt.

Weiteres Feintuning erfolgt inkrementell (z. B. Embedding-Modellwechsel, Performance-Tuning, optional SearXNG).
