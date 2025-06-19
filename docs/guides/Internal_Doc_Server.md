---
title: Internal Doc Server
summary: Serve each doc on its own page via fasthttp.
updated: 2025-09-05
---

# Internal Doc Server

An elegant hummingbird logo rests on a subtle gradient, guiding you straight into the full knowledge base.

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

The HTML template lives in `docs/internal_docs.html`. A minimal logo and title greet new collaborators at the top. The page now loads **Space Grotesk** for headings and **Inter** for body text, mirroring our design strategy. Feel free to adjust the gradient background or switch fonts. The server uses [blackfriday](https://github.com/russross/blackfriday) to render Markdown.

### Color Palette

The theme follows the Fluxibri brand colors defined in the
[Design Strategy](../business/Flux_Design_Strategy.md#colour-palette). Edit the
variables inside `internal_docs.html` to try alternative shades. The same palette
will style the future static snapshot on `fluxibri.com`.

### Link styling

Links inside each document now share the accent palette so the dark browser
default is gone. Adjust `section a` in `internal_docs.html` to experiment with
hover colors.

### Layout tweaks

Update the navigation list or section styling directly in the template. A subtle
border and a semi-transparent background separate the menu from the main
content. Each list item now has a highlighted left edge that glows on hover, and
section titles include a thin divider for visual grouping. A small script marks
the current page so visitors never lose their spot. Adjust the CSS variables to
experiment with brighter accents or darker divisions. These tweaks help the
internal server match the vibrant design shown in the moodboard without adding
heavy assets.

## Navigation

`internal_doc_server` now groups links by folder and sorts them by importance. The server reads `docs_index.json`, renders each Markdown file to HTML and builds a nested navigation tree. Each top-level directory becomes a section heading following `nav_order.yml`. Documents are ordered by their `updated` date so recent guides appear first. The list updates automatically whenever the index is regenerated.

A static export of this server will later host the public documentation, so improvements here carry over.

**Takeaway:** `internal_doc_server` demonstrates a lean docs site powered by fasthttp. Hack on the template or the generated navigation to experiment without affecting other services.

### References

- The [Divio documentation system](https://documentation.divio.com/) explains how tutorials, how-to guides, technical reference and explanations serve different purposes. «f53008†L1-L19»
- [WCAG 2.1 use of color](https://www.w3.org/TR/WCAG21/#use-of-color) notes that "Color is not used as the only visual means of conveying information". «ce2e87†L1-L19»
- [WCAG 2.1 non-text contrast](https://www.w3.org/TR/WCAG21/#non-text-contrast) requires a contrast ratio of at least 3:1 for large text. «a0e471†L1-L15»
