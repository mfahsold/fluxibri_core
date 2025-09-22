---
title: Writing Style Guide
summary: How to weave the Kolibri-Fluxkompensator theme into all public docs.
updated: 2025-09-24
---

*A humble hummingbird ushers us in.*

# Fluxibri Writing Style Guide

This guide explains how to apply the **Fluxibri Brand Vision**. Marketing material uses playful metaphors while technical guides keep the language direct.

Fluxibri's documentation is written **in English by default**. Only outreach articles and other marketing materials may have translated versions or localized snippets. Keep all other files in English so the team shares a single source of truth.

## 1. Start clear
- Marketing pages may open with a short, imaginative line referencing the hummingbird.
- Technical documentation should skip the poetic intro and explain the topic directly.

## 2. Follow with concrete tech
- Immediately afterwards, describe the real implementation details.
- Keep terminology precise so developers can follow along.

## 3. Close with the takeaway
- Summarise the user benefit in clear language.
- Avoid jargon when explaining value propositions.

### Example
```markdown
Fluxibri runs entirely on local hardware with a modular orchestrator managing workers with just a few watts. Anyone can deploy advanced models without cloud costs.
```

## Code comments
Keep comments short and to the point, but a small nod to the hummingbird image is welcome:
```go
// Initialize Energy Manager – the heart that fuels our hummingbird's flight
```

For extended guidance see [Fluxibri Brand Vision](../../business/marketing/Flux_Brand_Vision.md).

## Typography essentials
Good typography makes the writing style effortless to read.

- Families: Use Noto Sans for body/UI, Noto Serif Display for H1–H3, and a mono face (Noto Sans Mono or Roboto Mono) for code.
- Weights: 400/500/700 only for UI/docs unless a special display need exists.
- Scale: Base body at 1rem with a modular ratio ~1.333 for headings.
- Line length: target ~70ch; line height 1.5–1.6 for body and 1.2–1.3 for headings.
- Links: Keep underlines; color alone is not sufficient. Prefer a visible underline (`text-underline-offset: 2px`).
- Code: Use mono at ~0.875rem, with responsive overflow.

Authoring tips:

- Headings: Use sentence case unless a proper noun requires capitalization.
- Avoid ALL CAPS in running text; use weight/size for emphasis instead of letter‑spacing gimmicks.
- Numbers in tables: prefer tabular numerals (`font-variant-numeric: tabular-nums`).
- Punctuation: use en dash (–) for ranges and em dash (—) for breaks; avoid double hyphens.

Details and CSS examples:
- Global system: see [Global Typography Guidelines](./Global_Typography_Guidelines.md).
- Practical steps: see [Typography Implementation Cookbook](./Typography_Implementation_Cookbook.md).
- Live preview: see [Typography Style Guide (HTML)](../examples/typography_styleguide.html).

Note: The wordmark/logo may continue to use Space Grotesk; product UIs and docs standardize on the Noto families above for consistency and international coverage.

## Pre-commit checks
Before pushing changes, run `pre-commit` so the `check-front-matter` hook verifies every Markdown file begins with a `title`, `summary`, and `updated` field.
The hook now skips gracefully when no Markdown files are staged, so running it manually is always safe. To validate a single file use:

```bash
pre-commit run check-front-matter --files docs/technical/guides/Go_Ko_Setup.md -v
```
