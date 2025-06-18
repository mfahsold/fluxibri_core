---
title: Documentation Build Guide
summary: How to preview the fasthttp doc server locally.
updated: 2025-07-12
importance: 5
---

# Documentation Build Guide

Fluxibri keeps all documentation under `docs` and the internal server reads those files directly.

Other guides are listed in the [README](README.md) file in this folder.
Before running the build, skim the [Quickstart](Quickstart.md) guide so your environment is ready.
 
## Quick Preview

<<<<<<< HEAD
Start the **internal doc server** for an instant offline view:

```bash
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
=======
## Prerequisites

`scripts/run_doc_server.sh` installs [MkDocs](https://www.mkdocs.org/) via `pipx` if needed and injects the [Material theme](https://squidfunk.github.io/mkdocs-material/) into that environment. It may ask for sudo permissions on the first run.
Even when MkDocs is already installed system-wide, the helper script creates a dedicated pipx environment so the Material theme is always available and the dreaded `Unrecognised theme name: 'material'` error disappears.
For hints on tweaking the sidebar, see [MkDocs Navigation Options](MkDocs_Navigation.md).


To preview the site locally, run:

```bash
scripts/run_doc_server.sh hugo
>>>>>>> 56fcd4a6 (docs: polish hugo palette)
```
The server applies a neon gradient and logo from `docs/assets/css/custom.css`. Edit that file or `docs-hugo/hugo.toml` to tweak the palette, then restart the server.

Open `http://127.0.0.1:8090/` in your browser. The same server will export a static snapshot once the onboarding flow is stable.

<<<<<<< HEAD
The HTML template lives in `docs/internal_docs.html`. Tweak the neon palette or fonts there and restart the server to preview changes.

Set the environment variable `SKIP_DOC_INDEX=1` if the documentation hasn't changed and you want to skip regenerating `docs_index.json`.
=======
```bash
scripts/run_doc_server.sh hugo -a localhost:8001
```

Set the environment variable `SKIP_DOC_INDEX=1` if the documentation hasn't changed and you want to skip regenerating `docs_index.json`. After the first run, the MkDocs environment resides in `~/.local/pipx` so the server can start offline.
>>>>>>> 56fcd4a6 (docs: polish hugo palette)

At the moment the documentation is **only** built locally.

The documentation index is kept up to date by the `scripts/check_docs_index.sh`
pre-commit hook, which ensures `docs_index.json` is newer than every Markdown
file.

