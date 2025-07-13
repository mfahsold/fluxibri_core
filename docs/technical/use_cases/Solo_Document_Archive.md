---
title: "Use Case: Solo Document Archive"
summary: Sort scanned paperwork locally and extract key tasks with Fluxibri.
updated: 2025-06-21
---

# Use Case: Solo Document Archive

A freelancer wants all paper documents in digital form while keeping data private. Fluxibri can ingest the scanned text files and make them searchable.

## Workflow

1. Scan letters, invoices and receipts. Run OCR so each page becomes a `.txt` file (e.g. using `tesseract`).
2. Import the files into the context folder:
   ```bash
   go run ./cmd/import_documents /path/to/scan_output
   ```
   This copies every `.txt` into `context_builder/documents` (or the folder defined by `CTX_DOC_DIR`).
   Adjust `CTX_DOC_DIR` in your `.env` if you want the documents stored elsewhere, e.g. on a
   mounted NAS share or synced directory.
3. Optional: create `docs_index.json` for external tools.
   ```bash
   GOWORK=off go run ./cmd/gen_doc_index
   ```
   Use `GOWORK=off` when the workspace modules are unavailable. The generated file stays local and is not committed to Git.
4. Start Fluxibri. If `CTX_STORE=memvid` and no index exists, the Go stub scans `CTX_DOC_DIR` and writes each segment to `memvid.mp4`. With the default `CTX_STORE=redissearch` you must provide a running RediSearch instance and its `redisearch.so` module so retrieval works. Run `scripts/setup_redisearch.sh` to fetch the module; it requests `sudo` when possible and otherwise falls back to Docker.
5. Retrieve summaries or to‑dos by prompting the LLM via `fluxibri workshop` or your gRPC client.
6. The energy manager runs indexing when your balcony PV reports a surplus.

## Key Variables

| Variable | Purpose |
| --- | --- |
| `CTX_DOC_DIR` | Folder with documents to ingest |
| `MEMVID_PATH` | Location of the MP4 index (default `${CTX_DOC_DIR}/memvid.mp4`) |
| `MEMVID_RS_BIN` | Optional path to the `memvid-rs` binary for faster searches |

Fluxibri itself does not auto-sort or summarize the files. Use a custom prompt after indexing to group documents and extract important information.

Even a small document archive can benefit from energy-aware scheduling. Indexing many scans may run while your solar panels produce surplus power. Trigger the import script via cron or a simple chat command when renewable energy is available and keep heavy tasks off the grid.

## Success Metrics
- Pages indexed per run
- Manual search time saved
- Share of indexing on solar power

For build commands and container setup, see the [Quickstart section](../../README.md#quickstart).
