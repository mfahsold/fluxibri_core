---
title: PxlTshirt print workflow and integration feedback
description: Print-ready pixel-art pipeline for PxlTshirt: the fixed print preset, mask and DTF requirements, current research and implementation guidance.
updated: 2026-12-23
---

# PxlTshirt print workflow and integration feedback

This page is the implementation brief and feedback for the PxlTshirt team. It
describes the stable Fluxibri contract, the recommended two-stage workflow,
the print-quality checks that matter, and the current research behind those
recommendations. Fluxibri remains the admission and routing authority; the
client owns the user interface, mask confirmation, composition with slogan or
mark, and the final order/upload step.

## Executive summary

- **Use the fixed `pxltshirt-print` preset** on
  `POST /v1/images/edits` with `model: "image:pixelart"`. The preset fills the
  production defaults, chooses the largest exact native grid from the
  reference and target, requires a mask/segmenter, and writes 300-dpi PNGs.
- **Generate the base at 1024–1536 px**, not at 4000 px. The base is an
  illustration stage; the pixel-art stage produces the print raster.
- **Provide a real foreground layer/mask.** If the reference PNG already
  carries a transparent background/alpha layer, send that RGBA image as
  `image`; the worker uses its alpha as the cutout mask automatically when
  no explicit `mask` is supplied. Otherwise send a real segmentation mask
  (semantic segmenter or user selection) as `mask`; avoid color-keying
  textured/gradient backgrounds because shadows and similar colours get
  removed. Masks are snapped to the same native grid as the image and
  upscaled with it, so alpha edges follow the pixel grid. `cutout_unavailable`
  is an explicit error, never a silent missing layer.
- **Treat the native grid as detail.** A 4000 px canvas with a 128 grid is
  still 128 px of detail. The preset picks 1000 px for a 1024/1536 px square
  base and 2000 px for a 2048 px base at a 4000 px target, with zero padding.
- **Check DTF print rules:** transparent PNG, 300 pixels per inch at the
  intended print size, crisp 0/255 cutout edges, no glows or soft shadows, and
  lines thick enough for the transfer process.
- **Do not AI-upscale pixel art.** Use exact integer nearest-neighbour
  scaling; disclose or reject any result where the base is smaller than the
  requested grid (`source_limited`).

## Stable request contract

Production request (all image content is base64 in the JSON body):

```json
{
  "model": "image:pixelart",
  "prompt": "print-ready pixel-art emblem",
  "width": 1024,
  "height": 1024,
  "preset": "pxltshirt-print",
  "target": "4000x4000",
  "image": "<base64 PNG/JPEG reference>",
  "mask": "<base64 PNG/JPEG foreground mask>"
}
```

- `width` and `height` describe the reference/base dimensions (multiples of 16
  from 256 to 4096). Keep them equal to the MFLUX result; for high-detail
  grids they are validation metadata, not the final print size.
- `target` defaults to `"4000x4000"` under the preset. It must be a `WxH`
  multiple of 16 from 256 to 5120, match the reference aspect, and allow an
  exact integer grid between 500 and 2048.
- `preset: "pxltshirt-print"` sets: `cutout: true`, `require_cutout: true`,
  `palette: 32`, `dither: "none"`, `quantizer: "mediancut"`,
  `binary_alpha: true`, `include_legacy_cutout_alias: false`, `dpi: 300`.
  It selects `native_size` automatically; sending `native_size` with the
  preset is rejected with `invalid_preset`.
- `mask` (or an RGBA reference with a transparent alpha layer) is required
  under the preset. A high-detail mask can be any PNG or JPEG grayscale
  image; it is snapped to the same native grid as the reference and upscaled
  with the same integer factor/padding as the artwork. When no mask is
  possible, configure a local `--segmenter` on the pixel-art worker and use
  the segmenter path, or omit the preset and use `require_cutout: true` to
  fail explicitly instead of receiving an RGB-only success.
