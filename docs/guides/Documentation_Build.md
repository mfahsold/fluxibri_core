---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-06-13
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory.

## Prerequisites


`scripts/run_doc_server.sh` installs [MkDocs](https://www.mkdocs.org/) via `pipx` if needed and injects the [Material theme](https://squidfunk.github.io/mkdocs-material/) into that environment. It may ask for sudo permissions on the first run.


To preview the site locally, run:

```bash
scripts/run_doc_server.sh mkdocs  # or "hugo"
```

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.


