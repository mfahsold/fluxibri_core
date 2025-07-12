---
title: Documentation Checklist
summary: Quick overview of required files and metadata.
updated: 2026-11-30
---

*A buzzing wing reminds us to keep our kit complete.*

Each Fluxibri repository must include:

- [LICENSE](../LICENSE) for distribution terms.
- [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md) describing community behaviour.
- [CONTRIBUTING.md](../CONTRIBUTING.md) with development guidelines.

The root [README.md](../README.md) links to Quickstart instructions and the roadmap. Keep it updated so newcomers have a single jump-off point.

Every Markdown document begins with a YAML header containing `title`, `summary` and `updated`. The `docs` folder serves as the single source of truth. Regenerate `docs_index.json` whenever documents change so tools stay in sync.

**Takeaway:** with metadata aligned and required references in place, our hummingbird can fetch the right page at once.