- Optional explicit controls remain available for non-print uses and
  debugging (`native_size`, `palette`, `outline`, `variation`, `dither`,
  `quantizer`, `binary_alpha`, `dpi`). The preset is the only supported
  PxlTshirt production recipe; the advanced knobs are not required by the
  client.

### Response

On success the response contains:

| Field | Meaning |
|---|---|
| `preset` | `"pxltshirt-print"` |
| `data[0].b64_json` | Opaque RGB PNG of the full target canvas, 300 dpi PNG metadata |
| `data[0].layers.cutout.b64_json` | RGBA cutout PNG with binary `0/255` alpha and 300 dpi metadata |
| `data[0].layers.cutout` | `format: "png"`, `channels: 4` |
| `effective_native_size`, `native_grid` | Actual pixel-art detail grid, never the canvas size alone |
| `render_settings.scale_factor`, `scaled_size`, `padding` | Exact integer scale and any letterbox padding; the preset produces zero padding |
| `render_settings.source_grid`, `source_limited` | Reference/base size before snapping and whether the source limited detail |
| `render_settings.dpi`, `render_settings.preset` | Print metadata |
| `crop_bbox`, `canvas_size` | Visible cutout bounds inside the full canvas, if computed |
| `warnings` | Omitted on a clean preset response; legacy or non-preset calls may report `cutout_unavailable`, `source_limited` or `canvas_padding` |

`data[0].cutout_b64_json` is omitted when `include_legacy_cutout_alias` is
false, which is the preset default; use `data[0].layers.cutout` only.

### Errors and refusals the client must handle

| Kind | Code | Client action |
|---|---|---|
| Gate refusal `503`/`429` | `insufficient_surplus`, `background_wait`, `power_busy`, `capacity`, `model_loading`, `context_unavailable` | Queue/defer with `Retry-After`; `model_loading` is a bounded cold-start wait, not an unreachable worker |
| Request `400` | `invalid_preset`, `invalid_dpi`, `invalid_reference`, `invalid_mask` | Fix the request; do not retry hot |
| Request `400` | `cutout_unavailable` | Obtain/confirm a mask or configure a segmenter; do not upload an RGB-only result as a decal |
| Request `400` | `print_grid_unavailable` | Match the target aspect to the reference or choose a target that gives an exact grid; keep the base at least 1000 px for 4000 px prints |
| Render `4xx`/`5xx` | `reply_too_large`, `empty_alpha_mask`, `gradient_fallback_ambiguous`, `segmenter_failed`, `oom_killed`, `timeout` | Show an explicit retry/change-knob message; large prints should keep a bounded palette and no legacy alias |

## Recommended PxlTshirt implementation

### 1. Base illustration

1. Ask the gate for `/power` and use the image capability verdict; do not call
   workers directly.
2. Call `POST /v1/images/generations` with
   `model: "image:flux2-klein-4b"`, a prompt for a bold flat-colour subject
   with a clean silhouette and plain background, `width`/`height` 1024 or
   1536, and a stored seed.
3. Prompt for the illustration, not for tiny typography. Render the slogan and
   print mark separately in the client compositor so text stays sharp and
   controllable.
4. On the reference M2 Pro (16 GB), a 1024 px FLUX.2 Klein generation took
   about 50 s through the gate; 1536 px is the next quality step (about 116 s
   in the earlier benchmark). 2048 px is only for operators who accept the
   measured memory/swap cost. Do not request a 4000 px generative render on
   this workstation.
5. Let the gate's `503 model_loading` response enter the bounded loading retry
   path with visible “starting on demand” progress; do not treat it as a
   failed worker.

### 2. Foreground mask

- Prefer a user-confirmed foreground selection or a real segmenter for photos
  and complex backgrounds. Save the mask as grayscale PNG/JPEG at the base
  aspect ratio.
