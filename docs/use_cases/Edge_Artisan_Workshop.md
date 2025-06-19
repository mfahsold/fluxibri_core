---
title: "Use Case: Edge Artisan Workshop"
summary: Generate maintenance reports from local logs with minimal power draw.
updated: 2025-08-30
---

A hummingbird flits past rows of tools, guiding repairs with a whisper.
A small repair shop wants to keep machine manuals and service logs searchable without relying on cloud services. Fluxibri runs on an office PC powered by rooftop solar and produces step-by-step maintenance hints.

## Workflow

1. Scan manuals or logbooks to text.
2. Import the files:
   ```bash
   go run ./cmd/import_documents /workshop/logs
   ```
3. Start the stack:
   ```bash
   bash scripts/fluxi.sh up
   ```
4. Query the assistant to summarise steps or draft maintenance reports.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with manuals and logs |
| `EMBEDDING_MODEL_NAME` | Embedding model for retrieval |

This scenario suits the **Edge Artisan** persona. A cron job starts imports around midday when solar output peaks so heavy tasks complete on renewable power.

## Success Metrics

- Maintenance jobs completed with AI help
- Hours of downtime avoided

For build commands and container setup, see [../guides/Quickstart.md](../guides/Quickstart.md).
