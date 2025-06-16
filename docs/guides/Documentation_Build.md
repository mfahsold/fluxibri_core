---
title: Documentation Build Guide
summary: How to build the MkDocs site locally.
updated: 2025-06-13
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory. To preview the site locally, run:

```bash
mkdocs serve                      # Python-based preview
# or
hugo server --source docs-hugo     # Go-based preview
```

At the moment the documentation is **only** built locally. Future releases may deploy a static site once the project goes public.


