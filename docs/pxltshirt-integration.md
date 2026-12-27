---
title: PxlTshirt print workflow and integration feedback
description: "Print-ready pixel-art pipeline for PxlTshirt: Stage-1 background keying, built-in server-side matting, decoupled target_native_grid, gradient-scoped dithering, and DTF checks."
updated: 2026-12-25
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Integration</div>

# PxlTshirt print workflow and integration feedback

Print-ready pixel-art pipeline for PxlTshirt: Stage-1 background keying, built-in server-side matting, decoupled target_native_grid, gradient-scoped dithering, and DTF checks.

</div>

This page is the implementation brief and contract reference for the PxlTshirt
team. It describes the stable two-stage Fluxibri workflow (`image:flux2-klein-4b`
followed by `image:pixelart` with `preset: "pxltshirt-print"`), server-side
foreground matting, decoupled chunky DTF grids, gradient-scoped dithering, and
the print-quality gates that matter in production. Fluxibri remains the
admission and routing authority; the client owns the user interface, slogan and
brutalist stamp lockup composition, garment preview, and final order upload.

## Executive summary

- **Stage 1 (`image:flux2-klein-4b`) supports negative prompts, CFG/step overrides, reference isolation, and deterministic studio background keying.**
  Pass `negative_prompt`, `guidance`, `steps`, and `background` (`"chroma"` /
  `"#E0B400"`, `"transparent"`, `"white"`, `"neutral"`, or any `"#RRGGBB"`). On
  `POST /v1/images/edits`, setting `background` or `isolate_reference: true`
  strips noisy sky/water backgrounds from the customer reference photo *before*
  MFLUX conditioning so input-photo colours do not bleed into Stage 1's outer
  studio backdrop, and re-keys drifted corner colours to the exact requested key
  colour (`perimeterUniformity: 1.000`) or transparent RGBA.
- **Stage 2 (`preset: "pxltshirt-print"`) includes built-in server-side GPU + flood-fill matting (`--auto-matting`).**
  Clients no longer need fragile CPU `BEN2-ONNX` masks. When no explicit `mask`
  or RGBA alpha is supplied, the pixel-art worker runs a 4-connected
  uniform-border flood-fill fast path (`border_flood` — preserving boat water
  bases and crisp white rounded badge frames intact) and falls back to macOS
  Apple Vision Neural-Engine/GPU matting (`vision`,
  `VNGenerateForegroundInstanceMaskRequest`) or an operator-configured
  `--segmenter` (such as MIT-licensed BiRefNet-HR) on non-uniform scenes.
- **Decouple high-res Stage-1 detail from chunky DTF pixel grids with `target_native_grid` or `max_native_grid`.**
  Feed a `1536×1536` or `2048×2048` Stage-1 composition while snapping to
  `target_native_grid: 512` at `target: "4096x4096"` (exact `8×` integer scale,
  `8 px` DTF clusters) or `target_native_grid: 640` / `768` at
  `target: "3840x3840"` (`6×` / `5×`), or pass `max_native_grid: 768` to pick
  the largest exact divisor automatically.
- **Eliminate sky banding without noisy sprites via `dither: "smooth-gradients"`.**
  Scopes ordered Bayer dithering strictly to large smooth low-frequency
  gradients (twilight skies, sunsets) with a 2-cell hard-edge guard band, while
  keeping flat clusters, badge rims, and hard silhouettes 100% un-dithered.
- **Optional `dehalo: true` and `include_soft_matte: true`.**
  `dehalo: true` (`dehalo_width: 1..6`) peels thin white die-cut sticker halos
  around coloured/dark motifs while leaving wide structural white badge frames
  intact; `include_soft_matte: true` emits a 1-channel 8-bit `layers.soft_matte`
  alongside binary `0/255` `layers.cutout`.

## Stable request contracts

### Stage 1 — Base illustration or photo-conditioned edit (`image:flux2-klein-4b`)

```json
{
  "model": "image:flux2-klein-4b",
  "prompt": "Isolated on a solid flat marigold studio background, retro harbour trawler emblem, bold flat colours, crisp silhouette",
  "negative_prompt": "white sticker outline, die-cut border, drop shadow, split background, text, watermark",
  "width": 1536,
  "height": 1536,
  "steps": 4,
  "guidance": 3.5,
  "background": "#E0B400",
  "isolate_reference": true,
  "dehalo": true,
  "image": "<optional base64 PNG/JPEG customer photo for /v1/images/edits>"
}
```

