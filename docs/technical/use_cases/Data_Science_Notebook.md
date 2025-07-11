---
title: "Use Case: Data Science Notebook"
summary: Analyse datasets locally and draft reports with Fluxibri.
updated: 2025-06-21
---

A data scientist wants to explore proprietary datasets without relying on cloud services. Fluxibri can index the exported data and provide a local assistant that helps summarise trends or generate starter code.

## Workflow

1. Export tables or logs to text or CSV.
2. Import the files:
   ```bash
   go run ./cmd/import_documents /path/to/dataset
   ```
3. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
4. Query the assistant via `fluxibri workshop` or your own gRPC client to suggest analysis steps or summarise key findings.
5. The energy manager enables GPU mode only when solar panels provide enough power.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with dataset exports |
| `EMBEDDING_MODEL_NAME` | Embedding model for retrieval |

This scenario fits the **Data Scientist** persona. Heavy imports or model runs can be scheduled during peak solar output to keep energy costs low.

## Success Metrics
- Queries per analysis session
- GPU utilisation during sunshine
- Feedback from data team

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
