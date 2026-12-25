# Pixel-Art Worker

Loopback image worker for pixel-art assets on `:8096` (`pixelart-xpixel`).

- Speaks the same image API as `apple-image`:
  `/v1/images/generations`, `/v1/images/edits`, and `/v1/images/sprite-sheet`,
  plus capability discovery on `GET /v1/models` and `GET /healthz`.
- Accepts extension fields: `palette` (`0` = lossless true colour, or
  `2–256` colours, default `32`), `target` (`WxH` from `256` to `5120`,
  multiples of `16`, default `4096x4096`), `cutout` (boolean),
  `cutout_strategy` (`auto`, `border_flood`, `corner_flood`, `vision`, `segmenter`),
  `dehalo` (boolean; peels thin `1–6 px` white sticker halos while preserving
  thick badge frames), `dehalo_width` (`1–6`, default `2`),
  `include_soft_matte` (boolean; emits 1-channel 8-bit `layers.soft_matte`),
  `native_size` (`12–2048`; presets include `128`, `256`, `512`, `1000`,
  `1024`, `1536`, `2000`, `2048`), `target_native_grid` (`128–2048`),
  `max_native_grid` (`128–2048`), `variation` (`0–11`), `outline`
  (`1` = lineless, `2` = natural thin, `3` = crisp 1px dark), `pixel_perfect`,
  `quantizer` (`mediancut`, `maxcoverage`, `fastoctree`, `libimagequant`),
  `dither` (`none`, `ordered`, `smooth-gradients`, `rasterize`, `floyd-steinberg`),
  `palette_foreground` (boolean, default `true`),
  `binary_alpha` (boolean, default `true`; masks become hard `0/255` alpha for
  DTF without white halos), `include_legacy_cutout_alias` (boolean, default
  `true`; set `false` to emit the cutout only once under
  `data[0].layers.cutout.b64_json`), `require_cutout` (boolean; fail with
  `cutout_unavailable` when no mask/matting/segmenter/XPixel alpha source exists),
  `dpi` (integer 72–1200; adds PNG dpi metadata), an optional base64 `mask`,
  and the fixed `preset: "pxltshirt-print"`. The preset requires
  `/v1/images/edits` with a reference image, defaults to
  `target: "4000x4000"`, `palette: 32`, `binary_alpha: true`, `dpi: 300`,
  `outline: 1` (lineless), `dehalo: true`, `pixel_cleanup: true` (with
  `min_island_pixels: 2`, `min_hole_pixels: 2`), and
  `include_legacy_cutout_alias: false`, and chooses the largest exact native
  grid between 500 and 2048 without padding — or honours an explicit decoupled
  `target_native_grid` / `max_native_grid` (`128–2048`, for example `512` on
  `4096x4096` for exact `8×` DTF clusters from a `1536` or `2048` Stage-1
  composition). An RGBA reference uses its alpha channel as the cutout mask
  when no explicit `mask` is supplied; otherwise `--auto-matting` extracts the
  mask automatically on the server. Masks are snapped to the same native grid
  and upscaled with the same integer scale/padding as the image, so cutout
  edges stay on the pixel grid. Passing `outline: 2` or `3` explicitly draws a
  crisp 1-native-pixel silhouette outline; `pixel_cleanup` removes isolated
  1-pixel lint and fills pinholes. The preset returns a native-grid
  `render_settings.quality` report (bbox, margins, coverage, palette count,
  smallest DTF feature, island/hole counts, edge clipping) and additive
  `small_dtf_feature` / `motif_touches_edge` warnings. Both image workers
  advertise `print_profile_defaults` in capabilities.
  See [PxlTshirt print workflow](../../docs/pxltshirt-integration.md).
- **High-detail grid (`native_size > 96`):** XPixel's model-side limit is 96
  native pixels. For `native_size` `128–2048`, an edit reference or a
  configured renderer is snapped directly to the requested native grid,
  palette-locked, and enlarged with exact integer nearest-neighbour scaling.
  Responses carry `effective_native_size`, `native_grid`, and
  `render_settings` (`scale_factor`, `scaled_size`, `padding`, `canvas_size`,
  `crop_bbox`, `grid_snapped`, `source_grid`, `source_limited`, `preset`, `dpi`,
  `xpixel_used`, `target_native_grid`, `max_native_grid`, `cutout_source`,
  `dehalo`). Legacy or non-preset requests may also return `warnings`
  (`cutout_unavailable`, `source_limited`, `canvas_padding`). The print preset
  additionally reports `small_dtf_feature` and `motif_touches_edge` from the
  quality report, and records `pixel_cleanup_stats`, `outline_explicit`,
  `outline_applied` and `outline_pixels` in `render_settings`.
  The output canvas can be 4000–5120 px, but the real detail is the native
  grid: use a base render at least as large as `native_size` (for example a
  1536 px MFLUX composition snapped to `target_native_grid: 512` or `768` at
  `target: "4096x4096"`). If the source is smaller than the grid,
  `source_limited` is true (nearest scaling does not add detail).
- **Edits at `native_size` 12–96** use the installed XPixel MLX renderer
  (`--xpixel`, auto-detected in `.venv/bin/xpixel`) to transform the supplied
  reference into a native 1× sprite. `--xpixel-bits 4|8`,
  `--xpixel-lora-scale`, `--xpixel-lora`, and `--xpixel-local-files-only` are
  configurable; the default keeps local files only for offline safety.
