---
title: Use Case: Solo Document Archive
summary: Sort scanned paperwork locally and extract key tasks with Fluxibri.
updated: 2025-06-14
---

# Use Case: Solo Document Archive

A freelancer wants all paper documents in digital form while keeping data private. Fluxibri can ingest the scanned text files and make them searchable.

## Workflow

1. Scan letters, invoices and receipts. Run OCR so each page becomes a `.txt` file (e.g. using `tesseract`).
2. Import the files into the context folder:
   ```bash
   python scripts/import_documents.py /path/to/scan_output
   ```
   This copies every `.txt` into `context_builder/documents` (or the folder defined by `CTX_DOC_DIR`).
   Adjust `CTX_DOC_DIR` in your `.env` if you want the documents stored elsewhere, e.g. on a
   mounted NAS share or synced directory.
3. Optional: create `docs_index.json` for external tools.
   ```bash
   go run ./cmd/gen_doc_index
   ```
4. Start Fluxibri. If `CTX_STORE=memvid` and no index exists, the Go stub scans `CTX_DOC_DIR` and writes each segment to `memvid.mp4`.
5. Retrieve summaries or to‑dos by prompting the LLM via `fluxibri workshop` or your gRPC client.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Folder with documents to ingest |
| `MEMVID_PATH` | Location of the MP4 index (default `${CTX_DOC_DIR}/memvid.mp4`) |
| `MEMVID_RS_BIN` | Optional path to the `memvid-rs` binary for faster searches |

Fluxibri itself does not auto-sort or summarize the files. Use a custom prompt after indexing to group documents and extract important information.
