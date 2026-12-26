---
title: Media pipelines (images, pixel-art and 3D)
description: Composable local pipelines and HTTP worker contracts for image generation, editing, pixel-art with cutout layers, and isolated Sand3D/Blender 3D export.
updated: 2026-12-25
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Media</div>

# Media pipelines (images, pixel-art and 3D)

Composable local pipelines and HTTP worker contracts for image generation, editing, pixel-art with cutout layers, and isolated Sand3D/Blender 3D export.

</div>

Fluxibri separates **admission** (Powergate), **pipeline composition**
(`fluxibri/pipeline.py`), and **replaceable workers** (`workers/`). Clients
name logical models or operations; Powergate enforces the household energy
budget and routes to the matching local worker.

## 1. Image and vision consumer contract (through Powergate)

External local consumers send requests to Powergate (`http://127.0.0.1:8091`)
instead of talking directly to workers:

| Endpoint | Capability | Purpose |
|---|---|---|
| `POST /v1/chat/completions` | `vision` / `text` | Multimodal image analysis or text generation (`model: vision:<name>`) |
| `POST /v1/images/generations` | `image` | Text-to-image rendering (`model: image:<name>`) |
| `POST /v1/images/edits` | `image` | Image-to-image rendering with base64 reference `image` |
| `POST /v1/images/sprite-sheet` | `image` | Sprite-sheet tiling and palette locking |
| `GET /power`, `GET /channels` | gate | Live energy verdict and advertised models per channel |

- **Admission & retries:** Powergate returns `503` (energy unavailable) or
  `429` (worker busy) with a `Retry-After` header. Consumers should defer and
  retry rather than falling back to a hosted API.
- **Core vs. extension fields:** `fluxibri/image_runtime.py` validates core
  fields (`prompt`, `model`, `width`, `height`, `seed`, `image`), Stage-1
  controls (`negative_prompt`, `steps` 1–50, `guidance` 0.0–30.0, `background`
  presets or `#RRGGBB`, `isolate_reference`), and pixel-art controls (`palette`
  0 for lossless or 2–256, `target` up to 5120, `cutout`, `cutout_strategy`,
  `dehalo`, `dehalo_width`, `include_soft_matte`, `native_size` 12–2048,
  `target_native_grid` 12–2048, `max_native_grid` 12–2048, `outline`,
  `pixel_perfect`, `variation`, `quantizer`, `dither` including
  `smooth-gradients`, `palette_foreground`, `binary_alpha`,
  `include_legacy_cutout_alias`, `require_cutout`, `dpi`, `pixel_cleanup`,
  `min_island_pixels`, `min_hole_pixels`, and
  `preset: "pxltshirt-print"`). Bounded worker-specific extension fields
  (`mask`, `frames`, `cols`, `rows`, `padding`) pass through unchanged.
- **Pixel-art outline semantics:** `outline=1` is lineless, `2` is natural
  thin, and `3` is a crisp 1px dark outline. Values outside 1–3 return HTTP
  400 (`invalid_outline`).
- **Image dimensions:** use `width` and `height` (or `target` for the
  pixel-art delivery canvas) — **not** the OpenAI `size` string
  (e.g. `"256x256"`), which the worker rejects with HTTP 400.

### Stage-1 MFLUX worker (`workers/apple-image/server.py`, `:8094`)

`workers/apple-image/server.py` wraps local MFLUX (`flux2-klein-4b`, Q4 MLX)
behind an on-demand proxy so MLX weights unload cleanly after each idle window:

- **Per-request generation controls:** `steps` (`1–50`), `guidance`
  (`0.0–30.0`), and `negative_prompt` map directly to MFLUX `--steps`,
  `--guidance`, and `--negative-prompt` (CFG models only; FLUX.2 is
  positive-only).
- **Print preset (`preset: "pxltshirt-print"`):** appends the shared
  positive-only print art direction once, defaults `background` to `#E0B400`
  and `dehalo` to `true`, and returns additive `prompt_direction_added` /
  `prompt_warnings` plus `print_prompt_lettering`, `print_prompt_frame` and
  `print_negative_prompt_ignored` warnings. Capabilities advertise
  `presets`, `supports_print_preset` and `print_profile_defaults`.