- For generated flat artwork on a uniform background, a clean background key
  is acceptable only if the edges are inspected; do not rely on a heuristic for
  hair, reflections, gradients or complex photos.
- Keep the mask binary for DTF (`binary_alpha: true`); the worker thresholds
  alpha to 0 or 255 so there are no semi-transparent halos.
- The worker can trim/place using `crop_bbox`; keep `canvas_size` with the
  asset so the client can position the cutout on the garment exactly.

### 3. Pixel-art print stage

Call the gate with the preset request above:

- `width`/`height` = the base dimensions.
- `image` = the base PNG/JPEG (≤ 4096 px per side, ≤ 16 MiB bytes).
- `mask` = the selected foreground mask.
- `target` = `"4000x4000"` for a square 4000 px print, or an exact matching
  print target such as `"4096x4096"`.
- No `native_size`: let the preset choose the exact grid. For a 1024 px square
  base and 4000 px target this is 1000×1000 (exact 4×); for 1536 px it is also
  1000×1000; for 2048 px it is 2000×2000 (exact 2×).

The pixel-art worker posts `/_fluxibri/unload` to the idle vision/FLUX
proxies before rendering, so the base image worker is evicted instead of
stacking MLX heaps. The gate still enforces energy and slot admission on both
stages.

### 4. Validate before upload

Accept the result only when all checks pass:

- HTTP 200, `preset == "pxltshirt-print"`, no `warnings`;
- `data[0].layers.cutout` exists and is RGBA;
- `render_settings.padding == [0, 0, 0, 0]`;
- `render_settings.source_limited is False`;
- `effective_native_size >= 500` (1000+ recommended for 4000 px prints);
- PNG dimensions equal `target` and PNG `dpi` is 300;
- `cutout` alpha is 0/255 with no white background box or soft halo;
- visual check at 1:1 and on a garment-colour mock-up, plus a small physical
  test transfer before a full order.

If a non-preset call is used, treat `warnings` as blocking for print output:
`source_limited` means the base lacked detail; `canvas_padding` means the
target was not an exact multiple; `cutout_unavailable` means no decal layer was
produced.

### 5. Print-size calculation

DTF artwork is sized at the final print dimensions at 300 pixels per inch:

```text
pixel width  = print width in inches  × 300
pixel height = print height in inches × 300
```

- 4000 px at 300 ppi = 13.33 in (33.9 cm) on the long edge.
- Target maximum 5120 px at 300 ppi = 17.07 in (43.4 cm).
- Common examples: 10 × 12 in = 3000 × 3600 px; 12 × 14 in = 3600 × 4200 px.
- If the ordered print is larger than the chosen pixels support at 300 ppi,
  increase `target` and supply a larger base/compatible grid; do not silently
  upscale a finished PNG.

## Research notes (checked 2026-12-23)

These sources informed the recommendations; measurements on this workstation
are Fluxibri evidence, while print-shop rules should be confirmed with the
actual printer/transfer supplier.

- **Black Forest Labs, FLUX.2 [klein]** —
  <https://bfl.ai/models/flux-2-klein>: the official table lists FLUX.2 [klein]
  4B and 4B Base under Apache 2.0 and the 9B variants under the FLUX
  Non-Commercial License, with 4B/4B Base VRAM around 8.4/9.2 GB. **Takeaway:**
  keep the production Mac base on the 4B family; avoid shipping 9B weights in a
  commercial workflow without checking the licence.
- **Sunrise Press, “How to set up artwork for DTF transfers”** (updated
  12 Nov 2026) — <https://sunrisepress.net/guides/dtf-transfer-file-setup>:
  asks for a transparent PNG at 300 ppi at the printed size, warns that
  semi-transparent edges, glows and shadows create fuzzy halos or boxes, says
  lines thinner than about 1 pt may not transfer cleanly, and recommends
  testing gradients and a garment mock-up. **Takeaway:** binary alpha, no
  glows/dither halos, line-weight checks and sample prints are launch gates,
  not polish.
