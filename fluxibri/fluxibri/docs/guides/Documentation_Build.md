---
title: Publishing the Documentation
summary: How to build and deploy the MkDocs site to GitHub Pages.
updated: 2025-07-11
---

# Documentation Build Guide

Fluxibri's documentation uses **MkDocs Material**. The source files live in the `docs/` directory. To preview the site locally, run:

```bash
poetry run mkdocs serve
```

The site is published via **GitHub Pages**. Pushes to `main` do not automatically trigger a deploy. Instead, generate the static site and update the `gh-pages` branch using:

```bash
poetry run mkdocs gh-deploy --clean --force
```

This command builds the site and pushes the resulting HTML to the remote `gh-pages` branch. GitHub Pages then serves the content at [https://mfahsold.github.io/llm_local/](https://mfahsold.github.io/llm_local/).

