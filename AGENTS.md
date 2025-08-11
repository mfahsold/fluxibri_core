# Repo Guidelines
---
title: "Repo Agent Guidelines"
summary: "Guidelines for automated contributors and agents"
updated: 2025-08-10
---
# Repo Guidelines
- Run the full test suite whenever code changes to verify behaviour thoroughly. Expand tests across all layers so new features are covered by unit, integration and benchmark checks.
## Writing style
Fluxibri documents follow a playful yet precise tone. Start each section with a short, poetic hook about our hummingbird heritage, then jump straight into the technical details and end with a clear takeaway. Keep all docs in English unless a translation is explicitly required. Code comments may reference the hummingbird or flux theme, but stay concise.
See `docs/business/marketing/Flux_Brand_Vision.md` and `docs/technical/guides/Writing_Style_Guide.md` for more background.
## LLM agent usage
Automated contributors must read this file before applying patches or running analysis on the repository. Mention `AGENTS.md` in pull request descriptions to confirm you followed the instructions.
Run `pre-commit` before committing changes. The `check-front-matter` hook now
skips gracefully when no Markdown files are staged, so manual runs are safe.
