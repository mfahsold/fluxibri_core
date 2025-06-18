---
title: Documentation Structure
summary: Where to find technical vs business information.
updated: 2025-07-23
---

# Documentation Structure

Fluxibri keeps all documentation in this repository. Technical guides, concepts, tests and project notes live under the `docs` folder, including all business planning. The former `private_docs` directory was removed.
Automated tools iterating through the repo should read [AGENTS.md](../AGENTS.md) to understand our test policy and style.
The Nerdtime article drafts are kept in `docs/business/nerdtime`. Contributors
are encouraged to proofread or translate these files. See the index in
[business/nerdtime/README.md](business/nerdtime/README.md) for open tasks.

Unless a file explicitly provides a translation of outreach posts or other marketing material, it **should be written in English**. This keeps navigation and search consistent for all contributors.

All files are mirrored on the **internal doc server** at
`http://127.0.0.1:8090/`. Start it via:

```bash
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```

It provides a single entry point for collaborators and reflects the state of `docs` after each merge. The public documentation site will be prepared later.

The `gen_doc_index` CLI (`go run ./cmd/gen_doc_index`) generates `docs_index.json` with `title`, `summary` **and** `updated` fields from the YAML header of each Markdown file. Pass `--docs` or `--out` to customise the paths and `--workers` to speed up large directories. Run it whenever you add a document so retrieval tools can ingest the latest structure.

Only the most relevant pages appear in the MkDocs sidebar. Archive pages and deep
research notes are reachable through links inside the documentation, for example
from [README](README.md). This keeps navigation focused while still exposing the
full history.

The `mkdocs.yml` configuration enables **navigation.tabs**, **navigation.sections**
and **navigation.indexes** so that main groups show up as tabs and section index
pages link directly from the sidebar. Instant page loads via **navigation.instant**
make flipping between guides feel snappy. For larger sites consider
`navigation.expand` to keep sections open by default or `navigation.prune` to
omit collapsed items from the HTML. The sidebar can also host the table of
contents via `toc.integrate`.

See [Information Management](concepts/Information_Management.md) for research
on keeping docs maintainable and ideas for AI-assisted curation.
