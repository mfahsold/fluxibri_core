---
title: "Typography Implementation Cookbook"
updated: 2026-01-09
---

# Typography Implementation Cookbook

This cookbook turns the Global Typography Guidelines into concrete steps
for product UIs and docs. It standardizes on Noto Sans (UI/body), Noto
Serif Display (headings), and a mono face (Noto Sans Mono or Roboto
Mono). Keep families few and weights limited (400/500/700) and use CSS
variables to stay consistent.

# # 1) Choose and load fonts

-   Self‑host for control and privacy:
    - Download variable fonts (WOFF2) for: Noto Sans, Noto Serif
        Display, Noto Sans Mono.
    - Subset per script (Latin, CJK, Arabic, Devanagari, ...) and
        define `unicode-range` to ship only needed glyphs.
    - Use `font-display: swap` and cache aggressively.
    - Production policy: self‑host only --- do not rely on external
        CDNs in production.
    - Docs pipeline: run `scripts/bootstrap/get_fonts.sh` to fetch
        WOFF2 locally and generate `docs/assets/css/fonts.css`.
-   CDN for quick starts (can be swapped for self‑hosting later):

``` html
<!-- Variable Noto families (weights and axes can be trimmed) -->
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2
  ?family=Noto+Sans:wdth,wght@75..125,100..900
  &family=Noto+Serif+Display:opsz,wght@8..72,100..900
  &family=Noto+Sans+Mono:wght@400..700
  &display=swap" rel="stylesheet">
```

# # 2) Define tokens (CSS variables)

``` css
:root {
  --font-sans: "Noto Sans", Inter, system-ui, -apple-system, "Segoe UI", sans-serif;
  --font-serif: "Noto Serif Display", "Noto Serif", Georgia, serif;
  --font-mono: "Noto Sans Mono", "Roboto Mono", ui-monospace, SFMono-Regular, Menlo, monospace;

  /* Base and scale */
  --fs-base: 16px; /* body */
  --lh-body: 1.6;
  --lh-head: 1.2;

  /* Fluid steps (preserve ~1.333 ratio) */
  --fs-h1: clamp(2.25rem, 2rem + 3vw, 3.75rem);
  --fs-h2: clamp(1.75rem, 1.5rem + 2vw, 3rem);
  --fs-h3: clamp(1.5rem,  1.25rem + 1.2vw, 2.25rem);
  --fs-h4: 1.75rem;
  --fs-h5: 1.5rem;
  --fs-h6: 1.25rem;

  /* Colors */
  --text: #333333;
  --bg:   #FAFAFA;
  --link: #1BA7A6;   /* Fluxibri primary */
  --link-hover: #E600D5; /* Accent */
}

html { font-size: 100%; }
body {
  font: 400 var(--fs-base)/var(--lh-body) var(--font-sans);
  color: var(--text);
  background: var(--bg);
  font-kerning: normal;
  font-optical-sizing: auto; /* use opsz axis when available */
}

h1, h2, h3 { font-family: var(--font-serif); line-height: var(--lh-head); }
h1 { font-size: var(--fs-h1); font-weight: 700; letter-spacing: -0.005em; }
h2 { font-size: var(--fs-h2); font-weight: 700; letter-spacing: -0.005em; }
h3 { font-size: var(--fs-h3); font-weight: 600; letter-spacing: -0.003em; }
h4 { font-family: var(--font-sans); font-weight: 500; font-size: var(--fs-h4); }
h5 { font-weight: 400; font-size: var(--fs-h5); }
h6 { font-weight: 400; font-size: var(--fs-h6); }

.prose { max-width: 70ch; margin-inline: auto; padding: 1rem; }

a { color: var(--link); text-decoration: underline; text-underline-offset: 2px; text-decoration-thickness: 0.08em; }
a:hover { color: var(--link-hover); }

code, pre { font-family: var(--font-mono); font-size: 0.875rem; font-variant-ligatures: none; }
pre { background: #F5F5F5; padding: .5rem .75rem; border-radius: 4px; overflow: auto; }

.num { font-variant-numeric: tabular-nums; }
```

Tip: Keep the token names stable. Apps can remap families or sizes at
one place without touching component CSS.

# # 3) Per‑script loading with unicode‑range

Self‑hosted example (Latin + Arabic + CJK, illustrative ranges):

``` css
@font-face {
  font-family: "Noto Sans Var";
  src: url("/fonts/NotoSans-VariableLatin.woff2") format("woff2-variations");
  font-weight: 100 900; font-stretch: 75% 125%; font-display: swap;
  unicode-range: U+0000-00FF, U+0100-024F; /* Latin */
}
@font-face {
  font-family: "Noto Sans Var";
  src: url("/fonts/NotoSans-VariableArabic.woff2") format("woff2-variations");
  font-weight: 100 900; font-stretch: 75% 125%; font-display: swap;
  unicode-range: U+0600-06FF, U+0750-077F; /* Arabic */
}
@font-face {
  font-family: "Noto Sans CJK Var";
  src: url("/fonts/NotoSansCJK-Variable.woff2") format("woff2-variations");
  font-weight: 100 900; font-stretch: 75% 125%; font-display: swap;
  unicode-range: U+4E00-9FFF; /* CJK Unified Ideographs */
}
```

Optical size (opsz) tuning when needed:

``` css
/* Example: slightly increase optical size for small text in dense UIs */
small { font-variation-settings: "opsz" 14; }
```

# # 4) MkDocs integration (docs site)

-   Add tokens to `docs/assets/css/custom.css` or a new CSS file via
    `mkdocs.yml` → `extra_css`.
-   Keep headings and body families aligned with the guidelines;
    Material for MkDocs variables can be overridden safely via
    additional CSS.
-   Use `.prose` wrappers and `max-width: 70ch` for long‑form pages.

# # 5) App integration (web frontends)

-   Global CSS: define tokens once (e.g., in `:root`) and apply to
    `body`, headings and code.
-   Component libraries: prefer consuming tokens via CSS vars; avoid
    hard‑coding font families or absolute pixel sizes.
-   Accessibility:
    - Respect WCAG AA contrast (≥ 4.5:1 body, ≥ 3:1 large text).
    - Keep link underlines; ensure focus outlines are visible against
        backgrounds.

# # 6) Performance recommendations

-   Subset and compress: WOFF2 only; split by script and weight range
    needed.
-   Lazy‑load rarely used scripts; preconnect to font CDNs if used.
-   Use `font-display: swap` for fast first paint; measure CLS and FOUT.

# # 7) Sanity checklist

-   [ ] Head/body/mono families wired via CSS variables
-   [ ] 400/500/700 weights only (unless display)
-   [ ] Text containers capped at \~70ch; `line-height` 1.5--1.6
-   [ ] Per‑script subsets with `unicode-range`
-   [ ] WCAG contrast and link underlines verified
-   [ ] Numbers in tables use `tabular-nums`
-   [ ] Optical sizing enabled where supported
    (`font-optical-sizing: auto`)

Takeaway: Define tokens once, subset thoughtfully, and keep the weight
palette small. Everything else becomes maintainable by design.
