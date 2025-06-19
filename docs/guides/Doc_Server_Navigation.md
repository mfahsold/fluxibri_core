---
title: Doc Server Navigation Options
summary: Custom sort order via nav_order.yml and per-doc timestamps.
updated: 2025-11-24
---

# Doc Server Navigation Options

A sleek hummingbird logo crowns the sidebar, hinting at the structure below.
Our fasthttp-based doc server reads `docs_index.json` and turns every entry into
a link. Each link opens the document on its own page:

- Each top-level folder becomes a section heading.
 - Sections follow the order defined in `nav_order.yml` and collapse via `<details>`.
 - Articles sort by the `importance` field first, then by the `updated` date so high priority docs float to the top.
- The URLs use a slug derived from the file path so links stay stable in the static export.

Navigation renders directly from the JSON index without extra frameworks. See
the [fasthttp fileserver example](https://github.com/valyala/fasthttp/tree/master/examples/fileserver)
for a similar approach. Static site generators like Hugo or MkDocs provide more
features, but our goal is a contained solution with zero runtime dependencies.

**Takeaway:** keep `docs_index.json` up to date and the sidebar will organise
itself.