- **Reference isolation & studio background keying (`fluxibri/matting.py`):**
  on `POST /v1/images/edits`, `isolate_reference: true` (enabled automatically
  when `background` is set) strips the input photo's sky/background via uniform
  border flood-fill or macOS 14+ Apple Vision GPU matting
  (`workers/vision_matte.swift`, `VNGenerateForegroundInstanceMaskRequest`)
  before MFLUX conditioning so background colours do not leak into the render.
  When `background` (`"chroma"` / `"#E0B400"`, `"transparent"`, `"white"`,
  `"neutral"`, or `"#RRGGBB"`) is specified, the outer background is keyed to
  the exact target colour (or transparent RGBA) after rendering, with optional
  `dehalo: true` to peel thin white sticker outlines.

See [Run the optional Mac image worker](operations.md#run-the-optional-mac-image-worker).

## 2. Pixel-art worker and cutout-layer contract

`workers/pixelart/server.py` (`pixelart-xpixel`, `:8096`) pairs a local semantic
pixel-art edit backend (XPixel MLX 4-bit on FLUX.2-klein-4B via
`workers/pixelart/start.sh`, or any `--renderer` command) with the named
`pixelart` pipeline from `fluxibri/pixelart.py`:

```text
XPixel MLX edit / base renderer  ──►  server matting / dehalo  ──►  optional mask cleanup + explicit outline  ──►  palette_lock  ──►  nearest_upscale(_to_canvas)  ──►  cutout + soft_matte layers + print quality report
```

- **XPixel MLX edit renderer (`--xpixel`):** installed via
  `workers/pixelart/start.sh prepare` and started with
  `workers/pixelart/start.sh`. At `native_size` 12–96 it converts a reference
  image on `/v1/images/edits` into a native 1× pixel-art sprite (supporting
  `variation` 0–11, `outline` 1=lineless / 2=natural thin / 3=crisp 1px dark
  and optional `pixel_perfect`).
- **Print preset (`preset: "pxltshirt-print"`):** the production recipe for
  PxlTshirt. It requires `/v1/images/edits` with a reference image, defaults to
  `target: "4000x4000"`, `palette: 32`, `binary_alpha: true`, `dpi: 300`,
  `outline: 1` (lineless), `dehalo: true`, `pixel_cleanup: true` and
  `include_legacy_cutout_alias: false`. By default it chooses the largest exact
  native grid between 500 and 2048; callers can pass `target_native_grid`
  (`128–2048`, e.g. `512` on `4096x4096` for chunky `8×` DTF clusters from a
  `1536` or `2048` Stage-1 image) or `max_native_grid` (`128–2048`) to decouple
  Stage-1 composition resolution from final pixel cluster size. Raw
  `native_size` overrides remain rejected (`invalid_preset`). Explicit
  `outline: 2|3` draws a native-grid silhouette rim; `pixel_cleanup` removes
  isolated mask lint and fills pinholes (`min_island_pixels` /
  `min_hole_pixels`, `1–64`). The preset returns `render_settings.quality`
  (bbox, margins, coverage, palette count, DTF minimum feature, island/hole
  counts, edge clipping) and additive `small_dtf_feature` /
  `motif_touches_edge` warnings. See
  [PxlTshirt print workflow](pxltshirt-integration.md).
- **High-detail grids (`native_size` 128–2048):** above XPixel's 96-px limit,
  the worker snaps a high-resolution reference/renderer output to the requested
  native grid, applies palette lock, and enlarges with exact integer
  nearest-neighbour scaling. Presets include `128`, `192`, `256`, `320`, `512`,
  `640`, `768`, `1000`, `1024`, `1536`, `2000`, and `2048`.
- **Palette lock & gradient-scoped dithering:** reduces to 2–256 colours with
  client-selected `quantizer` (`mediancut`, `fastoctree`, `maxcoverage`,
  `libimagequant`), `dither` (`none`, `ordered`, `smooth-gradients`,
  `rasterize`, `floyd-steinberg`), and foreground-aware sampling
  (`palette_foreground`, default true). `dither: "smooth-gradients"` (aliases
  `gradient-ordered`, `gradient-bayer`) applies ordered Bayer dithering strictly
  inside smooth continuous-tone gradient regions with a 2-cell hard-edge guard
  band, keeping flat fills, badge rims, and hard silhouettes noise-free.
- **Built-in server-side matting (`--auto-matting`) & multi-layer output:**
  enabled by default in `workers/pixelart/start.sh` and the workstation
  LaunchAgent. When `cutout: true` and no explicit `mask` or RGBA reference
  alpha is provided, the worker runs:
  1. **4-connected uniform-border flood-fill (`border_flood`)** when outer
     perimeter uniformity is `>= 0.92`, preserving water bases and white badge
     frames without semantic holes;
  2. **External `--segmenter {input} {output}`** if configured; or
  3. **Apple Vision ANE/GPU foreground matting (`vision`)** via
     `workers/vision_matte.swift` (`VNGenerateForegroundInstanceMaskRequest`) on
     macOS 14+.
  Optional `dehalo: true` (`dehalo_width` 1–6) peels thin white die-cut sticker
  outlines around non-white motifs. `data[0].layers.cutout` carries the 4-channel
  RGBA PNG (`0/255` when `binary_alpha: true`), and `include_soft_matte: true`
  adds `data[0].layers.soft_matte` (1-channel 8-bit continuous matte PNG).
  `render_settings.cutout_source` reports which source produced the cutout.
- **Memory pressure & capability discovery:** before each render, the worker
  posts `/_fluxibri/unload` to idle proxies on `:8090` and `:8094`. `GET /healthz`
  and `GET /v1/models` advertise `auto_matting`, `vision_matting`,
  `cutout_sources`, `cutout_strategies`, `dither_modes`, `decoupled_native_grid`,
  `print_profile_defaults`, `pixel_cleanup`, `quality_report`,
  `outline_modes`, and `layers` (`["cutout", "soft_matte"]`).

## 3. 3D pipeline and Sand3D HTTP render worker (`:8097`)

3D designs follow the same split between gated inference and a replaceable,
inspectable render worker (`harness/model3d.py` + `workers/sand3d/server.py`):

```text
model3d source (Powergate)  ──►  render (Sand3D HTTP worker)  ──►  validate  ──►  publish
```

1. **Source generation:** the scheduler sends `X-Fluxibri-Task: model3d` with
   `X-Job-Class: background` through Powergate to the configured `model3d`
   channel and persists validated Sand3D Python source (`source.py`).
2. **Isolated rendering (`workers/sand3d/server.py`, `:8097`):**
   - Endpoints: `GET /healthz`, `GET /v1/models` (`capability: "render3d"`),
     and `POST /v1/renders` (`{"source": "..."}` or `{"source_b64": "..."}` up
     to 256 KiB → `artifacts.glb_b64` + `artifacts.png_b64`).
   - Enforces concurrency (`--max-inflight`, default `1`, returning `429` +
     `Retry-After` when busy) and runs every job inside the locked-down,
     offline Blender/Sand3D Docker container (`--network none`, `--read-only`,
     UID/GID `65532`, `--cap-drop ALL`, 2 CPUs, 1.5 GiB RAM, 96 PIDs).
   - Validates GLB and PNG framing, rejects external GLB resource URIs, and
     caps outputs at 4 MiB (GLB) and 2 MiB (PNG).
3. **Configuration:** set `model3d.renderer_url` in `~/.fluxibri/config.json`
   to the private HTTP worker URL (or keep the legacy `model3d.renderer`
   CLI/SSH command list; do not set both). Failed or deferred renders preserve
   `source.py` for retry without repeating inference.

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
python3 -m unittest powergate.test_routing
```
