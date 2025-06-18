---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-07-12
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory.

Other guides are listed in the [README](README.md) file in this folder.
Before running the build, skim the [Quickstart](Quickstart.md) guide so your environment is ready.

## Prerequisites


`scripts/run_doc_server.sh` installs [MkDocs](https://www.mkdocs.org/) via `pipx` if needed and injects the [Material theme](https://squidfunk.github.io/mkdocs-material/) into that environment. It may ask for sudo permissions on the first run.
Even when MkDocs is already installed system-wide, the helper script creates a dedicated pipx environment so the Material theme is always available and the dreaded `Unrecognised theme name: 'material'` error disappears.
For hints on tweaking the sidebar, see [MkDocs Navigation Options](MkDocs_Navigation.md).


To preview the site locally, run:

```bash
scripts/run_doc_server.sh mkdocs  # or "hugo"
```
The **Hugo** mode reads its settings from `docs-hugo/hugo.toml`. A custom
stylesheet under `docs/assets/css/custom.css` adds the Fluxibri
colour scheme and logo. Restart the server after editing these files so the
changes become visible.

If port `8000` is already taken, specify an alternative address:

```bash
scripts/run_doc_server.sh mkdocs -a localhost:8001
```

Set the environment variable `SKIP_DOC_INDEX=1` if the documentation hasn't
changed and you want to skip regenerating `docs_index.json`. After the first
run, the MkDocs environment resides in `~/.local/pipx` so the server can start
offline.

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.


