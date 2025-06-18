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

Browse to `http://localhost:8090` to see all documents in one scrollable view.

## Customizing the page

The HTML template lives in `docs/internal_docs.html`. A tiny bird now flits across the screen to greet new collaborators. Tweak this animation or the subtle gradient background as you like. The server uses [blackfriday](https://github.com/russross/blackfriday) to render Markdown.

**Takeaway:** `internal_doc_server` demonstrates a lean docs site powered by fasthttp. Hack on the template to experiment without affecting other services.
