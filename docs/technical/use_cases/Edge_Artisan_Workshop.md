---
title: "Use Case: Edge Artisan Workshop"
summary: Generate maintenance reports from local logs with minimal power draw.
updated: 2025-06-21
---

A small repair shop wants to keep machine manuals and service logs searchable without relying on cloud services. Fluxibri runs on an office PC powered by rooftop solar and produces step-by-step maintenance hints.

## Workflow

1. Scan manuals or logbooks to text.
2. Import the files:
   ```bash
   go run ./cmd/import_documents /workshop/logs
   ```
3. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
4. Query the assistant to summarise steps or draft maintenance reports.
5. The energy manager wakes the GPU only when rooftop panels provide surplus power.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with manuals and logs |
| `EMBEDDING_MODEL_NAME` | Embedding model for retrieval |

This scenario suits the **Edge Artisan** persona. A cron job starts imports around midday when solar output peaks so heavy tasks complete on renewable power.

## Success Metrics
- Reports generated per week
- Solar share of processing
- Workshop PC uptime

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