| Field | Behaviour |
|---|---|
| `negative_prompt` | Optional string (up to 4000 chars) passed to MFLUX `--negative-prompt`. |
| `steps`, `guidance` | Optional per-request overrides (`steps` 1–50, `guidance` 0.0–30.0). |
| `isolate_reference` | On `/v1/images/edits`, isolates the input photo's foreground subject onto the requested studio key (or neutral grey `#D8D8D8`) before MFLUX runs, preventing input sky/water palette leakage into Stage 1 corners. Defaults to `true` when `background` is set. |
| `background` | `"chroma"` / `"marigold"` (`#E0B400`), `"transparent"` (returns RGBA PNG with soft alpha), `"white"`, `"neutral"`, `"chroma-green"`, `"chroma-magenta"`, or `"#RRGGBB"`. Normalizes outer background pixels after MFLUX finishes. |
| `include_soft_matte` | Optional boolean. When background keying succeeds, adds `data[0].layers.cutout` (RGBA with the motif-silhouette mask) and `data[0].layers.soft_matte` (continuous 1-channel L PNG). `background: "transparent"` always includes both layers. |
| `dehalo`, `dehalo_width` | Optional boolean + integer (`1–6`, default `2`) peeling thin white die-cut sticker halos around non-white motifs. |
| `preset` | Optional `"pxltshirt-print"`. Appends the shared positive-only print art direction once, defaults `background` to `#E0B400` and `dehalo` to `true` when omitted, and reports `render_settings.prompt_direction_added` / `prompt_warnings`. |

Stage 1 prompt warnings are additive and actionable: `print_prompt_lettering`
flags lettering/caption/logo words that FLUX.2 can bake as ghost text,
`print_prompt_frame` flags frame/outline words that survive matting as a
doubled rim, and `print_negative_prompt_ignored` notes that FLUX.2 has no
negative-prompt branch (the preset relies on positive art direction instead).
Capabilities (`/healthz`, `/v1/models`) advertise `presets`,
`supports_print_preset` and `print_profile_defaults`.

Stage 1 can therefore emit an RGBA soft mask directly: use
`background: "transparent"` (or `background: "#RRGGBB"` plus
`include_soft_matte: true`). The mask is cut at the motif silhouette via the
same `border_flood` / `corner_flood` / `vision` matting chain as Stage 2, not at
a rectangular frame. If no separable foreground exists (for example a full-bleed
landscape), Fluxibri does not silently fabricate a mask: `render_settings`
reports `background_keyed: false`, `background_fallback`, and the response
includes a `background_key_fallback` warning while returning the raw render.
`corner_flood` also recovers near-uniform light corner remnants on scenes whose
full perimeter is not uniform, such as a landscape horizon touching two edges.

Responses include `render_settings` (`steps`, `guidance`, `negative_prompt_used`,
`reference_isolated`, `reference_isolation_source`, `raw_corner_rgb`,
`raw_perimeter_uniformity`, `background`, `background_keyed`,
`background_source`, `dehalo`, `include_soft_matte`, `layers`).

### Stage 2 — Print pixel-art & cutout stage (`image:pixelart`, `pxltshirt-print`)

```json
{
  "model": "image:pixelart",
  "prompt": "print-ready pixel-art emblem",
  "width": 1536,
  "height": 1536,
  "preset": "pxltshirt-print",
  "target": "4096x4096",
  "target_native_grid": 512,
  "dither": "smooth-gradients",
  "dehalo": true,
  "include_soft_matte": true,
  "image": "<base64 PNG/JPEG Stage-1 render>"
}
```

- `width` and `height` describe the Stage-1 reference dimensions (multiples of
  16 from 256 to 4096).
- `target` defaults to `"4000x4000"` under the preset (`"4096x4096"` or
  `"3840x3840"` recommended when pairing with `512`, `640`, `768`, or `1024`
  native grids). Must be a `WxH` multiple of 16 from 256 to 5120 matching the
  reference aspect.
