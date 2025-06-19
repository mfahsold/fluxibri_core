---
title: "Use Case: Data Science Notebook"
summary: Analyse datasets locally and draft reports with Fluxibri.
updated: 2025-08-30
---

A curious hummingbird darts over rows of CSV files, ready to reveal hidden patterns.
A data scientist wants to explore proprietary datasets without relying on cloud services. Fluxibri can index the exports and provide a local assistant that helps summarise trends or generate starter code.

## Workflow

1. Export tables or logs to text or CSV.
2. Import the files:
   ```bash
   go run ./cmd/import_documents /path/to/dataset
   ```
3. Start the stack:
   ```bash
   bash scripts/fluxi.sh up
   ```
4. Query the assistant via `fluxibri workshop` or your own gRPC client to suggest analysis steps or summarise key findings.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with dataset exports |
| `EMBEDDING_MODEL_NAME` | Embedding model for retrieval |

This scenario fits the **Data Scientist** persona. Heavy imports or model runs can be scheduled during peak solar output to keep energy costs low.

## Success Metrics

- Notebook cells executed with AI assistance per day
- Reduced cloud spend compared to hosted notebooks

For build commands and container setup, see [../guides/Quickstart.md](../guides/Quickstart.md).
