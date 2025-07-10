---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-07-12
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory.

Other guides are listed in the [README](README.md) file in this folder. Before running the build, skim the [Quickstart section](../../README.md#quickstart) so your environment is ready.

## Prerequisites


Run `./fluxibri install --yes` to install MkDocs and the Material theme. The legacy helper `scripts/run_doc_server.sh` performs the same steps when you cannot build the CLI yet.
For hints on tweaking the sidebar, see [MkDocs Navigation Options](Doc_Server_Navigation.md).


To preview the site locally, run:

```bash
go run ./cmd/internal_doc_server -template docs/internal_docs.html &
# legacy: scripts/run_doc_server.sh mkdocs
```
The server applies a neon gradient and logo from `docs/assets/css/custom.css`. Edit that file and restart the server to tweak the palette.

If port `8000` is already taken, specify an alternative address:

```bash
go run ./cmd/internal_doc_server -a localhost:8001
```

After the first run, MkDocs is available system-wide so the server can start offline.

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.
