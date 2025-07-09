---
title: Backlog Archive
summary: Completed backlog items moved from the main list.
updated: 2026-10-07
---

Older backlog entries are preserved here to keep the main backlog lean.

### Legacy llama.cpp setup (archived 2026-10-08)
The old guide instructed contributors to run `scripts/setup_llama_cpp.sh` manually:

```bash
scripts/setup_llama_cpp.sh --verbose
```

It built `libllama.a` and ensured submodules were initialised. This workflow is now replaced by `scripts/fluxi.sh build`, but the snippet remains for historical reference.
