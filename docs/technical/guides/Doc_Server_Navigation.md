---
title: Doc Server Navigation Options
summary: Custom sort order via nav_order.yml and per-doc timestamps.
updated: 2026-06-01
---

# Doc Server Navigation Options

a hummingbird hum introduces a navigation tree. The sidebar shows all documents sorted by section and importance.
Our Fiber-based doc server reads `docs_index.json` and turns every entry into
a link. Each link opens the document on its own page:

- Each top-level folder becomes a section heading.
- Sections follow the order defined in `nav_order.yml` and collapse via `<details>`.
- Articles sort by the `importance` field first, then by the `updated` date so high priority docs float to the top.
- Subfolders create nested subsections so guides, use cases and concepts stay organised.
- The URLs use a slug derived from the file path so links stay stable in the static export.

Navigation renders directly from the JSON index without extra frameworks. See
the Fiber docs for similar static hosting examples. Static site generators like Hugo or MkDocs provide more
features, but our goal is a contained solution with zero runtime dependencies.

The latest release adds the gradient hummingbird logo in the header and
yellow link highlights. A breadcrumb below the header shows the current
document path. The doc server now mirrors the final design
described in [Fluxibri Design Strategy](../business/marketing/Flux_Design_Strategy.md).

## Quick Search

Fluttering wings call for instant discovery. The doc server now ships a
`/search` endpoint that scans a lightweight `search_index.json`. Each
entry contains a slug, the document title and plain text. A tiny script in the
HTML template queries this endpoint as you type and lists matching links
below the navigation sidebar. Results show the document title for clarity.

Example:

```bash
curl "http://localhost:${DOC_PORT:-8090}/search?q=flux"
```

Returns JSON objects like `{"slug":"technical-guides-doc_server_navigation","title":"Doc Server Navigation Options","text":"..."}`.

**Takeaway:** keep both `docs_index.json` and `search_index.json` fresh. Generate them locally before launching the server. Only `search_index.json` is versioned, so avoid committing updates unless the published index changes.

**Takeaway:** keep `docs_index.json` up to date and the sidebar will organise
itself.
