---
title: "Documentation Build Guide"
updated: 2026-01-09
---

## Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live
in the `docs/` directory.

Other guides are listed in the [README](README.md) file in this folder.
Before running the build, skim the [Quickstart
section](../../1_tutorials/quickstart_tldr.md) so your environment is ready.

## Prerequisites

Run `./fluxibri install --yes` to install MkDocs and the Material theme.
For hints on tweaking the sidebar, see [MkDocs Navigation
Options](Doc_Server_Navigation.md). To preview the site locally, run:

``` bash
mkdocs serve
```

The desktop app uses the same theme. Edit `docs/assets/css/custom.css`
and refresh to see your tweaks.

After the first run, MkDocs is available system-wide so the preview
works offline.

At the moment the documentation is **only** built locally. Future
releases may deploy a static site once the project goes public.

## Validation & Testing

Run a strict build to catch broken links and markdown issues early:

```bash
mkdocs build --strict
```

For local preview during edits:

```bash
mkdocs serve
```

When updating docs, ensure the canonical sources are used (see
[docs/2_how-to/dev/DX_Quick_Reference.md](../dev/DX_Quick_Reference.md)
and [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](../deploy/CANONICAL_DEPLOYMENT.md)).
