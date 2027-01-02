---
name: fluxibri-design
description: >-
  Enforce Fluxibri's authoritative Minimalist Studio Glossy design standard (DESIGN.md)
  and single-source design tokens (design/tokens.json) whenever creating, editing, or
  reviewing UI, frontend, stylesheet, native AppKit, or visual presentation changes under
  app/, docs/assets/, design/, or README.md. Guides token unification, Apple HIG / M3 +
  Fluent 2 / IBM Carbon layout rules, mandatory Light/Dark and multi-viewport PNG visual
  inspection, and automated verification.
---

# Fluxibri Design Standard Workflow

Use this skill for every visual, layout, styling, or UI change in `app/`, `docs/assets/`, `design/`, or `README.md`.

## 1. Read the Authoritative Standard & Tokens First

Before editing any UI or frontend file, read:
1. [DESIGN.md](../../../DESIGN.md) — system synthesis, spacing scale, typography, component anatomy, breakpoints, and verification protocol.
2. [design/tokens.json](../../../design/tokens.json) — sole source of truth for palette, gradients, motion durations, and canonical radii.

Keep the surface-to-system synthesis strict (never mix in Atlassian or Ant Design 24-column SaaS admin patterns):
- **Native macOS (`app/src/`):** Apple HIG primary + IBM Carbon spacing for dense telemetry.
- **GitHub Pages (`docs/assets/`):** Material Design 3 + Fluent 2 (`4/8 px` fluid grid, `320 px` reflow) + IBM Carbon table discipline.

## 2. Enforce Design & Architecture Invariants

Apply every rule while making edits:
- **Single-source tokens only:** To change a color, gradient, motion duration, or base radius, edit [design/tokens.json](../../../design/tokens.json) and run `make theme` ([scripts/gen_theme.py](../../../scripts/gen_theme.py)). Never hand-edit generated files (`docs/assets/stylesheets/fluxibri-tokens.css`, `app/src/theme.rs`, `app/FluxibriTheme.swift`).
- **Zero magic numbers or hexes:** Derive native AppKit colors from `crate::theme::*` (`mix_rgb`, `link_color()`, `status_ok_color()`, `status_error_color()` in [app/src/views/theme_paint.rs](../../../app/src/views/theme_paint.rs) and `NeonStyle` in [app/src/views/surface.rs](../../../app/src/views/surface.rs)) and web colors from `--fx-*` CSS custom properties in [docs/assets/stylesheets/fluxibri.css](../../../docs/assets/stylesheets/fluxibri.css). Stick strictly to the documented spacing (`2/4/8/12/16/20/24/32/48/64`), radius (`12/13/14/16/18/20/pill`), and typography (`>= 10.5 pt` floor) scales.
- **Tabular numerals for telemetry:** Use `tabular_digits()` (AppKit) or `font-variant-numeric: tabular-nums` / `JetBrains Mono` (Web) for all watts (`W`), latency (`ms`/`s`), throughput (`tok/s`), energy (`Wh/req`), context (`ctx`), and percentage readouts.
- **Zero hardcoded model or node names:** Populate models, channels, workers, and routes dynamically from Powergate and `fluxibri-sessiond`. Use generic fixture names only in tests.
- **Zero new idle timers & zero heavy web filters:** AppKit animations run only while active and visible (`is_exposed()`); respect `reduce_motion()`, `reduce_transparency()`, and `increase_contrast()`. On Web, never add `backdrop-filter`, blur filters, `will-change`, or endless ambient animations; honor `@media (prefers-reduced-motion: reduce)`.
- **English display copy & repo hygiene:** Ship English labels only; never introduce LAN IPs, real hostnames, user home paths, or secrets.

## 3. Run the Mandatory Visual Inspection Loop

Do not stop at "it compiles" or "tests pass." Visually inspect rendered output across themes and viewports, and fix every defect automatically before finishing.

### Native macOS (`app/`)
1. Capture before/after offscreen snapshots (Light + Dark, narrow `456 pt`, standard `580 pt`, wide `1440 pt`, and auxiliary windows) via [app/src/layout_check.rs](../../../app/src/layout_check.rs):
   ```bash
   cargo run --manifest-path app/Cargo.toml -- --check-layout /tmp/fluxibri-layout-check
   ```
2. Open every affected PNG in `/tmp/fluxibri-layout-check/` using `read_file` (both Light and Dark variants plus narrow/wide variants when layout changed).
3. Inspect the actual images for:
   - Alignment across rows, `ControlRow` gutters, and centered `MAX_CONTENT_WIDTH` (`820 pt`) column on wide screens.
   - Balanced whitespace and padding (no cramped controls, no dead voids).
   - Clear hierarchy (single primary CTA, clean heading → body → caption scale, aligned tabular numerals).
   - Zero clipped labels, zero overlapping widgets, and WCAG AA contrast in both Light and Dark modes.
4. If any defect is visible, fix it in code, re-run `--check-layout`, and re-inspect the regenerated PNGs until clean.

### Web / GitHub Pages (`docs/assets/`, `design/`, `README.md`)
1. Run `make theme` whenever [design/tokens.json](../../../design/tokens.json) changed.
2. Build or preview locally (`mkdocs build --strict` when installed) and visually inspect Light (`default`) and Dark (`slate`) renderings across mobile (`375 px`), tablet (`820 px`), and desktop (`1280 px+`) viewports, plus `prefers-reduced-motion: reduce`.
3. Inspect screenshots with `read_file` for grid alignment, scrollable wide tables, 2-up mobile action wrapping, focus rings, and AA contrast; fix any defect and re-check until clean.

## 4. Run the Verification Gate Before Finishing

Run all applicable checks and confirm zero errors or warnings:

```bash
make theme-check
python3 scripts/check_strings.py
make links
```

When `app/` files were modified, also run:

```bash
cargo clippy --manifest-path app/Cargo.toml -- -D warnings
cargo test --manifest-path app/Cargo.toml
cargo run --manifest-path app/Cargo.toml -- --check-layout /tmp/fluxibri-layout-check
```

Finish with `git diff --check` (and `make ports` if docs/ports were touched) before reporting completion.
