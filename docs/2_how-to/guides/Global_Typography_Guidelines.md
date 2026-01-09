---
title: "Global Typography Guidelines"
updated: 2026-01-09
---

*A small hummingbird balances grace and clarity in each letterform.*

# Global Typography Guidelines

These guidelines define a robust, modern, and global typography system
for Fluxibri. We standardize on the Noto family for its breadth of
scripts and consistent design, pairing Sans for UI and body text with
Serif Display for expressive headings, plus a mono face for code and
technical data.

Takeaway: One Noto family, three roles --- Sans for UI/body, Serif for
headings, Mono for code --- tuned for readability, accessibility, and
international coverage.

# # Goals

*A steady wingbeat keeps rhythm across screens and scripts.*

-   Readability first: comfortable line length, generous line height,
    clear hierarchy.
-   Global script coverage: first‑class support for Latin and non‑Latin
    scripts via Noto subsets.
-   Brand coherence: neutral Sans + elegant Serif contrasts to signal
    structure without noise.
-   Technical simplicity: variable fonts, minimal weight set, CSS
    variables for easy theming.

Takeaway: Prioritize clarity and coverage, then express brand through
restrained contrast.

# # Typefaces

*Two feathers for flow, one for precision at the grid.*

-   Primary --- Noto Sans
    - Use for UI, navigation, and body copy.
    - Recommended weights: 400 (Regular), 500 (Medium), 700 (Bold).
        Avoid very light weights except at large display sizes.
-   Secondary --- Noto Serif Display
    - Use for impactful headings (H1--H3) and editorial accents.
    - Recommended weights: 400 (Regular) and 700 (Bold). Reserve
        Thin/Light for large sizes only.
-   Mono --- Noto Sans Mono or Roboto Mono
    - Use for code blocks, tabular data, and places where monospacing
        improves alignment.
    - Default weight 400; adjust size rather than weight for emphasis.
-   Fallbacks
    - Sans: Inter, system-ui, Segoe UI, -apple-system, sans-serif
    - Serif: Noto Serif, Georgia, Times New Roman, serif
    - Mono: Roboto Mono, ui-monospace, SFMono-Regular, Menlo,
        monospace

Takeaway: Keep families few and weights limited; rely on size and
spacing for hierarchy.

# # Hierarchy and Scale

*A measured glide separates headlines from song.*

-   Base size: 1rem (16px) for body text.
-   Modular scale: 1.333 as the default ratio for harmonious steps.

  ---------------------------------------------------------------------------
    Level Typeface             Size (rem)   Weight Use
  ------- -------------------- ---------- -------- --------------------------
       H1 Noto Serif Display         3.75      700 Main page title

       H2 Noto Serif Display         3.00      700 Section heading

       H3 Noto Serif Display         2.25      600 Sub‑section

       H4 Noto Sans                  1.75      500 Subheadline

       H5 Noto Sans                  1.50      400 Minor heading

       H6 Noto Sans                  1.25      400 Smallest heading

     Body Noto Sans                  1.00      400 Paragraphs and UI copy

    Small Noto Sans                 0.875      400 Captions, labels,
                                                   footnotes

     Code Noto Sans                 0.875      400 Inline code and blocks
          Mono/Roboto                              
  ---------------------------------------------------------------------------

Responsive note: On small screens, step headings down by one interval
while preserving relative differences.

Takeaway: Use a consistent modular scale so relative sizes signal
structure at any viewport.

# # Line Length and Leading

*Short flights make for effortless returns to the perch.*

-   Optimal line length: target 50--60 characters; cap around 70--75
    (≤80 per WCAG guidance). In CSS, prefer `max-width: 70ch` for text
    containers.
-   Line height: 1.5--1.6 for body text; 1.2--1.3 for headings.
-   Paragraph spacing: \~0.75--1em between paragraphs to separate blocks
    without excessive whitespace.

Takeaway: Control ch‑width and line height to maintain a calm, even text
texture.

# # Weights and Styles

*A light touch where space allows, a bold beat when emphasis calls.*

-   Standardize on 400/500/700. Avoid expanding the palette unless
    necessary for display work.
-   Variable axes (wght, wdth, opsz) are available; prefer size and
    spacing adjustments before adding more weights.

Weight map (names → numeric):

-   Thin 100 · Extra Light 200 · Light 300 · Regular 400 · Medium 500 ·
    Semi Bold 600 · Bold 700 · Extra Bold 800 · Black 900

Optical sizing and tracking:

-   Enable optical sizing when available: `font-optical-sizing: auto;`
    (or set `"opsz"` via `font-variation-settings`).
-   Headlines may benefit from subtle tracking; favor restraint:
    - Large serif headings: `letter-spacing: -0.005em` to `0em`.
    - All‑caps or small labels: `letter-spacing: 0.02em` (avoid
        all‑caps in running text).
-   Fine-tune tracking for specific fonts: For Noto Serif Display at
    large sizes (H1/H2), test increasing to `0.005em` for better
    breathability; validate via font rendering tests.

