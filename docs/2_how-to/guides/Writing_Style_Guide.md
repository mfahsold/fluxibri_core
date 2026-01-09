---
title: "Fluxibri Writing Style Guide"
updated: 2026-01-09
---

*A humble hummingbird ushers us in.*

# Fluxibri Writing Style Guide

This guide explains how to apply the **Fluxibri Brand Vision**.
Marketing material uses playful metaphors while technical guides keep
the language direct.

Fluxibri's documentation is written **in English by default**. Only
outreach articles and other marketing materials may have translated
versions or localized snippets. Keep all other files in English so the
team shares a single source of truth.

# # 1. Start clear

-   Marketing pages may open with a short, imaginative line referencing
    the hummingbird.
-   Technical documentation should skip the poetic intro and explain the
    topic directly.

# # 2. Follow with concrete tech

-   Immediately afterwards, describe the real implementation details.
-   Keep terminology precise so developers can follow along.

# # 3. Close with the takeaway

-   Summarise the user benefit in clear language.
-   Avoid jargon when explaining value propositions.

# ## Example

``` markdown
Fluxibri runs entirely on local hardware with a modular orchestrator managing workers with just a few watts. Anyone can deploy advanced models without cloud costs.
```

# # Code comments

Keep comments short and to the point, but a small nod to the hummingbird
image is welcome:

``` go
// Initialize Energy Manager – the heart that fuels our hummingbird's flight
```

For extended guidance see [Fluxibri Brand
Vision](../../business/marketing/Flux_Brand_Vision.md).

# # Typography essentials

Good typography makes the writing style effortless to read.

-   Families: Use Noto Sans for body/UI, Noto Serif Display for H1--H3,
    and a mono face (Noto Sans Mono or Roboto Mono) for code.
-   Weights: 400/500/700 only for UI/docs unless a special display need
    exists.
-   Scale: Base body at 1rem with a modular ratio \~1.333 for headings.
-   Line length: target \~70ch; line height 1.5--1.6 for body and
    1.2--1.3 for headings.
-   Links: Keep underlines; color alone is not sufficient. Prefer a
    visible underline (`text-underline-offset: 2px`).
-   Code: Use mono at \~0.875rem, with responsive overflow.

Authoring tips:

-   Headings: Use sentence case unless a proper noun requires
    capitalization.
-   Avoid ALL CAPS in running text; use weight/size for emphasis instead
    of letter‑spacing gimmicks.
-   Numbers in tables: prefer tabular numerals
    (`font-variant-numeric: tabular-nums`).
-   Punctuation: use en dash (--) for ranges and em dash (---) for
    breaks; avoid double hyphens.

Details and CSS examples: - Global system: see [Global Typography
Guidelines](./Global_Typography_Guidelines.md). - Practical steps: see
[Typography Implementation
Cookbook](./Typography_Implementation_Cookbook.md). - Live preview: see
[Typography Style Guide (HTML)](../examples/typography_styleguide.html).

Note: The wordmark/logo may continue to use Space Grotesk; product UIs
and docs standardize on the Noto families above for consistency and
international coverage.

# # Typography Implementation Details

Our typography system is built on a solid foundation that aligns with
modern web standards and design principles. Here's a summary of the
current implementation:

-   **Fonts & Versions:** We use Noto Sans (variable 100--900) for body
    text, Noto Serif Display (variable 400--900) for headings (H1--H3),
    and Roboto Mono for code. Font files are self-hosted as WOFF2
    subsets and loaded via `@font-face` with `font-display: swap` and
    `unicode-range` to optimize performance and prevent Flash of
    Invisible Text (FOIT).

-   **Typographic Tokens & Scale:** Key typographic variables are
    defined in `:root`, including `--font-family-sans`,
    `--font-family-serif`, and `--font-family-mono`. We employ a modular
    scale with a factor of approximately 1.33, specific line heights,
    letter spacing, and a maximum text width of `--type-measure=70ch`.
    The hierarchy is encoded so that H1--H3 automatically use Noto Serif
    Display, while H4--H6 use Noto Sans.

-   **Tailwind CSS Integration:** The system is seamlessly integrated
    with Tailwind CSS. We've extended the default configuration with
    custom `fontSize` keys (e.g., `text-heading-1` to `text-heading-6`,
    `text-body-base`), `line-height` utilities, and `maxWidth`
    properties. This ensures consistent application of our typographic
    scale across all components.

-   **Internationalization:** Unicode ranges for Latin Extended,
    Cyrillic, Greek, Vietnamese, and Devanagari are included. The system
    is designed to be extensible, allowing for the inclusion of
    additional Noto subsets for other languages as needed.

-   **Maintenance:** All typographic tokens are centralized in
    `app.postcss`, and the guide includes instructions for testing
    changes, simplifying long-term maintenance.

# # Future Enhancements & Improvement Areas

While the current implementation is robust, we are always looking for
ways to improve. Here are some areas for future refinement:

-   **Expanded Font Subsets:** To better support global audiences, we
    plan to prepare and document the integration of `Noto Sans CJK` (for
    Chinese and Japanese) and `Noto Sans Arabic`. Providing practical
    examples will help teams implement these subsets easily.

-   **Dark Mode Adjustments:** We will add a dedicated section on color
    contrast and typography in dark mode. This will include guidelines
    for adjusting letter spacing (tracking), as light text on a dark
    background can appear optically heavier.

-   **Tracking Refinements:** The current `tracking-body` and
    `tracking-heading` utilities are a good start. We will conduct
    visual tests to determine if finer adjustments are needed,
    especially for large display sizes of Noto Serif Display.

-   **Automated Typography Testing:** The current `npm run check` script
    sometimes fails on issues unrelated to typography. We will create a
    dedicated linting and testing task to validate our typography
    tokens, CSS variables, and Unicode ranges, allowing us to catch
    configuration errors early.

# # Pre-commit checks

Before pushing changes, run `pre-commit` so the `check-front-matter`
hook verifies every Markdown file begins with a `title`, `summary`, and
`updated` field. The hook now skips gracefully when no Markdown files
are staged, so running it manually is always safe. To validate a single
file use:

``` bash
pre-commit run check-front-matter --files docs/2_how-to/guides/Go_Ko_Setup.md -v
```
