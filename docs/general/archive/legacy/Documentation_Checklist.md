---
title: "Documentation Checklist"
summary: Checklist of required files and metadata for Fluxibri repositories.
updated: 2025-10-30
---

*A buzzing wing reminds us to keep our kit complete.*

Each Fluxibri repository must include:

-   [LICENSE](../LICENSE) for distribution terms.
-   [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md) describing community
    behaviour.
-   [CONTRIBUTING.md](../CONTRIBUTING.md) with development guidelines.

The root [README.md](../README.md) links to Quickstart instructions and
the roadmap. Keep it updated so newcomers have a single jump-off point.

Every Markdown document begins with a YAML header containing `title`,
`summary` and `updated`. The `docs` folder serves as the single source
of truth. Regenerate `docs_index.json` whenever documents change so
tools stay in sync.

PRD alignment - Link the PRD from planning docs (roadmap/backlog)
instead of copying its content. - Reflect PRD KPIs in the roadmap's
gates (Recall@10, P90, Tokens/Joule, ≤ 3 J/token) and mark claims as
gated in marketing docs. - Adhere to the Writing Style Guide: poetic
hummingbird hook → precise details → clear takeaway. - Run `pre-commit`
before committing changes; the front‑matter hook skips safely when no
Markdown files are staged.

**Takeaway:** with metadata aligned and required references in place,
our hummingbird can fetch the right page at once.