- **TinyPNG Now, “PNG Upscaling Algorithms”** (updated 26 Jun 2026) —
  <https://www.tinypngnow.com/blog/ai-image-upscaling-guide/>: nearest-neighbour
  keeps hard edges and exact colours and is only appropriate for pixel art at
  whole-number scales such as 2×/4×; Lanczos is better for photos, logos and
  text; AI upscalers invent plausible detail that was not in the source.
  **Takeaway:** our exact integer nearest-neighbor path is correct for pixel
  art; never use AI enlargement to pretend a 128/512 grid has 4000 px detail.
- **BiRefNet** — <https://github.com/ZhengPeng7/BiRefNet>: MIT-licensed
  high-resolution dichotomous segmentation; BiRefNet_HR (Feb 2025) was trained
  at 2048×2048, and BiRefNet-V2 (Nov 2026) advertises native inference up to
  12160×12160 under MIT. The README states its released weights may be used
  commercially under MIT (the author notes this is not legal advice).
  **Takeaway:** BiRefNet-family models are the preferred open/commercial
  segmenter candidate for complex photo cutouts; verify checkpoint provenance
  and licence for the exact weights deployed.
- **BRIA RMBG-2.0 model card** — <https://huggingface.co/briaai/RMBG-2.0>:
  self-hosted weights are released under CC BY-NC 4.0 for non-commercial use;
  commercial self-hosting requires a BRIA agreement/API. **Takeaway:** do not
  bundle RMBG-2.0 weights into a commercial PxlTshirt deployment without a
  licence; BiRefNet is the safer open default to evaluate.
- **Fluxibri local measurements (2026-12-23, M2 Pro 16 GB):** FLUX.2 Klein 4B
  at 1024 px through the gate took 49.9 s (cold/on-demand path); pixel-art
  `1000 → 4000` post-processing took 0.31 s through the gate and about
  0.7–0.9 s with a binary cutout, producing small bounded replies. Earlier
  synthetic tests measured 0.74 s/2.94 MiB for 1000→4000 and 1.44 s/7.75 MiB
  for 2000→4000; 2048 px MFLUX was already measured with heavy swap in the
  Photo Booth benchmark. These are smoke/post-processing measurements, not a
  claim about printer colour or physical energy.

## Why the workflow is staged

- XPixel's edit model caps native grids at 96 px. It remains useful for small
  sprites, not for detailed 4000 px prints.
- A 4000 px direct MFLUX render on a 16 GB Mac is not a responsible default;
  the practical base is 1024–1536 px, with 2048 px an operator trade-off.
- A print canvas is only a delivery size. Real pixel-art detail is the native
  grid plus the base source. The preset makes that relationship explicit and
  refuses the two silent failure modes: a smaller source pretending to be
  detailed, and a cutout request returning an RGB-only result.
- The client still owns selection/mask confirmation, compositor typography,
  print-size layout and order upload. Keeping those outside the gate keeps
  Powergate small, auditable and fail-closed.

## Acceptance checklist for the PxlTshirt client

- [ ] Uses `POST /v1/images/edits` with `preset: "pxltshirt-print"` for print
      conversion; no `native_size` or legacy cutout alias sent.
- [ ] Base stage is 1024 or 1536 px and handles `model_loading`/energy refusals
      with visible waiting and bounded retry.
- [ ] Mask is required/confirmed; `cutout_unavailable` is shown as an
      actionable error.
- [ ] Response validation rejects `source_limited`, `canvas_padding`, missing
      RGBA cutout, wrong dimensions or missing 300-dpi metadata.
- [ ] Prints a calibration sample and checks line thickness, black/white halo,
      white box, fabric contrast and garment mock-up.
- [ ] Saves the seed, base, mask, preset response metadata and final DPI/size
      with the asset for reproducibility.
