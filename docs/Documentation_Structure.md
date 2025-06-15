---
title: Documentation Structure
summary: Where to find technical vs business information.
updated: 2025-07-04
---

# Documentation Structure

Fluxibri keeps all documentation in this repository. Technical guides, concepts, tests and project notes live under the `docs` folder. Public marketing materials live in `docs/business`, while detailed planning such as legal notes stays under `private_docs/business`.

The helper script `scripts/gen_doc_index.py` generates `docs_index.json` with titles and summaries from all Markdown files. Run it whenever you add a document so retrieval tools can ingest the latest structure.
