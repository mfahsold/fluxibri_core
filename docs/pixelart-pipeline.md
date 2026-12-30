---
title: Media and 3D worker contracts
description: Generic Powergate-gated HTTP contracts for local image generation, pixel-art cutout pipelines, and isolated 3D rendering, with MFLUX, XPixel, and Sand3D as reference backends.
updated: 2026-12-27
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Contracts</div>

# Media and 3D worker contracts

Generic Powergate-gated HTTP contracts for local image generation, pixel-art cutout pipelines, and isolated 3D rendering, with MFLUX, XPixel, and Sand3D as reference backends.

</div>

Fluxibri separates **energy admission** (Powergate), **pipeline composition**
(`fluxibri/pipeline.py` and `fluxibri/image_runtime.py`), and **replaceable
local workers** (`workers/`). Clients address logical capability channels
through Powergate; the concrete runtimes below — **MFLUX** (Stage-1 images),
**XPixel** (semantic pixel-art edits), and **Sand3D/Blender** (3D rendering) —
are the current reference backends behind those open HTTP seams.

## 1. Generic media and vision contract (through Powergate)

External local consumers send media requests to Powergate
(`http://127.0.0.1:8091`), never directly to a worker port:

| Endpoint | Capability | Purpose |
|---|---|---|
| `POST /v1/chat/completions` | `vision` / `text` | Multimodal image analysis (`model: vision:<name>`) |
| `POST /v1/images/generations` | `image` | Text-to-image rendering (`model: image:<name>`) |
| `POST /v1/images/edits` | `image` | Image-to-image editing with base64 reference `image` |
| `POST /v1/images/sprite-sheet` | `image` | Sprite-sheet tiling and palette locking |
| `GET /power`, `GET /channels` | gate | Live energy verdicts and advertised models per channel |

- **Admission & retries:** Powergate reserves the worker's physical
  `host_group` against concurrent inference and returns `503` (energy
  unavailable or `model_loading`) or `429` (slot busy) with `Retry-After`.
  Consumers defer and retry instead of falling back to hosted APIs.
- **Request validation (`fluxibri/image_runtime.py`):** Validates core fields
  (`prompt`, `model`, `width`, `height`, `seed`, `image`), Stage-1 controls
  (`negative_prompt`, `steps` 1–50, `guidance` 0.0–30.0, `background` presets
  or `#RRGGBB`, `isolate_reference`), and pixel-art controls (`palette` 0 or
  2–256, `target` up to 5120, `cutout`, `cutout_strategy`, `dehalo`,
  `dehalo_width`, `include_soft_matte`, `native_size` / `target_native_grid` /
  `max_native_grid` 12–2048, `outline`, `pixel_perfect`, `variation`,
  `quantizer`, `dither` incl. `smooth-gradients`, `palette_foreground`,
  `binary_alpha`, `include_legacy_cutout_alias`, `require_cutout`, `dpi`,
  `pixel_cleanup`, `min_island_pixels`, `min_hole_pixels`, and
  `preset: "pxltshirt-print"`). Bounded worker extensions (`mask`, `frames`,
  `cols`, `rows`, `padding`) pass through unchanged.
- **Dimensions & outline rules:** Use `width` and `height` (or `target` for
  pixel-art delivery canvases) — never OpenAI's `size` string (rejected with
  HTTP `400`). `outline` accepts `1` (lineless), `2` (natural thin), or `3`
  (crisp 1 px dark); other values return `400 invalid_outline`.

### Reference Stage-1 image backend: MFLUX (`:8094`)

`workers/apple-image/server.py` is the current Apple Silicon reference backend
wrapping MFLUX (`flux2-klein-4b`, Q4 MLX) behind `fluxibri-on-demand` so weights
unload after each idle window:

- Maps `steps` (`1–50`), `guidance` (`0.0–30.0`), and `negative_prompt`
  directly to MFLUX flags (CFG models only; FLUX.2 is positive-only).
- Supports `preset: "pxltshirt-print"` (positive-only print direction,
  `background: "#E0B400"`, `dehalo: true`, additive `prompt_warnings` for
  lettering/frame terms, and capability flags on `/healthz`).
- Performs reference isolation (`isolate_reference: true`, automatic when
  `background` is set) and post-render background keying (`chroma`,
  `transparent`, `white`, `neutral`, or `#RRGGBB`, plus optional `dehalo`) via
  `fluxibri/matting.py` (border flood-fill or macOS 14+ Apple Vision GPU
  matting via `workers/vision_matte.swift`).