- **Native grid selection under `pxltshirt-print`:**
  - Default (neither grid knob sent): chooses the largest exact divisor of
    `target` between `500` and `2048` not exceeding the Stage-1 reference size
    (`1000` for `4000x4000`, `1024` for `4096x4096` from a `1024`/`1536` base).
  - `target_native_grid` (`128–2048`): pins an exact integer divisor of `target`
    independent of higher Stage-1 resolution — for example:
    - `target: "4096x4096"` + `target_native_grid: 512` → exact `8×` scale (`8 px` clusters, zero padding) from a `1024`, `1536`, or `2048` Stage-1 image.
    - `target: "3840x3840"` + `target_native_grid: 640` (`6×`) or `768` (`5×`).
    - `target: "4000x4000"` + `target_native_grid: 500` (`8×`) or `800` (`5×`).
  - `max_native_grid` (`128–2048`): automatically picks the largest exact
    divisor `<= max_native_grid` (e.g. `max_native_grid: 768` picks `512` on
    `4096x4096`, `768` on `3840x3840`, and `500` on `4000x4000`).
  - Sending raw `native_size` with `preset: "pxltshirt-print"` remains rejected
    with `400 invalid_preset`; use `target_native_grid` or `max_native_grid`.
- **Cutout resolution priority (`cutout_source`):**
  1. Explicit `mask` (`"mask"`)
  2. Transparent RGBA `image` alpha (`"reference_alpha"`)
  3. Uniform-perimeter 4-connected flood-fill (`"border_flood"`, when server
     `--auto-matting` is enabled and perimeter uniformity `>= 0.92`)
  4. Light-corner 4-connected flood-fill (`"corner_flood"`, when the four
     corner patches agree within tolerance even if a horizon or subject touches
     the perimeter; strips light-gray corner remnants)
  5. Configured external `--segmenter` (`"segmenter"`, e.g. BiRefNet-HR)
  6. macOS 14+ Apple Vision GPU/ANE foreground instance mask (`"vision"`)
  You can force a specific mode via `cutout_strategy`: `"auto"` (default),
  `"border_flood"`, `"corner_flood"`, `"vision"`, or `"segmenter"`.
- **Dithering (`dither`):** `"none"` (default), `"smooth-gradients"` (aliases
  `"gradient-ordered"`, `"gradient-bayer"` — gentle ordered Bayer dithering
  restricted to smooth continuous gradients away from hard edges), `"ordered"`,
  `"rasterize"`, or `"floyd-steinberg"`.
- **Outline and cleanup defaults under `pxltshirt-print`:** `outline` defaults
  to `1` (lineless) so Stage-1 artwork keeps its own silhouette and no doubled
  dark rim appears. Passing `outline: 2` or `3` explicitly draws a crisp
  1-native-pixel silhouette outline on the grid-snap path (and reports
  `outline_explicit: true`, `outline_applied: true`, `outline_pixels`).
  `pixel_cleanup` defaults to `true` and removes isolated 1-pixel mask lint
  (`min_island_pixels: 2`) while filling 1-pixel pinholes
  (`min_hole_pixels: 2`); both thresholds accept `1–64`. Linked thin lines and
  intentionally larger holes stay intact, and cleanup runs on the native grid
  so cost never scales with the delivery canvas.
- **Print quality report (`render_settings.quality`):** evaluated on the
  native grid before upscaling. It reports `native_grid`, `scale_factor`,
  `foreground_pixels`, `coverage`, `palette_colors_used`, `bbox_native`,
  `bbox_final`, `margins_final_px`, `touches_edge`, `island_count`,
  `smallest_island_pixels`, `hole_count`, `smallest_hole_pixels`,
  `smallest_feature_final_px`, `min_feature_area_final_px2` and
  `dtf_min_feature_met` (`>= 64` final px², i.e. an `8 px` feature).
  `warnings` gains `small_dtf_feature` when the smallest cluster is below that
  target and `motif_touches_edge` when the motif reaches the canvas border.
  `render_settings` also reports `pixel_cleanup_stats` and the applied
  `outline` state.

### Response

On success the response contains:

