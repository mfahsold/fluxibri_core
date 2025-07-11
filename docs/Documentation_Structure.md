---
title: Documentation Structure
summary: Where to find technical vs business information.
updated: 2025-09-01
---

# Documentation Structure

Fluxibri keeps all documentation in this repository. Technical guides, concepts, tests and project notes live under the `docs` folder, including all business planning. The former `private_docs` directory was removed.
Automated tools iterating through the repo should read [AGENTS.md](../AGENTS.md) to understand our expanded test policy and style guidelines.
The Nerdtime article drafts are kept in `docs/business/nerdtime`. Contributors
are encouraged to proofread or translate these files. See the index in
[business/nerdtime/README.md](business/nerdtime/README.md) for open tasks.

Unless a file explicitly provides a translation of outreach posts or other marketing material, it **should be written in English**. This keeps navigation and search consistent for all contributors.

All files are mirrored on the **internal doc server** at
`http://127.0.0.1:8090/` (the port may differ when 8090 is used). Start it via:

```bash
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```
If `go.work` references modules you haven't fetched yet, run the server with
`GOWORK=off`.

The shell helper `scripts/run_internal_doc_server.sh` offers the same behaviour
and auto-reloads when you pass `--watch`. It stays around for backward
compatibility.


It provides a single entry point for collaborators and reflects the state of `docs` after each merge. No public outreach beside of encapsulated nerdtime articles are planned at the moment.

## Document index {#document-index}

The `gen_doc_index` CLI (`go run ./cmd/gen_doc_index`) generates `docs_index.json` with `title`, `summary` **and** `updated` fields from the YAML header of each Markdown file. Pass `--docs` or `--out` to customise the paths and `--workers` to speed up large directories. Run it whenever you add a document so retrieval tools can ingest the latest structure. `docs_index.json` is ignored by Git, so regenerate it locally when docs change.

A lightweight `search_index.json` is generated alongside `docs_index.json` so the documentation server can start instantly. Rebuild the search index locally when you run the server; it stays untracked and should not appear in commits.

Navigation derives directly from `docs_index.json`. The doc server now consults
`nav_order.yml` to sort sections by priority and orders documents by their
`updated` date. The ordering file is ignored by Git, so tweak it locally to
customise the layout. See
[Doc Server Navigation Options](technical/guides/Doc_Server_Navigation.md) for details on
customising the list or hiding drafts.

The sidebar used to show front‑matter previews when you hovered over a link,
powered by a small Go WebAssembly helper. The extra build step often caused
trouble on systems without the WASM toolchain, so the preview was removed. The
menu now simply highlights the active link. Breadcrumb links still point to
folder README files so you can hop up a level quickly.
The hummingbird logo above the sidebar links back to the first document when you need to reset the view.

See [Information Management](technical/concepts/Information_Management.md) for research
on keeping docs maintainable and ideas for AI-assisted curation.
## Folder layout

Below is an overview of the main directories so you can navigate the repository without running the doc server:

- `onboarding/` – PDF and Markdown guides for new contributors.
- `technical/` – concepts, step-by-step guides and test notes.
  - `technical/guides/` – practical how‑tos and setup instructions (symlinked as `guides/`).
  - `technical/concepts/` – design discussions and research notes (symlinked as `concepts/`).
  - `technical/benchmarks/` – performance measurements.
  - `technical/tests/` – documentation about the Go test suite.
  - `technical/use_cases/` – personas and example deployments.
- `business/` – financial planning, marketing materials and cooperative paperwork.
- `general/` – project status updates and archived documents.
- `assets/` – images and CSS used by the doc server.

The symlinks at the top of `docs` mirror these folders so external tools and the doc server can keep a flat navigation structure. You can browse either path; the content is the same.

## Static Export

*Wings beat softly as we freeze each page in flight.*

Run `go run ./cmd/export_docs` to create a standalone snapshot under `site/`. The command reuses the internal doc server template, writes every Markdown file as `<slug>.html` and copies `docs/assets` to `site/assets`.

**Takeaway:** generate static HTML when you need to share docs without running the server.