See [Run the optional Mac image worker](operations.md#run-the-optional-mac-image-worker).

## 2. Pixel-art worker and cutout-layer contract

`workers/pixelart/server.py` (`:8096`) implements the pixel-art HTTP seam by
pairing any pluggable `--renderer` edit command (currently **XPixel** MLX 4-bit
on FLUX.2-klein-4B via `workers/pixelart/start.sh`) with the deterministic
`pixelart` post-processing pipeline in `fluxibri/pixelart.py`:

```text
Base / XPixel renderer ──► server matting & dehalo ──► mask cleanup + outline ──► palette_lock ──► nearest_upscale(_to_canvas) ──► cutout + soft_matte layers + quality report
```

- **Reference edit renderer (XPixel MLX, `--xpixel`):** Prepared with
  `workers/pixelart/start.sh prepare`; at `native_size` 12–96 it edits a
  reference image on `/v1/images/edits` into a 1× native sprite (`variation`
  0–11, `outline` 1–3, optional `pixel_perfect`).
- **High-detail grids (`native_size` 128–2048):** Above 96 px, the worker snaps
  a high-resolution reference/render to the target native grid (`128`–`2048`
  presets), locks the palette, and enlarges with exact integer nearest-neighbour
  scaling.
- **Print preset (`preset: "pxltshirt-print"`):** Requires `/v1/images/edits`
  with a reference image and defaults to `target: "4000x4000"`, `palette: 32`,
  `binary_alpha: true`, `dpi: 300`, `outline: 1`, `dehalo: true`,
  `pixel_cleanup: true`, and `include_legacy_cutout_alias: false`. Callers may
  pass `target_native_grid` or `max_native_grid` (`128–2048`) to decouple
  Stage-1 resolution from print cluster size (raw `native_size` returns
  `invalid_preset`). Returns `render_settings.quality` (bbox, margins,
  coverage, palette count, DTF min feature, island/hole counts, edge clipping)
  and additive `small_dtf_feature` / `motif_touches_edge` warnings. See
  [PxlTshirt print brief](pxltshirt-integration.md).
- **Palette lock & dithering:** Reduces to 2–256 colours (`quantizer`:
  `mediancut`, `fastoctree`, `maxcoverage`, `libimagequant`; `dither`: `none`,
  `ordered`, `smooth-gradients`, `rasterize`, `floyd-steinberg`;
  `palette_foreground` default true). `smooth-gradients` (aliases
  `gradient-ordered`, `gradient-bayer`) applies ordered Bayer dithering only in
  smooth gradients with a 2-cell hard-edge guard band.
- **Server-side matting (`--auto-matting`) & layers:** Enabled by default when
  `cutout: true` and no explicit mask or alpha is supplied: (1) 4-connected
  uniform-border flood-fill (`border_flood`, uniformity `>= 0.92`), (2) optional
  external `--segmenter {input} {output}`, or (3) macOS 14+ Apple Vision ANE/GPU
  matting (`vision`). Optional `dehalo: true` (`dehalo_width` 1–6) peels sticker
  halos. Responses return `data[0].layers.cutout` (RGBA PNG, `0/255` alpha when
  `binary_alpha: true`), optional `data[0].layers.soft_matte` (`include_soft_matte: true`),
  and `render_settings.cutout_source`.
- **Memory hygiene & discovery:** Before heavy renders, the worker posts
  `/_fluxibri/unload` to idle proxies (`:8090`, `:8094`). `/healthz` and
  `/v1/models` advertise `auto_matting`, `vision_matting`, `cutout_sources`,
  `cutout_strategies`, `dither_modes`, `decoupled_native_grid`,
  `print_profile_defaults`, `pixel_cleanup`, `quality_report`, `outline_modes`,
  and `layers` (`["cutout", "soft_matte"]`).

## 3. 3D render contract and reference Sand3D backend (`:8097`)

3D generation splits gated code synthesis (`harness/model3d.py`) from an
isolated HTTP render worker (currently **Sand3D/Blender**,
`workers/sand3d/server.py`, `:8097`):

```text
model3d source (Powergate) ──► render (HTTP 3D worker) ──► validate ──► publish
```

1. **Source generation:** The scheduler sends `X-Fluxibri-Task: model3d` and
   `X-Job-Class: background` through Powergate to the `model3d` channel and
   persists validated `source.py`.
2. **HTTP render contract (`:8097`):** Exposes `GET /healthz`,
   `GET /v1/models` (`capability: "render3d"`), and `POST /v1/renders`
   (`{"source": "..."}` or `{"source_b64": "..."}` up to 256 KiB →
   `artifacts.glb_b64` + `artifacts.png_b64`). Enforces `--max-inflight`
   (default `1`, `429` + `Retry-After` when busy), executes inside an offline
   read-only Docker sandbox (`--network none`, `--read-only`, UID/GID `65532`,
   `--cap-drop ALL`, 2 CPUs, 1.5 GiB RAM, 96 PIDs), rejects external GLB URIs,
   and caps outputs at 4 MiB (GLB) and 2 MiB (PNG).
3. **Configuration:** Set `model3d.renderer_url` in `~/.fluxibri/config.json`
   (or keep legacy `model3d.renderer` CLI/SSH list; never both). Failed or
   deferred renders keep `source.py` for retry without repeating inference.

See [Run the optional 3D worker](operations.md#run-the-optional-3d-worker).

## 4. Verification

```bash
python3 -m unittest \
  tests.session.test_pixelart \
  tests.session.test_pixelart_worker \
  tests.session.test_pixelart_pxltshirt \
  tests.session.test_apple_image_worker \
  tests.session.test_pipeline \
  tests.session.test_image_runtime \
  tests.session.test_on_demand \
  tests.session.test_sand3d_worker \
  tests.session.test_model3d
cargo test --locked --manifest-path rust-gate/Cargo.toml
```