| Field | Meaning |
|---|---|
| `preset` | `"pxltshirt-print"` |
| `data[0].b64_json` | Opaque RGB PNG of the full target canvas, 300 dpi PNG metadata |
| `data[0].layers.cutout.b64_json` | RGBA cutout PNG with binary `0/255` alpha snapped to the pixel grid and 300 dpi metadata |
| `data[0].layers.soft_matte.b64_json` | Optional 1-channel 8-bit continuous alpha matte PNG when `include_soft_matte: true` (or Stage 1 `background: "transparent"`) |
| `effective_native_size`, `native_grid` | Actual pixel-art detail grid, never the canvas size alone |
| `render_settings.cutout_source` | `"mask"`, `"reference_alpha"`, `"border_flood"`, `"corner_flood"`, `"vision"`, or `"segmenter"` |
| `render_settings.target_native_grid`, `max_native_grid` | Requested decoupled print grid constraints |
| `render_settings.scale_factor`, `scaled_size`, `padding` | Exact integer scale and any letterbox padding; the preset produces zero padding |
| `render_settings.source_grid`, `source_limited` | Reference/base size before snapping and whether the source limited detail |
| `render_settings.dither`, `dehalo`, `dpi`, `preset` | Applied print post-processing settings |
| `render_settings.quality` | Native-grid print metrics (bbox, margins, coverage, palette count, DTF minimum feature, island/hole counts, edge clipping) |
| `render_settings.pixel_cleanup`, `pixel_cleanup_stats`, `outline_explicit`, `outline_applied`, `outline_pixels` | Applied mask cleanup and explicit outline diagnostics |
| `crop_bbox`, `canvas_size` | Visible cutout bounds inside the full canvas |

### Errors and refusals the client must handle

| Kind | Code | Client action |
|---|---|---|
| Gate refusal `503`/`429` | `insufficient_surplus`, `background_wait`, `power_busy`, `capacity`, `model_loading`, `context_unavailable` | Queue/defer with `Retry-After`; `model_loading` is a bounded cold-start wait, not an unreachable worker |
| Request `400` | `invalid_preset`, `invalid_dpi`, `invalid_reference`, `invalid_mask`, `invalid_target_native_grid` | Fix the request; do not retry hot |
| Request `400` | `cutout_unavailable` | Returned only when `--auto-matting` and `--segmenter` are both disabled and no `mask`/RGBA alpha was sent, or when the chosen `cutout_strategy` found no foreground |
| Request `400` | `print_grid_unavailable` | Match target aspect to reference or pick one of the `valid_grids` listed in `error.detail` |
| Render `4xx`/`5xx` | `reply_too_large`, `empty_alpha_mask`, `gradient_fallback_ambiguous`, `segmenter_failed`, `oom_killed`, `timeout` | Show an explicit retry/change-knob message |

## Recommended PxlTshirt implementation

### 1. Base illustration (`1024–1536 px`)

1. Poll `/power` on Powergate and respect the `image` capability verdict.
2. Call `POST /v1/images/generations` or `POST /v1/images/edits` with
   `model: "image:flux2-klein-4b"`, `width`/`height` `1024` or `1536`,
   `preset: "pxltshirt-print"` (which supplies the flat marigold `#E0B400`
   backdrop, positive art direction and dehalo default), or pass
   `background: "#E0B400"` explicitly. On FLUX.2 do not rely on
   `negative_prompt`; check the returned `prompt_warnings` and rewrite
   lettering/frame terms instead.
3. On photo edits, leave `isolate_reference: true` enabled so harbour water or
   twilight sky backgrounds are stripped on Apple Vision ANE/GPU before MFLUX
   conditioning.
4. Keep typography and brutalist stamp bars in the PxlTshirt vector/canvas
   compositor so 1–3 word slogans stay razor-sharp, and never pass words that
   describe lettering (such as "text" or "logo") into the Stage-1 prompt: on
   FLUX.2 those can produce faint baked-in ghost lettering that collides with
   the crisp compositor caption. Ask for one centered illustration on a flat
   uniform backdrop instead. Keep dark border/frame strokes out of the artwork
   prompt as well — a baked frame is preserved by every matte and looks like a
   doubled outline; use Stage 2 `outline: 1` only if the worker supports it.

### 2. Pixel-art print stage (`pxltshirt-print`)

1. Send the Stage-1 PNG directly to `POST /v1/images/edits` with
   `model: "image:pixelart"` and `preset: "pxltshirt-print"`. You do **not**
   need to run client-side `BEN2-ONNX` first; the server's `border_flood` +
   `vision` matting pipeline extracts `layers.cutout` natively and reports
   `render_settings.cutout_source`.
2. For chunky retro readability and DTF transfer durability (`>= 8 px` minimum
   feature clusters at `4096×4096`), pass `target: "4096x4096"` with
   `target_native_grid: 512` (or `max_native_grid: 768`). For finer `4 px`
   clusters, omit `target_native_grid` (`1024` grid on `4096×4096`).
