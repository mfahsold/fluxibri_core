---
title: "Use Case: Sensitive Data Hub"
summary: Summarise patient or financial records offline under strict privacy rules.
updated: 2025-06-21
---

A hospital or finance department needs to analyse confidential records without sending data to external services. Fluxibri can index the documents and run models on local hardware so that sensitive information never leaves the premises.

## Workflow

1. Convert patient or transaction files to text using OCR or batch export tools.
2. Import the text files:
   ```bash
   go run ./cmd/import_documents /secure/documents
   ```
3. Start the stack and fetch models:
   ```bash
   fluxibri devstack --auto-download
   ```
`scripts/fluxi.sh` remains available as a compatibility wrapper, but `fluxibri` is the recommended command.
5. The energy manager switches to eco mode during low demand to reduce costs.
4. Query the assistant via `fluxibri workshop` or a custom gRPC client to summarise documents or extract key information.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Folder with encrypted or restricted documents |
| `EMBEDDING_MODEL_NAME` | Embedding model for retrieval |

## Success Metrics
- Documents processed per month
- Compliance issues detected
- Energy cost savings from eco mode

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
