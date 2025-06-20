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

Start the **internal doc server** for an instant offline view:

```bash
go run ./cmd/gen_doc_index
go run ./cmd/internal_doc_server
```

Open `http://127.0.0.1:8090/` in your browser. The same server will export a static snapshot once the onboarding flow is stable.

The HTML template lives in `docs/internal_docs.html`. Tweak the neon palette or fonts there and restart the server to preview changes.

Set the environment variable `SKIP_DOC_INDEX=1` if the documentation hasn't changed and you want to skip regenerating `docs_index.json`.

At the moment the documentation is **only** built locally.

The documentation index is kept up to date by the `scripts/check_docs_index.sh`
pre-commit hook, which ensures `docs_index.json` is newer than every Markdown
file.