3. Keep the lineless default (`outline: 1`); request `outline: 2` or `3` only
   when the design intentionally needs a crisp pixel silhouette rim. Enable
   `dither: "smooth-gradients"` for scenic/sky badges. `dehalo` and
   `pixel_cleanup` default to `true` under the preset; disable either
   explicitly if a design relies on thin white rims or single-pixel detail.
4. Inspect `render_settings.quality` before upload; reject
   `dtf_min_feature_met: false` or `touches_edge: true` for cut transfers.

### 3. Validate before upload

Accept the result only when all checks pass:

- HTTP 200, `preset == "pxltshirt-print"`, no `warnings` (`source_limited`,
  `canvas_padding`, `cutout_unavailable`, `small_dtf_feature`,
  `motif_touches_edge`);
- `data[0].layers.cutout` exists, is RGBA, and has binary `0/255` alpha;
- `render_settings.padding == [0, 0, 0, 0]` and `source_limited is False`;
- `render_settings.scale_factor >= 4` (`8` recommended for chunky retro prints);
- `render_settings.quality.dtf_min_feature_met is True`,
  `render_settings.quality.touches_edge is False`, and margins cover your
  transfer safe area;
- PNG dimensions equal `target` and PNG `dpi` is `300`.

### 4. Print-size calculation

DTF artwork is sized at the final print dimensions at 300 pixels per inch:

```text
pixel width  = print width in inches  × 300
pixel height = print height in inches × 300
```

- `4000 px` at 300 ppi = `13.33 in` (`33.9 cm`); `4096 px` = `13.65 in` (`34.7 cm`).
- Target maximum `5120 px` at 300 ppi = `17.07 in` (`43.4 cm`).

## Research & measurement notes (updated 2026-12-25)

- **Black Forest Labs, FLUX.2 [klein]** (<https://bfl.ai/models/flux-2-klein>):
  4B and 4B Base are Apache-2.0 (`~8.4–9.2 GB` VRAM); 9B variants use the FLUX
  Non-Commercial License. Keep commercial production on the 4B family.
- **Stage-1 photo-conditioning leakage fix (2026-12-25):** raw customer photos
  fed directly to `mflux-generate-flux2-edit` caused outer background drift into
  slate grey/blue or mauve regardless of prompt wording. Pre-isolating the
  reference subject via Apple Vision (`VNGenerateForegroundInstanceMaskRequest`,
  `~227 ms` warm on Apple Silicon ANE/GPU) plus post-render background keying
  guarantees `1.000` perimeter uniformity at the exact requested key colour.
- **Hybrid flood-fill + GPU Vision matting vs. CPU BEN2 (2026-12-25):** CPU
  `BEN2-ONNX` erased water bases (`25a9a01a`) and chewed holes in white badge
  rims (`906a3c22`). Prioritizing 4-connected uniform-perimeter flood-fill on
  studio-keyed Stage-1 outputs preserves internal motifs and white badge frames
  100% intact, while Apple Vision GPU matting (or MIT-licensed
  [BiRefNet](https://github.com/ZhengPeng7/BiRefNet) via `--segmenter`) handles
  complex non-uniform scenes without CC BY-NC restrictions
  ([RMBG-2.0](https://huggingface.co/briaai/RMBG-2.0) remains non-commercial
  without a separate BRIA agreement).
- **Sunrise Press DTF setup guide**
  (<https://sunrisepress.net/guides/dtf-transfer-file-setup>): requires 300 ppi
  transparent PNGs with binary `0/255` edges and warns against semi-transparent
  halos and sub-1pt lines — directly motivating `binary_alpha: true`,
  `dehalo: true`, and `target_native_grid: 512` (`8 px` clusters at `4096 px`).

## Acceptance checklist for the PxlTshirt client

- [ ] Stage 1 passes `background` (`"#E0B400"` or `"chroma"`), `negative_prompt`,
      and `isolate_reference: true` on photo edits.
- [ ] Stage 2 uses `POST /v1/images/edits` with `preset: "pxltshirt-print"`,
      `target_native_grid` (or `max_native_grid`) for chunky DTF cluster sizing,
      and `dither: "smooth-gradients"` when smooth sky/twilight gradients appear.
- [ ] Relies on server-side `layers.cutout` (`render_settings.cutout_source`)
      instead of CPU `BEN2-ONNX`, checking `capabilities.auto_matting` on `/healthz`.
- [ ] Validates zero padding, `source_limited == false`, binary `0/255` alpha,
      exact target dimensions, and 300-dpi PNG metadata before upload.
