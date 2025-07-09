---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-07-12
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory.

Other guides are listed in the [README](README.md) file in this folder. Before running the build, skim the [Quickstart section](../README.md#quickstart) so your environment is ready.

## Prerequisites


`scripts/run_doc_server.sh` installs [MkDocs](https://www.mkdocs.org/) via `apt` when missing and ensures the [Material theme](https://squidfunk.github.io/mkdocs-material/) is present. It may ask for sudo permissions on the first run.
For hints on tweaking the sidebar, see [MkDocs Navigation Options](Doc_Server_Navigation.md).


To preview the site locally, run:

```bash
scripts/run_doc_server.sh hugo
```
The server applies a neon gradient and logo from `docs/assets/css/custom.css`. Edit that file or `fluxdocs/hugo.toml` to tweak the palette, then restart the server.

If port `8000` is already taken, specify an alternative address:

```bash
scripts/run_doc_server.sh hugo -a localhost:8001
```

After the first run, MkDocs is available system-wide so the server can start offline.

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.
