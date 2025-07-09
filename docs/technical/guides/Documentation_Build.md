---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-07-12
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory.

Other guides are listed in the [README](README.md) file in this folder. Before running the build, skim the [Quickstart section](../README.md#quickstart) so your environment is ready.

## Prerequisites

`scripts/run_doc_server.sh` installs [MkDocs](https://www.mkdocs.org/) via `pipx` if needed and injects the [Material theme](https://squidfunk.github.io/mkdocs-material/) into that environment. It may ask for sudo permissions on the first run.
Even when MkDocs is already installed system-wide, the helper script creates a dedicated pipx environment so the Material theme is always available and the dreaded `Unrecognised theme name: 'material'` error disappears. MkDocs itself is a Python application—`pipx` isolates that requirement from the Go toolchain. For hints on tweaking the sidebar, see [MkDocs Navigation Options](Doc_Server_Navigation.md).

To preview the site locally, run:

```bash
scripts/run_doc_server.sh hugo
```
The server applies a neon gradient and logo from `docs/assets/css/custom.css`. Edit that file or `fluxdocs/hugo.toml` to tweak the palette, then restart the server.

If port `8000` is already taken, specify an alternative address:

```bash
scripts/run_doc_server.sh hugo -a localhost:8001
```

After the first run, the MkDocs environment resides in `~/.local/pipx` so the server can start offline.

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.
