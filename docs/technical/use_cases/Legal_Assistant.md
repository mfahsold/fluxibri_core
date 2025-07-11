---
title: "Use Case: Legal Assistant"
summary: Summarise case files locally and draft responses offline.
updated: 2025-06-21
---

A small law firm needs a secure way to search and summarise confidential case files.
Fluxibri indexes the documents and runs the models on their own hardware so no data
leaves the office.
A young lawyer with a rooftop PV system schedules heavy imports for midday so the process runs on solar power. Fluxibri keeps the documents on-premise and cron hooks trigger summarisation jobs when the sun is high.
The energy manager wakes the GPU worker at noon to speed up long summaries while keeping energy costs low.

## Workflow

1. Convert PDFs or scans to text, e.g. using `tesseract`.
2. Import the text files:
   ```bash
   go run ./cmd/import_documents /path/to/cases
   ```
3. Start the stack and fetch models:
   ```bash
   fluxibri devstack --auto-download
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
4. Query the assistant via `fluxibri workshop` or a custom gRPC client to generate drafts.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with case files |
| `EMBEDDING_MODEL_NAME` | Embedding model used for retrieval |

This scenario targets the **Legal Tech Entrepreneur** persona who monetises local AI services for legal clients.
For low-carbon operations, schedule heavy summarisation jobs during the daytime when your office solar setup produces surplus power. An internal Slack command can trigger the cron job so staff members run document imports at convenient times.

## Success Metrics
- Case files summarised per week
- Time saved per paralegal
- Portion of jobs run on solar power

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
