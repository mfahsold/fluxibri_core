---
title: Internal Doc Server
summary: Serve each doc on its own page via fasthttp.
updated: 2025-09-05
---

# Internal Doc Server

A hummingbird whirs across a subtle gradient, guiding you straight into the full knowledge base.

This guide explains the experimental server that now serves each Markdown file separately. It still relies on **fasthttp** for low-latency delivery and stays isolated from the rest of Fluxibri.

## Design Goals

The server aims for a retro yet clear appearance inspired by
[Caddy](https://github.com/caddyserver/caddy) and
[Hugo](https://github.com/gohugoio/hugo). Content loads instantly because
`docs_index.json` is baked into memory. A sidebar lists all entries so contributors can jump between pages. A static export will mirror this layout on `fluxibri.com`.

## Running the server

Generate `docs_index.json` first:

```bash
go run ./cmd/gen_doc_index
```

Then start the server:

```bash
go run ./cmd/internal_doc_server
```

Browse to `http://127.0.0.1:8090/` to see the navigation bar and open any document.

### Configuration

Flutter over to a custom port or template when needed. Pass flags or set
environment variables to tweak the defaults:

- `-port` or `DOC_PORT` sets the listening port (default `8090`).
- `-index` chooses a different `docs_index.json` path.
- `-template` loads an alternate HTML file.

You can also run `scripts/run_doc_server.sh` which regenerates the index and
forwards any arguments to the server binary.

## Customizing the page

The HTML template lives in `docs/internal_docs.html`. A tiny bird now flits across the screen to greet new collaborators. The latest version includes the Fluxibri logo and uses Google fonts to add a neon‑retro flair. Feel free to adjust the gradient background or swap in other fonts. The server uses [blackfriday](https://github.com/russross/blackfriday) to render Markdown.

### Color Palette

The theme follows the Fluxibri brand colors:

- **Energy Yellow:** `#FFD447` – highlight and hover color
- **Retro Teal:** `#1BA7A6` – link accent
- **Midnight Slate:** `#242834` – dark background tone
- **Off‑White:** `#F5F5F1` – default text color

Edit these values directly in `internal_docs.html` to experiment with other shades. The same palette will style the future static snapshot on `fluxibri.com`.

## Navigation

`internal_doc_server` now groups links by folder and sorts them by importance. The server reads `docs_index.json`, renders each Markdown file to HTML and builds a nested navigation tree. Each top-level directory becomes a section heading following `nav_order.yml`. Documents are ordered by their `updated` date so recent guides appear first. The list updates automatically whenever the index is regenerated.

A static export of this server will later host the public documentation, so improvements here carry over.

**Takeaway:** `internal_doc_server` demonstrates a lean docs site powered by fasthttp. Hack on the template or the generated navigation to experiment without affecting other services.