Takeaway: Limit weight diversity to reduce visual noise and payload
size.

# # International Coverage

*Wider skies demand thoughtful routes across scripts.*

-   Use Noto regional subsets (e.g., Noto Sans CJK, Noto Sans Arabic,
    Noto Sans Devanagari) and load them conditionally with
    `unicode-range`.
-   Keep a sane fallback chain per script so missing glyphs degrade
    gracefully.

Takeaway: Load only the glyphs you need, with per‑script fallbacks for
resilient rendering.

# # CSS Implementation

*A single set of variables keeps every wingbeat in sync.*

``` css
/* Variable Noto fonts (subset files per script are recommended) */
@font-face {
  font-family: "Noto Sans Var";
  src: url("/fonts/NotoSans-Variable.woff2") format("woff2-variations");
  font-weight: 100 900;
  font-stretch: 75% 125%;
  font-style: normal;
  unicode-range: U+0000-00FF; /* Latin basic */
}
@font-face {
  font-family: "Noto Serif Display Var";
  src: url("/fonts/NotoSerifDisplay-Variable.woff2") format("woff2-variations");
  font-weight: 100 900;
  font-stretch: 75% 125%;
  font-style: normal;
  unicode-range: U+0000-00FF; /* Latin basic */
}
/* Example: add CJK or Arabic subsets with appropriate ranges */
/* @font-face { font-family: "Noto Sans CJK Var"; src: url("/fonts/NotoSansCJK-Variable.woff2") format("woff2-variations"); unicode-range: U+4E00-9FFF, U+3400-4DBF; } */
/* @font-face { font-family: "Noto Sans Arabic Var"; src: url("/fonts/NotoSansArabic-Variable.woff2") format("woff2-variations"); unicode-range: U+0600-06FF, U+0750-077F; } */
/* @font-face { font-family: "Noto Sans Devanagari Var"; src: url("/fonts/NotoSansDevanagari-Variable.woff2") format("woff2-variations"); unicode-range: U+0900-097F; } */

:root {
  --font-sans: "Noto Sans Var", Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif;
  --font-serif: "Noto Serif Display Var", "Noto Serif", Georgia, serif;
  --font-mono: "Noto Sans Mono", "Roboto Mono", ui-monospace, SFMono-Regular, Menlo, monospace;
  --font-size-base: 16px;
  --color-text: #333333;      /* near-black for comfortable contrast */
  --color-bg:   #FAFAFA;      /* soft white */
}

body {
  font-family: var(--font-sans);
  font-size: var(--font-size-base);
  line-height: 1.6;
  color: var(--color-text);
  background: var(--color-bg);
  font-kerning: normal;
  font-optical-sizing: auto; /* use opsz axis when available */
}

.prose {
  max-width: 70ch; /* target line length */
  margin-inline: auto;
  padding: 1rem;
}

h1, h2, h3 { font-family: var(--font-serif); line-height: 1.2; letter-spacing: -0.005em; }
h1 { font-size: 3.75rem; font-weight: 700; margin-bottom: 1rem; }
h2 { font-size: 3rem;   font-weight: 700; margin-bottom: 0.75rem; }
h3 { font-size: 2.25rem; font-weight: 600; margin-bottom: 0.50rem; }
h4 { font-family: var(--font-sans); font-size: 1.75rem; font-weight: 500; letter-spacing: 0em; }
h5 { font-size: 1.5rem;  font-weight: 400; }
h6 { font-size: 1.25rem; font-weight: 400; }

code, pre { font-family: var(--font-mono); font-size: 0.875rem; }
pre { background: #F5F5F5; padding: 0.5rem 0.75rem; border-radius: 4px; overflow: auto; }

/* Link affordances */
a { text-decoration: underline; text-underline-offset: 2px; text-decoration-thickness: 0.08em; }
```

Takeaway: Use CSS variables for families and sizes, subset fonts by
script, and cap text blocks by `ch` width.

# ## Production font hosting

-   Self-host fonts in production for privacy, availability, and
    performance (WOFF2 only).
-   Docs pipeline: run `scripts/bootstrap/get_fonts.sh` to download Noto
    WOFF2 files and generate `docs/assets/css/fonts.css` with local
    `@font-face` rules. `mkdocs.yml` already includes this CSS.
-   Avoid CDN font dependencies in production builds; CDNs are
    acceptable for quick demos/tests only.

# # Accessibility and Contrast

*Iridescent clarity---letters shine only when contrast sings.*

-   Contrast ratios: meet WCAG 2.1 AA --- 4.5:1 for normal text and 3:1
    for large text (≥ 24px regular or ≥ 19px bold).
-   Link affordance: keep underlines for links; color alone is not
    sufficient.
-   Focus states: ensure visible focus outlines remain legible against
    text/background.

Dark mode considerations:

-   Increase underline thickness slightly if needed to maintain
    visibility on darker backgrounds.
