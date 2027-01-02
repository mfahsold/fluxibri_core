# Fluxibri Design Standard

Authoritative design specification for Fluxibri's native macOS application (`Fluxibri.app` in `app/`), MkDocs Material documentation site (`docs/assets/stylesheets/fluxibri.css`), and repository presentation (`README.md`).

**Visual Posture — Minimalist Studio Glossy:** Calm architectural minimalism paired with tactile glass depth — polished porcelain in Light mode (`#f7f8fb`) and smoked obsidian glass in Dark mode (`#0c0f16`). Resting surfaces stay neutral and quiet; studio accents illuminate deliberately on live state, hover, or keyboard focus.

Every UI or frontend contributor (human or agent) MUST follow this standard together with the reusable workflow skill in [.agents/skills/fluxibri-design/SKILL.md](.agents/skills/fluxibri-design/SKILL.md).

---

## 1. Design System Synthesis & Anti-Conflict Rule

Fluxibri spans two distinct surfaces — a native desktop companion app on macOS and a static documentation site — plus high-density hardware and energy telemetry inside both. Rather than inventing ad-hoc rules or bolting together incompatible web frameworks, Fluxibri synthesizes four official industry guidelines by surface role and explicitly excludes two:

| Official System | Role in Fluxibri | Concrete Patterns Adopted |
|---|---|---|
| **[Apple Human Interface Guidelines](https://developer.apple.com/design/human-interface-guidelines)** *(Primary — Native macOS)* | `Fluxibri.app` (`app/src/`) | Seamless `FullSizeContentView` window chrome, `28–30 pt` titlebar safe area clearing traffic lights (`x = 0..76 pt`), `4/8 pt` spacing rhythm, SF Pro / SF Symbols / native AppKit controls, precision desktop pointer density, `13–14 pt` body hierarchy (`>= 10.5 pt` floor), dynamic vibrancy and specular glossy depth without visual crowding, and native macOS accessibility flags (`Reduce Motion`, `Reduce Transparency`, `Increase Contrast`). |
| **[Google Material Design 3](https://m3.material.io/foundations/layout)** *(Web Structure)* | MkDocs Material site (`docs/assets/`) | Adaptive breakpoint tiers (compact mobile, medium tablet, expanded/large desktop), `8 px` macro / `4 px` micro rhythm, accessible touch/click target sizing, scaffold separation (header, tabs, sidebar, content), and restrained surface elevation. |
| **[Microsoft Fluent 2](https://fluent2.microsoft.design/layout)** *(Web Grid & Reflow)* | MkDocs Material site (`docs/assets/`) | Strict `4 px` base spacing unit (`px`/`rem` on web, `pt` on macOS, with controlled `2/6/10` optical exceptions for icons/bezels), fluid responsive grid behavior, horizontal-scroll-free reflow down to `320 px` (400% zoom accessibility), and reduced-motion discipline. |
| **[IBM Carbon Design System](https://carbondesignsystem.com/elements/spacing/overview)** *(Dense Telemetry)* | Fleet Channels, Power/Solar status bar, Benchmarks comparison tables | Progressive Carbon spacing scale (`2 / 4 / 8 / 12 / 16 / 24 / 32 / 48 / 64 px`) and compact/normal data-table row rhythm so dense quantitative telemetry (`W`, `ms`, `tok/s`, `Wh/req`, `ctx`, `EB%`, `LCB95`) stays scannable without crowding or clipping. |
| **[Atlassian Design System](https://atlassian.design/foundations/spacing)** *(Excluded)* | Not used | Enterprise issue-tracker form chrome and `space.025–1000` token vocabulary duplicate our single-source scale and pull the UI toward heavy SaaS CRUD layouts. |
| **[Ant Design](https://ant.design/docs/spec/layout)** *(Excluded)* | Not used | 24-column SaaS admin raster grids (`1440 px` enterprise console dashboards) conflict with Apple HIG desktop calm and violate Fluxibri's boundary in [AGENTS.md](AGENTS.md) and [docs/vision.md](docs/vision.md) (no web control plane, no cluster admin UI). |

**Anti-Conflict Rule:** Never mix competing grid systems, token namespaces, or chrome metaphors on the same surface. Native macOS uses **Apple HIG + Carbon telemetry discipline**; GitHub Pages uses **Material Design 3 / Fluent 2 fluid `4/8 px` grids + Carbon table rhythm**. Both surfaces derive every color, gradient, duration, and base radius from a single token file.

---

## 2. Single-Source Unified Token Reference

[design/tokens.json](design/tokens.json) is the **only source of truth** for Fluxibri's palette, gradients, motion timings, and canonical corner radii.

```text
design/tokens.json
  └── python3 scripts/gen_theme.py   (`make theme` / verified by `make theme-check`)
        ├── docs/assets/stylesheets/fluxibri-tokens.css   (--fx-* CSS custom properties)
        ├── app/src/theme.rs                              (crate::theme::* Rust constants)
        └── app/FluxibriTheme.swift                       (FxTheme Swift constants)
```

**Never edit generated theme files by hand.** Edit [design/tokens.json](design/tokens.json), run `make theme`, and verify with `make theme-check`.

### 2.1 Color Palette (`design/tokens.json`)

| Token | Hex | RGB | CSS Var | Rust Const | Semantic Role |
|---|---|---|---|---|---|
| `pink` | `#d8487f` | `216 72 127` | `--fx-pink` | `PINK` | Refusal, offline/circuit-open error, active stop-voice rose (`NeonStyle::Refusal`) |
| `cyan` | `#1e9bc2` | `30 155 194` | `--fx-cyan` | `CYAN` | Primary cool specular glint, cloud/technical accent, dark-mode link base |
| `lime` | `#24a676` | `36 166 118` | `--fx-lime` | `LIME` | Solar available, healthy/ready status (`NeonStyle::Solar`, `status_ok_color()`) |
| `yellow` | `#d49a2a` | `212 154 42` | `--fx-yellow` | `YELLOW` | Waiting for surplus, busy state, 16 GB unified memory caution (`NeonStyle::Waiting`) |
| `orange` | `#d96c36` | `217 108 54` | `--fx-orange` | `ORANGE` | Warm gradient transition, household track accent |
| `violet` | `#7b6cd8` | `123 108 216` | `--fx-violet` | `VIOLET` | Primary CTA lacquer, keyboard focus ring, light-mode link base |
| `ink` | `#0c0f16` | `12 15 22` | `--fx-ink` | `INK` | Dark canvas base, light-mode primary ink & shadow tint |
| `ink-2` | `#141823` | `20 24 35` | `--fx-ink-2` | `INK_2` | Dark elevated glass surface base |
| `paper` | `#f7f8fb` | `247 248 251` | `--fx-paper` | `PAPER` | Light porcelain canvas base, dark-mode primary ink |

### 2.2 Gradients, Motion & Canonical Radii (`design/tokens.json`)

| Category | Token | Exact Value | Generated Symbols |
|---|---|---|---|
| **Gradients** | `melt` | `120deg`: `pink → violet → cyan → lime` | `--fx-melt` |
| | `melt-warm` | `120deg`: `yellow → orange → pink` | `--fx-melt-warm` |
| | `melt-cool` | `120deg`: `cyan → violet → pink` | `--fx-melt-cool` |
| | `melt-mint` | `120deg`: `lime → cyan` | `--fx-melt-mint` |
| | `rainbow` | `90deg`: `pink → orange → yellow → lime → cyan → violet → pink` | `--fx-rainbow` |
| | `rainbow-v` | `180deg`: `pink → orange → yellow → lime → cyan → violet` | `--fx-rainbow-v` |
| | `rainbow-soft` | `90deg`, `alpha: 0.2`, rainbow stops | `--fx-rainbow-soft` |
| **Motion** | `fast_ms` | `140 ms` (`0.14 s`) | `--fx-fast` / `FAST_SECONDS` |
| | `base_ms` | `220 ms` (`0.22 s`) | `--fx-base` / `FADE_SECONDS` |
| | `pulse_ms` | `1600 ms` (`1.6 s`) | `--fx-pulse` / `PULSE_SECONDS` |
| **Radii** | `card` | `20` (`1.25 rem` Web) | `--fx-radius` |
| | `pill` | `999` (`999 px` capsule) | `--fx-pill` |

### 2.3 Derived Surface & Radius Discipline

- **AppKit surfaces ([app/src/views/surface.rs](app/src/views/surface.rs), [app/src/views/theme_paint.rs](app/src/views/theme_paint.rs)):** Derive all glass fills, bevels, and borders from `crate::theme::*` via `mix_rgb(...)` and `NeonStyle::{Chrome, AssistantBubble, UserBubble, TabPill, Rainbow, Solar, Waiting, Refusal}`. Use nested corner radii matching surface scale:
  - `18 pt`: Conversation chat bubbles (`UserBubble`, `AssistantBubble`, live draft)
  - `16 pt`: Primary window cards (composer, voice card, settings panels, system overview cards)
  - `14 pt`: Compact bars and inputs (`energy_bar`, `ActivityCard`, `More` trigger, compact settings rows)
  - `13 pt` / `12 pt`: Active `TabPill` (`13 pt`), nested Fleet Channel rows and attachment/picker trays (`12 pt`)
  - Capsule (`height / 2`): Push buttons, recessed `NeonTabBar` track, `SpectrumMeter` bar
- **Web surfaces ([docs/assets/stylesheets/fluxibri.css](docs/assets/stylesheets/fluxibri.css)):** Pair `--fx-surface` / `--fx-surface-2` with `--fx-gloss`, `1px` `--fx-rim-top` / `--fx-rim-bottom`, `--fx-border`, and `--fx-shadow`. Hero shells use `calc(var(--fx-radius) + 0.35rem)`; standard cards use `var(--fx-radius)` (`1.25rem`); tables, admonitions, and code panes use `1rem` (`0.95rem` for `pre > code`); pills/badges/buttons use `var(--fx-pill)`.
- **Elevation & Shadow Scale:**

| Elevation | AppKit (`sync_surface_shadow`) | Web (`fluxibri.css`) | Usage |
|---|---|---|---|
| **Flat / Accessible** | `shadow = None` (`reduce_transparency` or `increase_contrast`) | Hairline `--fx-border-strong` only | Accessibility fallback, recessed tracks (`NeonTabBar`) |
| **Subtle Chrome** | Offset `(0, -1.5 pt)`, blur `5 pt` (`7.5 pt` lifted) | `--fx-tab-active-shadow` / `--fx-eyebrow-shadow` | Floating `TabPill`, eyebrow chips, inline badges |
| **Resting Card** | Offset `(0, -2.5 pt)`, blur `8 pt` (`INK` alpha `0.065` Light / `0.46` Dark) | `--fx-shadow` + `1px` inset specular rim | Chat bubbles, settings cards, tables, code panes |
| **Lifted / Hero** | Offset `(0, -3.5 pt)`, blur `12 pt` (focused tint `VIOLET`/`CYAN`) | `--fx-lift-shadow-base` (`translateY(-2..-3px)`) / `--fx-hero-shadow` | Hover/focus cards, primary CTAs, page hero shells |

- **Zero-Drift Prohibitions:**
  1. No arbitrary hex/RGB literals outside [design/tokens.json](design/tokens.json) and theme surface definitions.
  2. No arbitrary spacing, font sizes, or corner radii outside the scales in Sections 2–4.
  3. No hardcoded model names or node/host names in UI views — populate dynamically from Powergate and `fluxibri-sessiond`.
  4. No new idle timers — animations tick only while an active visible turn/voice pipeline is running.

---

## 3. Spacing Scale & Layout Grid

Fluxibri uses a unified `4/8` spatial base refined with IBM Carbon's dense telemetry steps:

| Step | Carbon Token | AppKit (`pt`) | Web (`px` / `rem`) | Primary Use |
|---|---|---|---|---|
| **Micro** | `$spacing-01` | `2 pt` | `2 px` / `0.125rem` | Specular hairlines, inline bubble action gap (`BUBBLE_ACTION_GAP = 2 pt`), fine divider strokes |
| **XS** | `$spacing-02` | `4 pt` | `4 px` / `0.25rem` | Tight icon/bezel padding, timeline inset (`INLINE_X = 4 pt`), compact composer pad (`3–6 pt`) |
| **SM** | `$spacing-03` | `8 pt` | `8 px` / `0.5rem` | Sibling control gap (`GAP = 8 pt`), button clusters, tight telemetry line stacking (`6–8 pt`) |
| **SM-MD** | `$spacing-04` | `12 pt` | `12 px` / `0.75rem` | Card vertical padding (`BUBBLE_PAD_TOP/BOTTOM = 11–12 pt`), section `v_gap` (`6–12 pt`), settings stack (`12 pt`) |
| **MD** | `$spacing-05` | `16 pt` | `16 px` / `1rem` | Primary horizontal card padding (`BUBBLE_PAD_X = 16 pt`), compact window inset (`INSET = 16 pt`), grid gutters |
| **Optical** | *(bridge)* | `20 pt` | `20 px` / `1.25rem` | Standard/wide window outer margin (`adaptive_inset` interpolates `16 → 20 pt` across `456..540 pt`; settings `MARGIN = 18–20 pt`) |
| **LG** | `$spacing-06` | `24 pt` | `24 px` / `1.5rem` | Web card inner padding (`1.45–1.65rem`), card-grid gaps (`1.45rem`), wide section separation |
| **XL** | `$spacing-07` | `32 pt` | `32 px` / `2rem` | Web `h3` top rhythm (`2.3rem`), hero padding (`2.35–2.8rem`) |
| **2XL** | `$spacing-09` | `48 pt` | `48 px` / `3rem` | Major web section spacing (`h2` top `3.4rem`, horizontal rules) |
| **3XL** | `$spacing-10` | `64 pt` | `64 px` / `4rem` | Macro desktop framing and hero outer cadence |

### Layout Grid & Alignment Rules

- **Native macOS (`Fluxibri.app`):**
  - Single centered fluid column computed by `column_frame(window_width)` in [app/src/views/mod.rs](app/src/views/mod.rs): outer inset `adaptive_inset(w)` (`16 pt` at `456 pt`, smoothly expanding to `20 pt` at `>= 540 pt`), content column capped at `MAX_CONTENT_WIDTH = 820 pt` and horizontally centered on wide/fullscreen displays.
  - Reserve `TITLEBAR_INSET` (`28–30 pt`) at the top of every neon window; center the window title cleanly outside macOS traffic lights (`x >= 80 pt`).
  - Align horizontal action bars with `ControlRow` (leading secondary actions left, single primary CTA trailing right, `GAP = 8 pt`, `CONTROL_HEIGHT = 28 pt`).
  - Conversation bubbles align to opposite edges for scan rhythm: User bubbles right-aligned (`<= 72%` of `inline_w`, min `92 pt`), Assistant bubbles left-aligned (`<= 92%` of `inline_w`, min `220 pt`), separated by `BUBBLE_GAP = 14 pt`.
- **GitHub Pages (MkDocs Material):**
  - Outer shell `.md-grid { max-width: 74rem }`; long-form prose capped at `75ch` (`min(46rem, 68ch)` in hero leads) while tables, code blocks, and heroes span the full column.
  - Grids use fluid CSS Grid tracks: `.fx-stats` / `.fx-kpi-strip` use `repeat(4, minmax(0, 1fr))` (collapsing to `2` at `<= 76.234375em`); card grids use `repeat(auto-fit, minmax(min(16rem, 100%), 1fr))` (`10.5rem` for solar state cards).
- **Whitespace & Anti-Crowding Principles:**
  - Group related controls at `4–8 pt/px`; separate distinct cards or sections by `12–24 pt/px`.
  - Never duplicate actions across chrome (e.g., Ask replies provide inline Copy/Share icons inside the bubble rather than a redundant footer Copy button).
  - Never clip text mid-glyph: every single-line label declares `ByTruncatingTail` or `ByTruncatingMiddle` with a full-text tooltip; long notices and wide tables scroll cleanly inside their bounds.

---

## 4. Visual Hierarchy & Typography Scale

### Font Families

- **Native macOS:** **SF Pro** (`NSFont::systemFontOfSize_weight`) for UI and prose; **SF Pro Tabular Numerals** (`tabular_digits()` / `monospacedDigitSystemFontOfSize_weight`) for every live metric; **SF Mono** (`monospacedSystemFontOfSize_weight`) for code, benchmark comparison tables, and host-mapping editors.
- **GitHub Pages (`mkdocs.yml`):** **Plus Jakarta Sans** for UI and prose; **JetBrains Mono** for code, routes, CLI commands, and structured numeric tables. Apply `font-variant-numeric: tabular-nums` to all KPI strips and metric tables.

### Type Scale

| Level | AppKit (`pt` / Weight) | Web (`rem` / Weight / Tracking) | Role |
|---|---|---|---|
| **Display / Hero** | Markdown H1: `20 pt Semibold` | `clamp(1.65rem, 4.2vw, 2.5rem)` / `800` / `-0.028em` (`lh 1.12`) | Landing & page hero headlines |
| **Section Headline** | Window headline `15.5 pt Semibold`; H2 `18 pt`, H3 `16.5 pt` | `h1/h2` `800` / `-0.02em` | Top-of-window summary, documentation major sections |
| **Body & Composer** | `14 pt Regular` (`lineSpacing 2 pt`) | `0.81rem` (`lh 1.76`); hero lead `0.88rem` (`lh 1.68`) | Chat bubbles, composer input, long-form reading |
| **Control & Card Title** | `13 pt Semibold` (active tab, card title) / `Medium` (idle tab, button) | Card title `0.98rem` `800` (`-0.015em`); button `0.76rem` `700` | Tabs, primary/secondary controls, card headings |
| **Chrome & Group Label** | `12 pt Semibold` (`secondaryLabelColor` for headers) | Kicker/eyebrow `0.61–0.62rem` `700` uppercase (`0.09–0.12em`) | Titlebar text, `energy_bar` title, `ActivityCard` headline, group headings |
| **Telemetry & Caption** | `11–11.5 pt Regular/Medium` (`tabular_digits`) | Stat/KPI label `0.69rem`; KPI value `1.06rem` `800` | Power readings, channel metrics, timestamps, route provenance |
| **Dense Data Floor** | `10.5 pt` (`tabular_digits` / monospaced) — **hard floor `>= 10 pt`** | Code/table dense metadata `>= 0.69rem` | Live `turn_budget` meter, benchmark comparison table |

**Mandatory Tabular Numerals Rule:** Every quantitative readout (`W`, `ms`, `s`, `tok/s`, `Wh/req`, `ctx`, `EB%`, `LCB95`, `P(win)`, battery `%`, online/warm counts) MUST use tabular numerals so live updates never cause horizontal text jitter.

---

## 5. Component Anatomy & Dimensions

### 5.1 Power/Solar & Fleet Status Bar (`energy_bar`)
- **Frame:** Full content column width, adaptive height `30–38 pt` (`metrics().energy_h`), `14 pt` radius.
- **Style:** `NeonStyle::Solar` (available), `Waiting` (holding for power / busy), `Refusal` (offline / denied), or `Chrome` (checking / dev override).
- **Anatomy:** Leading: `18–20 pt` app emblem + `8 pt` status indicator dot (`cornerRadius 4 pt`) + bold status label (`12 pt`). Trailing: right-aligned `tabular_digits` readout (`11 pt`, `secondaryLabelColor`) progressively surfacing solar watts, surplus watts, compact fleet count (`4 online`), and `Burst ready` on wide displays (`1440 pt`). Both labels MUST pass `fit_label()` without overlap.

### 5.2 Navigation & Glass Cards (`NeonTabBar`, `NeonSurface`, `ActivityCard`)
- **Workspace Tabs (`NeonTabBar`):** Recessed neutral channel (`28–34 pt` height, `3 pt` inner padding) with floating `NeonStyle::TabPill` (`13 pt` radius) sliding over `FAST_SECONDS` (`140 ms`). Supports mouse click and Left/Right arrow keys.
- **Primary Cards (`NeonSurface`):** `16 pt` radius (`18 pt` chat bubbles, `12 pt` nested rows; `--fx-radius: 1.25rem` Web). Curved upper lacquer dome, `1 pt` top specular highlight, `1 pt` bottom bevel, subtle hairline border at rest; studio accent illuminates only on hover, focus, or active semantic state.
- **Live Request Card (`ActivityCard`):** Sits between timeline and composer (`50–58 pt` base height; `+18 pt` when `turn_budget` row is active), `14 pt` radius, `NeonStyle::Rainbow`. Row 1: small indeterminate spinner + stage headline (`12 pt Semibold`) + right-aligned `tabular_digits` route/elapsed badge (`11 pt`). Row 2: width-adaptive `Ear › Brain › Tool › Mouth` pipeline or tool finding (`11 pt`). Row 3 (when budget telemetry arrives): width-adaptive `turn_budget` line (`10.5 pt` `tabular_digits`, `ctx ~3.2k/16k (20%) · round 2/6 · pruned 1 · gate large`) with full meter in tooltip.

### 5.3 Pills, Buttons & Inline Actions
- **AppKit Buttons (`NeonButton`):** Standard height `CONTROL_HEIGHT = 28 pt`, min width `32 pt`, optional leading SF Symbol (`ImageLeading`).
  - *Primary CTA:* High-contrast crisp white label & symbol (`>= 6.5:1` contrast) over rich `VIOLET`, `CYAN`, or `PINK` (`Stop voice`) lacquer capsule. Never place two competing primary CTAs in the same footer row.
  - *Secondary Pill:* Neutral porcelain (Light) / smoked obsidian (Dark) glossy capsule with subtle hover lift and clean disabled opacity (`0.42–0.54`).
- **Inline Bubble Actions (`BubbleActionButton`):** `24 × 20 pt` icon buttons (`Copy`, `Share…`), `2 pt` gap, positioned bottom-right below message body and above any source panel; resting alpha `0.62`, gliding to `1.0` on hover.
- **Web Buttons (`.fx-btn`):** Capsule `border-radius: var(--fx-pill)`, `padding: 0.58rem 1.32rem`, bold `0.76rem` label, subtle pointer magnet (`<= 2.5 px`) and specular sweep on fine pointers only; mobile actions wrap cleanly in balanced 2-up rows maintaining comfortable touch/click targets (`>= 40–44 px` tap height with `>= 8 px` separation; macOS desktop pointer buttons maintain `28 pt` height and `>= 32 pt` width).

### 5.4 Dense Telemetry & Benchmark Tables (Carbon Discipline)
- **AppKit Fleet Channels ([app/src/models_settings/lists.rs](app/src/models_settings/lists.rs)):** Scrollable list of `12 pt`-radius `NeonStyle::Chrome` (or `Refusal` when circuit open) cards, `56 pt` height (`68 pt` when metadata badge is shown), `6 pt` vertical gap, `14 pt` horizontal padding. Left column: channel & model title (`12.5 pt Semibold`), optional metadata tag (`11 pt Medium`, `link_color()`), and `tabular_digits` metrics (`W`, `ctx`, `ms`, slots at `11 pt`). Right column: `Enable thinking` toggle and origin/status badge.
- **AppKit Benchmark Comparison Table:** Monospaced `10.5 pt` horizontal-scrollable `NSTextView` inside a `16 pt` glass card displaying `EB% · LCB95 · tok/s · p50 · Wh/req · Pareto · P(win)`, paired with a `SpectrumMeter` progress cylinder (`8 pt` height) during runs.
- **Web Tables:** Elevated porcelain/obsidian card (`1rem` radius, `1px` border, `--fx-th-bg` header), cell padding `0.8rem 1.05rem` (`th`) and `0.76rem 1.05rem` (`td`), `overflow-x: auto` so wide comparison tables stay readable on narrow viewports without breaking page layout.

### 5.5 Auxiliary Settings & Status Windows
- Open as independent standard macOS windows (never modal-blocking the Ask window), positioned adjacent via `window_origin()` (`GAP = 8 pt`) and clamped to the visible screen frame.
- **Compact Utility Windows (`MARGIN = 18 pt`, non-resizable):** `Network Settings` (`456 × 446 pt`), `System Overview` (`456 × 594 pt`), `Dossiers & Swarm` (`456 × 598 pt`).
- **Resizable Workbench Window (`MARGIN = 20 pt`):** `Models & Benchmarks` (`720 × 708 pt`, minimum `680 × 620 pt`), 3-tab `NeonTabBar` (`Routing & Fleet`, `Benchmarks & Compare`, `Local Workers (Mac)`), status/caution banner (`56 pt`), and a single `ControlRow` footer (leading secondary buttons, center truncating status feedback, single trailing primary CTA).

---

## 6. Responsive Breakpoints, Motion & Accessibility

### 6.1 Breakpoints

| Surface | Tier | Viewport / Size | Structural Adaptation |
|---|---|---|---|
| **Fluxibri.app** | Narrow / Minimum | `456 × 320 pt` (`MIN_WIDTH` × `MIN_HEIGHT`) | `INSET = 16 pt`; vertical metrics compress smoothly (`height 350..440 pt`); telemetry picks concise candidates; notices clamp & scroll keeping timeline `>= 64 pt`; narrow 3D/action cards stack cleanly. |
| **Fluxibri.app** | Standard | `580 pt` default width | `adaptive_inset = 20 pt`; full single-row voice/composer chrome; balanced `<= 72%` / `<= 92%` bubble widths. |
| **Fluxibri.app** | Wide / Fullscreen | `>= 900 pt` (verified at `1440 × 900 pt`) | Content column capped at `MAX_CONTENT_WIDTH = 820 pt` and centered; energy bar reveals full fleet + `Burst ready` status; rich telemetry lines expand cleanly. |
| **GitHub Pages** | Mobile / Compact | `<= 44.9375em` (~`719 px`; reflow-safe to `320 px`) | Hero padding `1.7rem 1.3rem`; 2-up action pills; card padding `1.25rem 1.3rem`; single-column grids; pointer effects disabled on `@media (hover: none)`. |
| **GitHub Pages** | Tablet / Medium | `<= 76.234375em` (~`1219 px`) | `.fx-stats` / `.fx-kpi-strip` collapse from 4 columns to 2; MkDocs drawer navigation active. |
| **GitHub Pages** | Desktop / Large | `> 76.234375em` (max shell `74rem`) | 4-column stat/KPI strips, multi-column `auto-fit` card grids, sticky tabs & right-hand TOC. |

### 6.2 Motion & Performance Budget
- **Durations:** Use only `140 ms` (`fast_ms`), `220 ms` (`base_ms`), and `1600 ms` (`pulse_ms`) from [design/tokens.json](design/tokens.json).
- **Web ([docs/assets/javascripts/fluxibri-fx.js](docs/assets/javascripts/fluxibri-fx.js)):** Single delegated `requestAnimationFrame`-throttled pointer listener active only for `(hover: hover) and (pointer: fine)`; mutates CSS custom properties driving compositor-only `transform`/`opacity`. **Forbidden:** `backdrop-filter`, CSS blur filters, `will-change`, and endless ambient keyframes.
- **AppKit:** **Zero idle timers.** Active animation loops (`ActivityCard` 200 ms tick) stop immediately when hidden, minimized, occluded, or idle.

### 6.3 Accessibility & Contrast
- **WCAG AA in Light & Dark:** Minimum `4.5:1` for body/captions and `3:1` for large text/UI borders. Core interactive colors exceed AA: `link_color()` achieves `>= 6.8:1` (Light) and `>= 7.3:1` (Dark); primary pills achieve `>= 6.5:1`.
- **Reduced Motion:** `@media (prefers-reduced-motion: reduce)` on Web and `reduce_motion()` (`accessibilityDisplayShouldReduceMotion`) in AppKit disable transitions, tilt/lift transforms, ripples, and gradient rotation completely.
- **macOS Display Preferences:** `reduce_transparency()` renders crisp opaque fills without glass gradients; `increase_contrast()` thickens borders (`1.6–1.8 pt`) and switches hairlines to high-contrast ink/paper rims.
- **Keyboard & Assistive Tech:** Distinct `:focus-visible` outlines (`2px` `--fx-focus-ring` + `5px` `--fx-focus-halo`) on Web; `description()` accessibility labels, hover tooltips for truncated text, and standard macOS shortcuts (`Cmd-W`, `Cmd-O`, `Shift-Cmd-C`, arrow keys on tabs) in AppKit.
- **Display Language:** All shipped UI labels and documentation are English (`make strings` enforced); household language belongs strictly inside model prompts and spoken persona output.

---

## 7. Mandatory Visual Verification Protocol

Compilation and unit tests alone do **not** verify UI quality. Every UI, layout, or CSS change MUST complete a before/after visual inspection loop before claiming done.

### 7.1 Native macOS App (`Fluxibri.app`)
1. **Render offscreen snapshots** covering Light + Dark and narrow (`456 pt`), standard (`580 pt`), and wide (`1440 pt`) viewports via [app/src/layout_check.rs](app/src/layout_check.rs):
   ```bash
   cargo run --manifest-path app/Cargo.toml -- --check-layout /tmp/fluxibri-layout-check
   ```
   This asserts `fit_button()`, `fit_label()`, non-overlap, and column bounds across Ask, Voice, Ask Progress (`turn_budget`), Models & Benchmarks (all 3 tabs), System Overview, Network Settings, Dossiers & Swarm, Photo Booth, Receipts, and 3D cards, and writes PNG screenshots to the target directory.
2. **Inspect the actual PNG files** (Light & Dark, narrow & wide) directly with an image reader (`read_file`), verifying:
   - **Alignment:** Consistent left/right edges, `ControlRow` baseline alignment, centered column at `1440 pt`.
   - **Whitespace:** Even card padding, balanced vertical rhythm, zero cramped rows or awkward empty voids.
   - **Hierarchy:** Clear distinction between window title, section headings, primary CTA, body prose, and tabular telemetry.
   - **Contrast & Adaptation:** Legible Light (Aqua) and Dark (DarkAqua) text/borders, zero clipped labels or colliding badges at `456 pt`.
3. **Fix defects automatically:** If any alignment, spacing, clipping, hierarchy, or contrast flaw appears, fix the root cause in code, re-run `--check-layout`, and re-inspect the updated PNGs until clean.

### 7.2 GitHub Pages & Documentation Site (`docs/assets/`, `docs/`, `README.md`)
1. Regenerate tokens if [design/tokens.json](design/tokens.json) changed (`make theme`) and verify `make theme-check links`.
2. Build or serve locally (`mkdocs build --strict` / `mkdocs serve` when available) and inspect rendered pages in Light (`default`) and Dark (`slate`) schemes across mobile (`375 px`), tablet (`820 px`), and desktop (`1280 px+`) viewports, plus `prefers-reduced-motion: reduce`.
3. Verify zero horizontal page overflow, scrollable wide tables, clean 2-up mobile action button wrapping, intact focus rings, and AA contrast; fix any visual defect before completing the task.

### 7.3 Final Automated Verification Gate
Run before every commit:
```bash
make theme-check strings links ports
git diff --check
```
When `app/` files changed, also run:
```bash
cargo clippy --manifest-path app/Cargo.toml -- -D warnings
cargo test --manifest-path app/Cargo.toml
cargo run --manifest-path app/Cargo.toml -- --check-layout /tmp/fluxibri-layout-check
```
