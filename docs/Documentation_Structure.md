---
title: Documentation Structure
summary: Where to find technical vs business information.
updated: 2025-07-04
---

# Documentation Structure

Fluxibri keeps all documentation in this repository. Technical guides, concepts, tests and project notes live under the `docs` folder. Public marketing materials live in `docs/business`, while detailed planning such as legal notes stays under `private_docs/business`.

The `gen_doc_index` CLI (`go run ./cmd/gen_doc_index`) generates `docs_index.json` with `title`, `summary` **and** `updated` fields from the YAML header of each Markdown file. Pass `--docs` or `--out` to customise the paths and `--workers` to speed up large directories. Run it whenever you add a document so retrieval tools can ingest the latest structure.

Only the most relevant pages appear in the MkDocs sidebar. Archive pages and deep
research notes are reachable through links inside the documentation, for example
from [README](README.md). This keeps navigation focused while still exposing the
full history.
