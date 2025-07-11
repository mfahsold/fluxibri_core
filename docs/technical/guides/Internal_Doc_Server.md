---
title: Internal Doc Server
summary: Serve each doc on its own page via Fiber and Bleve.
updated: 2026-03-15
---

# Internal Doc Server

This lightweight server presents each Markdown file on its own page for quick reference.

This guide explains the experimental server that now serves each Markdown file separately. It now relies on **Fiber** for routing and **Bleve** for local search while staying isolated from the rest of Fluxibri.

## Design Goals

The server aims for a retro yet clear appearance inspired by
[Caddy](https://github.com/caddyserver/caddy) and
[Hugo](https://github.com/gohugoio/hugo). Content loads instantly because
`docs_index.json` is baked into memory. A sidebar lists all entries so contributors can jump between pages. A static export will mirror this layout on `fluxibri.com`.

## Running the server

Start the server with:

```bash
./fluxibri install --yes   # once per machine
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```
`fluxibri install` keeps sudo active so the subsequent steps run without another prompt.
`scripts/run_internal_doc_server.sh` offers the same behaviour and remains for
backward compatibility. The helper previously rebuilt `docs_index.json` on each
run. Index generation is now a separate step using `go run ./cmd/gen_doc_index`
when documentation changes.

Pass `--watch` to rebuild on every file change. A tiny Go helper uses
`fsnotify` to restart the server whenever a Markdown file is updated so new
pages appear immediately. If the helper is missing, the script falls back to
`inotifywait`.
On most Linux distributions `inotifywait` is provided by the `inotify-tools` package. The helper warns if neither the Go watcher nor `inotifywait` is available.

Browse to `http://127.0.0.1:8090/` (or whatever port the binary prints) to see the navigation bar and open any document.

### Configuration

Flutter over to a custom port or template when needed. Pass flags or set
environment variables to tweak the defaults:

- `-port` or `DOC_PORT` sets the listening port (default `8090`). If that port is busy the server picks a free one automatically and logs the new address.
- `-index` chooses a different `docs_index.json` path.
- `-template` loads an alternate HTML file.

You can also run `scripts/run_doc_server.sh` which regenerates the index and
forwards any arguments to the server binary. The Bash helper is kept so you can
start the docs without compiling Go first.

## Customizing the page

The HTML template lives in `docs/internal_docs.html`. A minimal logo and title greet new collaborators at the top and now link back to the server root. The page loads **Space Grotesk** for headings and **Inter** for body text, mirroring our design strategy. Feel free to adjust the gradient background or switch fonts. The server uses [blackfriday](https://github.com/russross/blackfriday) to render Markdown. Case conversions rely on `golang.org/x/text/cases` so breadcrumbs handle Unicode correctly.

### Color Palette

The theme follows the Fluxibri brand colors defined in the
[Design Strategy](../../business/marketing/Flux_Design_Strategy.md#colour-palette). Edit the
variables inside `internal_docs.html` to try alternative shades. The same palette
will style the future static snapshot on `fluxibri.com`.

### Link styling

Links inside each document now share the accent palette so the dark browser
default is gone. Adjust `section a` in `internal_docs.html` to experiment with
hover colors.
### Code blocks

A hummingbird pauses on a dark branch—so do our code snippets. The template now colors `pre` and `code` with a subtle neon background defined by `--code-bg`. Adjust that variable to taste.


### Layout tweaks

Update the navigation list or section styling directly in the template. The page
now uses a two-column layout: the sidebar on the left lists all documents while
the active article stays visible on the right. Each section can collapse via the
native `<details>` element so the menu scales to larger collections. A small
script highlights the current page. Tweak the CSS variables to brighten the
accent colours or dim the background without adding heavy assets.

Each page now displays a small breadcrumb derived from the document path. It
appears just above the article so contributors always know where they are.
The hummingbird logo in the header now links back to the first document so a quick hop takes you home.

### Metadata preview

Earlier versions compiled a tiny WebAssembly helper to show document summaries on hover. The extra build step often failed on systems without the Go WASM toolchain. To keep the docs snappy, the preview feature has been removed. The template simply highlights the active link.

## Navigation

`internal_doc_server` groups links by folder and orders them by `importance`
(highest first) before falling back to the `updated` date. Sections follow the
order defined in `nav_order.yml` and each is wrapped in a collapsible
`<details>` block. The list updates automatically whenever the index is
regenerated.

A static export of this server will later host the public documentation, so improvements here carry over.

**Takeaway:** `internal_doc_server` demonstrates a lean docs site powered by Fiber with Bleve search. Hack on the template or the generated navigation to experiment without affecting other services.

### References

- The [Divio documentation system](https://documentation.divio.com/) explains how tutorials, how-to guides, technical reference and explanations serve different purposes. «f53008†L1-L19»
- [WCAG 2.1 use of color](https://www.w3.org/TR/WCAG21/#use-of-color) notes that "Color is not used as the only visual means of conveying information". «ce2e87†L1-L19»
- [WCAG 2.1 non-text contrast](https://www.w3.org/TR/WCAG21/#non-text-contrast) requires a contrast ratio of at least 3:1 for large text. «a0e471†L1-L15»