- **Cutout layers:** with `cutout=true` (or an explicit `mask`, `--auto-matting`,
  or `--segmenter` CLI), the primary `data[0].b64_json` stays an opaque RGB PNG
  on the target canvas while the 4-channel RGBA cutout is emitted under
  `data[0].layers.cutout.b64_json` (plus optional 1-channel
  `data[0].layers.soft_matte.b64_json` when `include_soft_matte: true`, and
  legacy `data[0].cutout_b64_json` while `include_legacy_cutout_alias` is true).
- **RGBA crop metadata:** trimmed XPixel-cutout responses include top-level
  `crop_bbox: [x0, y0, x1, y1]` and `canvas_size: [w, h]`, plus the same
  fields in `render_settings`, so callers can place the cutout relative to the
  full RGB canvas.
- **Palette lock and smooth-gradient dithering:** `palette_foreground=true`
  computes the palette from the cutout/alpha foreground instead of letting a
  flat background consume palette entries. `palette=0` skips quantization for
  lossless output. Dithering defaults to `none` to keep pixel-art edges crisp;
  `dither: "smooth-gradients"` applies ordered Bayer dithering strictly inside
  broad continuous-tone spans (such as twilight skies) with a 2-cell hard-edge
  guard band so flat fills, outlines, and badge rims remain un-dithered.
- **No black letterbox bars:** `nearest_upscale_to_canvas` fills opaque RGB
  padding with the median border colour and keeps RGBA padding transparent;
  `render_settings` reports the integer `scale_factor`, scaled size and exact
  padding. Exact integer multiples produce no padding.
- **XPixel limits:** XPixel caps the requested long side at 96 and also limits
  the grid area; requests at 96 may therefore return a smaller actual native
  grid. The response reports the actual `effective_native_size` and
  `native_grid`.
- **Structured errors:** validation failures return HTTP 400 with
  `error.code` (for example `invalid_outline`, `invalid_target`,
  `invalid_reference`, `print_grid_unavailable`, `model_unavailable`) and
  `X-Fluxibri-Error-Code`. Backend failures return structured JSON with a
  stable code such as `oom_killed`, `timeout`, `segmenter_failed`,
  `gradient_fallback_ambiguous`, `empty_alpha_mask`, or `reply_too_large`,
  plus `stage` and a bounded `detail`.
- **Built-in auto-matting, segmenter, and fallback:** `--auto-matting` (enabled
  by default in `start.sh` and the LaunchAgent) tries a deterministic
  4-connected uniform-perimeter flood-fill fast path (`border_flood`) first and
  falls back to native macOS 14+ Apple Vision GPU foreground matting (`vision`,
  `workers/vision_matte.swift`) for non-uniform backgrounds. You can also
  configure a custom external segmenter with `--segmenter {input} {output}`;
  `--gradient-fallback` remains available for XPixel outputs with empty/opaque
  alpha.
- **Memory release before heavy diffusion renders:** when launching XPixel
  (`native_size <= 96`) or an external `--renderer` subprocess, the worker
  posts to `http://127.0.0.1:8090/_fluxibri/unload` and
  `http://127.0.0.1:8094/_fluxibri/unload` first so three large MLX heaps do
  not stack in unified memory. Pure-Pillow high-detail reference snaps
  (including `pxltshirt-print`) skip peer eviction so warm vision and Stage-1
  image workers remain resident across multi-design batches.
- **Capability discovery:** `GET /healthz` and `GET /v1/models` declare
  `capability`, `operations`, `pipeline`, and `capabilities` (`xpixel`,
  `xpixel_bits`, `renderer`, `sdxl`, `auto_matting`, `vision_matting`,
  `decoupled_native_grid`, `dehalo`, `cutout`, `cutout_sources`,
  `cutout_strategies`, `layers`, `palette_range`, `quantizers`, `dither_modes`,
  `target_range`, `native_size_range`, `native_size_presets`,
  `xpixel_native_size_range`, `high_detail_grid`, `variation_range`, `max_edge`,
  `binary_alpha`, `cutout_bbox`, `scale_factor`, `memory_release`,
  `print_profile_defaults`, `pixel_cleanup`, `quality_report`, `outline_modes`,
  `max_request_bytes`, `max_reference_edge`) so consumers can discover features
  instead of guessing.
- **License boundary:** XPixel code and the FLUX.2 base are Apache-2.0;
  trained LoRA/quantized weights are CC BY-SA 4.0. Keep attribution with the
  deployment and review share-alike obligations before redistributing weights.

Prepare once:

```sh
workers/pixelart/start.sh prepare
```

Start:

```sh
workers/pixelart/start.sh
```

The worker stays behind Powergate on `:8096`; never point clients directly at
it. Set `FLUXIBRI_IMAGE_TIMEOUT`, `FLUXIBRI_IMAGE_MAX_REPLY_BYTES`,
`FLUXIBRI_IMAGE_MAX_REFERENCE_BYTES`, `FLUXIBRI_PIXELART_MAX_TARGET_EDGE`,
`FLUXIBRI_PIXELART_MAX_EDGE`, `FLUXIBRI_PIXELART_MAX_REQUEST_BYTES`,
`FLUXIBRI_XPIXEL_BITS`, or `FLUXIBRI_ON_DEMAND_START_TIMEOUT` in the launcher
environment when larger slow prints need longer limits; keep the Powergate
channel timeout above the worker render deadline.
