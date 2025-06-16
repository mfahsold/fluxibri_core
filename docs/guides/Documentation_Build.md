---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-06-13
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory.

## Prerequisites


`scripts/run_doc_server.sh` takes care of installing [MkDocs](https://www.mkdocs.org/) and the [Material theme](https://squidfunk.github.io/mkdocs-material/) on first run (may ask for sudo permissions).


To preview the site locally, run:

```bash
scripts/run_doc_server.sh mkdocs  # or "hugo"
```

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.


