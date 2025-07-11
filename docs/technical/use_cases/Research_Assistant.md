---
title: "Use Case: Research Assistant"
summary: Run an offline QA bot on local papers.
updated: 2025-06-21
---

A small research team wants to summarise academic papers without sending data to external services. Fluxibri can index the PDFs and provide a local chat assistant that runs entirely on their own hardware.

## Workflow

1. Convert PDFs to text using `pdftotext` or a similar tool.
2. Import the text files:
   ```bash
   go run ./cmd/import_documents /path/to/papers
   ```
3. Start the stack:
   ```bash
   fluxibri devstack
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
4. Ask questions via `fluxibri workshop` or your own gRPC client.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with processed papers |
| `EMBEDDING_MODEL_NAME` | Hugging Face model used for embeddings |

The energy manager coordinates imports so the cluster uses solar power whenever possible.
This scenario suits the **Academic Research Lead** persona who must keep proprietary data private while experimenting with energy-efficient deployments.
Batching imports when solar power is plentiful helps the team avoid peak energy costs. A cron job can trigger `fluxibri devstack` or a dedicated script so the indexing step coincides with favourable conditions.

## Success Metrics
- Papers processed per day
- Energy share from solar
- Researcher satisfaction surveys

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