-   Verify contrast for brand link colors in both themes; adjust hues
    rather than dropping underlines.
-   For text on dark backgrounds, consider slightly tighter line heights
    (e.g., 1.4--1.5 for body) as light text appears optically heavier.
-   Ensure sufficient contrast ratios in dark mode: aim for 7:1 or
    higher for body text to match WCAG AAA where possible.

Takeaway: Honor contrast and affordances to keep every song audible for
all.

# # Fluid Scale

*Type grows and settles like a gentle breeze.*

Use fluid sizing with `clamp()` to keep rhythm across breakpoints while
preserving the modular scale intent.

``` css
h1 { font-size: clamp(2.25rem, 2rem + 3vw, 3.75rem); }
h2 { font-size: clamp(1.75rem, 1.5rem + 2vw, 3rem); }
h3 { font-size: clamp(1.5rem,  1.25rem + 1.2vw, 2.25rem); }
```

Takeaway: Fluid steps reduce media queries and keep hierarchy stable on
every device.

# # Language and Script Tuning

*Different songs, same rhythm---adjust the spacing, keep the melody.*

-   CJK scripts: increase body line-height to \~1.7--1.8; consider
    slightly larger base sizes for dense glyphs.
-   Arabic and Indic scripts: verify joining behavior and diacritics;
    prefer fonts with tuned `opsz` (optical size) where available.
-   Hyphenation and wrapping: enable for long‑form content and set
    language tags.

``` css
.prose { hyphens: auto; overflow-wrap: anywhere; }
html:lang(de) .prose { hyphens: auto; }
/* Avoid hyphenation for CJK; prefer graceful line breaks */
html:lang(ja) .prose, html:lang(zh) .prose, html:lang(ko) .prose { hyphens: none; }
html:lang(ja) .prose, html:lang(zh) .prose, html:lang(ko) .prose { word-break: normal; }
```

Takeaway: Per‑script tweaks keep readability high without fragmenting
the system.

# # Numeric and Code Features

*Numbers march in step; code sits on a steady grid.*

-   Tabular numbers for data tables:
    `font-variant-numeric: tabular-nums;`.
-   Lining figures for UI counters; old‑style figures for editorial if
    desired.
-   Code blocks: prefer mono, smaller size (0.875rem), and responsive
    overflow.

``` css
.num { font-variant-numeric: tabular-nums; }
pre code { display: block; overflow-x: auto; }
code { font-variant-ligatures: none; }
```

Takeaway: Enable numeric features where alignment matters; keep code
readable and scannable.

# # Testing and Performance

*Quick dips prove the flow stays smooth at speed.*

-   A/B check heading scale and contrast in dark/light themes.
-   Run language spot‑checks with real content per script; verify
    fallbacks and glyph coverage.
-   Subset and cache fonts; prefer `woff2` with `unicode-range` to
    minimize payload.
-   Measure web‑vitals impact of font loading; consider
    `font-display: swap` for fast paint.

Takeaway: Validate readability and coverage in the UI you ship, then
ship only the glyphs you need, fast.

# # Maintenance and Testing

*Steady upkeep ensures the system stays sharp and true.*

-   **Token Validation:** Regularly check CSS variables in `:root` for
    consistency; ensure font families, sizes, and weights align with the
    modular scale.
-   **Unicode Range Checks:** Verify that `@font-face` rules include
    appropriate `unicode-range` for loaded subsets; test with real
    content in supported scripts.
-   **Automated Testing:** Implement a dedicated lint task for
    typography (e.g., via PostCSS or a custom script) to detect missing
    variables or invalid ranges. Integrate into CI to catch regressions
    early.
-   **Font Update Process:** Periodically update Noto fonts to latest
    versions; re‑subset and test for glyph coverage improvements.
-   **Performance Audits:** Monitor font loading impact on Core Web
    Vitals; ensure `font-display: swap` prevents layout shifts.

Takeaway: Automate checks where possible to maintain system integrity
without manual overhead.

# # Docs Integration (MkDocs)

*One stylesheet keeps the flock in formation.*

-   Docs site uses Material for MkDocs and loads
    `docs/assets/css/custom.css` via `mkdocs.yml` → `extra_css`.
-   Align that CSS with these guidelines: set body to Noto Sans, H1--H3
    to Noto Serif Display, and code to Noto Sans Mono/Roboto Mono.
-   Prefer underlined links, comfortable line height, and a body text
    size of 1rem.
-   For long‑form pages, cap readable width around \~70ch where
    feasible; avoid forcing narrow widths on navigation/layout
    containers.

Versioning note: Fluxibri standardizes on recent variable Noto releases
(e.g., Noto Sans 2.015, Noto Serif Display 2.009, Noto Sans Mono 2.014).
Keep fonts updated to benefit from coverage and hinting improvements.

Takeaway: Centralize type tokens in `docs/assets/css/custom.css` and
keep the docs site consistent with the global type system.
