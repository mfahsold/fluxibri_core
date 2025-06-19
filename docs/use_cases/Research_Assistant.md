---
title: "Use Case: Research Assistant"
summary: Run an offline QA bot on local papers.
updated: 2025-07-18
---

A bright hummingbird zips between stacks of papers, eager to share newly found insights.
A small research team wants to summarise academic papers without sending data to external services. Fluxibri can index the PDFs and provide a local chat assistant that runs entirely on their own hardware.

## Workflow

1. Convert PDFs to text using `pdftotext` or a similar tool.
2. Import the text files:
   ```bash
   go run ./cmd/import_documents /path/to/papers
   ```
3. Start the stack:
   ```bash
   bash scripts/fluxi.sh up
   ```
4. Ask questions via `fluxibri workshop` or your own gRPC client.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Directory with processed papers |
| `EMBEDDING_MODEL_NAME` | Hugging Face model used for embeddings |

This scenario suits the **Academic Research Lead** persona who must keep proprietary data private while experimenting with energy-efficient deployments.
Batching imports when solar power is plentiful helps the team avoid peak energy costs. A cron job can trigger `fluxi.sh up` or a dedicated script so the indexing step coincides with favourable conditions.

## Success Metrics

- Papers summarised per week
- Amount of data kept completely offline

For build commands and container setup, see [../guides/Quickstart.md](../guides/Quickstart.md).
