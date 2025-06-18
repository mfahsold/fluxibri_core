---
title: Internal Doc Server
summary: Serve all docs in a single page via fasthttp.
updated: 2025-09-02
---

# Internal Doc Server

A hummingbird whirs across a subtle gradient, guiding you straight into the full knowledge base.

This guide explains the experimental server that bundles every Markdown file into a single page. It uses **fasthttp** for low-latency delivery and stays isolated from the rest of Fluxibri.

## Running the server

Generate `docs_index.json` first:

```bash
go run ./cmd/gen_doc_index
```

Then start the server:

```bash
go run ./cmd/internal_doc_server
```

Browse to `http://127.0.0.1:8090/` to see all documents in one scrollable view.

## Customizing the page

The HTML template lives in `docs/internal_docs.html`. A tiny bird now flits across the screen to greet new collaborators. The latest version includes the Fluxibri logo and uses Google fonts to add a neon‑retro flair. Feel free to adjust the gradient background or swap in other fonts. The server uses [blackfriday](https://github.com/russross/blackfriday) to render Markdown.

## Navigation

`internal_doc_server` now generates a simple navigation bar. It reads `docs_index.json` and turns each entry into a link that jumps to the matching article. The list appears below the heading and updates automatically when the index is rebuilt.

**Takeaway:** `internal_doc_server` demonstrates a lean docs site powered by fasthttp. Hack on the template or the generated navigation to experiment without affecting other services.
