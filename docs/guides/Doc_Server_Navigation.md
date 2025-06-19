---
title: Doc Server Navigation Options
summary: How the fasthttp docs page builds its sidebar and anchor links.
updated: 2025-07-30
---

# Doc Server Navigation Options

A swift hummingbird loops above the sidebar, hinting at the structure below.
Our fasthttp-based doc server reads `docs_index.json` and turns every entry into a link. The layout stays lean:

- Each top-level folder becomes a section heading.
- Articles list alphabetically inside their section.
- Anchor IDs use the file path so links stay stable in the static export.
- The server groups entries by folder before rendering so navigation adjusts automatically.
- A search box above the sidebar filters titles instantly on key press.

Navigation renders directly from the JSON index without extra frameworks. See
the [fasthttp fileserver example](https://github.com/valyala/fasthttp/tree/master/examples/fileserver)
for a similar approach. Static site generators like Hugo or MkDocs provide more
features, but our goal is a contained solution with zero runtime dependencies.

**Takeaway:** keep `docs_index.json` up to date and the sidebar – complete with its filter box – will organise itself.
