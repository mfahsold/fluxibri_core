---
title: Media pipelines (images, pixel-art and 3D)
description: Composable local pipelines and HTTP worker contracts for image generation, editing, pixel-art with cutout layers, and isolated Sand3D/Blender 3D export.
updated: 2026-12-23
---

# Media pipelines (images, pixel-art and 3D)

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
  fields (`prompt`, `model`, `width`, `height`, `seed`, `image`) and known
  optional pixel-art fields (`palette` 0 for lossless or 2–256, `target` up
  to 5120, `cutout`, `native_size` 12–2048, `outline`, `pixel_perfect`,
  `variation`, `quantizer`, `dither`, `palette_foreground`, `binary_alpha`,
  `include_legacy_cutout_alias`, `require_cutout`, `dpi` and the fixed
  `preset: "pxltshirt-print"`), and uses an RGBA reference's alpha channel as
  the cutout mask when no explicit `mask` is supplied. Masks are snapped to
  the same native grid as the image (and upscaled with the same integer scale
  and padding) so cutout edges follow the pixel grid instead of stretching or
  drifting. Bounded worker-specific
  extension fields (`mask`, `frames`, `cols`, `rows`, `padding`) unchanged.
- **Pixel-art outline semantics:** `outline=1` is lineless, `2` is natural
  thin, and `3` is a crisp 1px dark outline. Values outside 1–3 return HTTP
  400 (`invalid_outline`).

- **Image dimensions:** use `width` and `height` (or `target` for the
  pixel-art native resolution) — **not** the OpenAI `size` string
  (e.g. `"256x256"`), which the worker rejects with HTTP 400.

## 2. Pixel-art worker and cutout-layer contract

`workers/pixelart/server.py` (`pixelart-xpixel`) pairs a local semantic
pixel-art edit backend (XPixel MLX 4-bit on FLUX.2-klein-4B via
`workers/pixelart/start.sh`, or any `--renderer` command) with the named
`pixelart` pipeline from `fluxibri/pixelart.py`:

```text
XPixel MLX edit / base renderer  ──►  palette_lock  ──►  nearest_upscale(_to_canvas)  ──►  optional cutout layer
```

- **XPixel MLX edit renderer (`--xpixel`):** installed via
  `workers/pixelart/start.sh prepare` and started with
  `workers/pixelart/start.sh`. At `native_size` 12–96 it converts a reference
  image on `/v1/images/edits` into a native 1× pixel-art sprite (supporting
  `variation` 0–11, `outline` 1=lineless / 2=natural thin / 3=crisp 1px dark
  and optional `pixel_perfect`). These controls are client-configurable
  instead of hidden worker policy; `--xpixel-bits 4|8`, `--xpixel-lora-scale`,
  `--xpixel-lora`, and `--xpixel-local-files-only` are configurable.
  Text-only `/v1/images/generations` remains a deterministic placeholder
  unless `--renderer` is configured; reference-based clients should use
  `/v1/images/edits`.
  - **Print preset (`preset: "pxltshirt-print"`):** the supported production
    recipe for PxlTshirt. It requires `/v1/images/edits` with a reference and
    a mask (or configured segmenter), defaults to `target: "4000x4000"`,
    `palette: 32`, hard `binary_alpha: true`, `dpi: 300` and no legacy cutout
    alias, and chooses the largest exact native grid from the reference and
    target (minimum 500, maximum 2048). It rejects `native_size` overrides,
    aspect mismatches, unavailable cutouts and mismatched grids explicitly;
    responses carry `preset`, print/cutout metadata and any `warnings`. See
    [PxlTshirt print workflow](pxltshirt-integration.md).
  - **High-detail grids (`native_size` 128–2048):** because XPixel is capped
    at 96, the worker snaps a high-resolution reference/renderer output to the
    requested native grid, applies palette lock, and enlarges with exact
    integer nearest-neighbour scaling. Responses report
    `effective_native_size`, `native_grid`, `scale_factor`, `scaled_size`,
    `padding`, `canvas_size`, `crop_bbox`, `source_grid`, `source_limited`,
    `preset` and `dpi` so coarse 96-grid output, limited source resolution and
    hidden letterbox bars are visible/avoidable. Optional `warnings` report
    omitted cutouts, limited sources or non-exact canvas padding. Presets include 128, 192,
    256, 320, 512, 1000, 1024, 1536, 2000 and 2048; any integer in 12–2048 is
    accepted and target canvases reach 5120 px. A 4000 px canvas is not 4000 px
    of detail: the real detail is the native grid. For detailed 4000 px prints
    use a base render of at least 1000–1024 px and `native_size: 1000` with
    `target: "4000x4000"` (exact 4×) or `native_size: 1024` with
    `target: "4096x4096"` (exact 4×); a 2048 px base supports
    `native_size: 2000` at 4000 px or `native_size: 2048` at 4096 px (exact
    2×). If the requested grid exceeds the source's longest side, the worker
    reports `source_limited: true`; nearest scaling cannot invent missing
    detail, so supply a larger base or lower `native_size`.
  - *License boundary:* XPixel code and the FLUX.2 base are Apache-2.0; trained
    LoRA/quantized weights are CC BY-SA 4.0. Keep attribution with the
    deployment and review share-alike obligations before redistributing weights.
- **Palette lock:** reduces to 2–256 colours with client-selected
  `quantizer` (`mediancut`, `fastoctree`, `maxcoverage`, `libimagequant`),
  optional `dither` (`none`, `ordered`, `rasterize`, `floyd-steinberg`), and
  foreground-aware sampling (`palette_foreground`, default true) so large
  flat backgrounds do not consume palette entries. `palette=0` keeps lossless
  true colour.
- **Nearest-neighbour upscale:** exact integer-multiple upscale up to
  5120×5120, falling back to centred integer-factor canvas upscaling
  (`nearest_upscale_to_canvas`) for non-square native sprites; opaque RGB
  padding inherits the median border colour instead of black, and
  `render_settings` reports scale factor, scaled size and padding.
- **Separate RGBA cutout layer:** when `cutout: true` and either XPixel emits a
  semantic RGBA sprite, a pluggable `--segmenter {input} {output}` command is
  configured, or the caller supplies a base64 `mask`, the worker keeps the
  canonical opaque RGB PNG on the full target canvas in `data[0].b64_json` and
  emits the 4-channel RGBA cutout in `data[0].layers.cutout` (`b64_json`,
  `format: "png"`, `channels: 4`) plus top-level `crop_bbox`/`canvas_size`.
  `include_legacy_cutout_alias: false` omits the duplicate
  `data[0].cutout_b64_json` string (default true for compatibility; large
  prints should disable it). `binary_alpha` defaults true and thresholds
  cutout alpha to 0/255 for DTF; pass false for soft masks. XPixel cutouts
  trim transparent border padding to visible artwork bounds. Without a cutout
  source, no fake opaque cutout is emitted.
- **Opaque or empty alpha fallback:** the standard workstation launcher enables
  `--gradient-fallback`. If XPixel returns an entirely opaque or empty alpha channel,
  the worker estimates a mask for a light, neutral, gently varying background
  connected to the edge of the native sprite. Ambiguous images fail the render;
  the heuristic can remove similarly coloured edge-connected subject areas and
  must be visually checked. A caller mask or configured `--segmenter` takes
  precedence; both refine XPixel alpha before enlargement. If the original alpha
  is completely empty, the chosen mask replaces it, restoring the visible RGB;
  partially transparent alpha is preserved. A trimmed cutout can
  have opaque corners even when transparency exists elsewhere.
- **Native size:** XPixel clamps the requested long side to 96 and limits
  grid area, so even `native_size: 96` does not guarantee a 96×96 grid; the
  response reports the actual `effective_native_size`/`native_grid`. Requests
  above 96 use the high-detail grid snap path instead of XPixel. Limits are
  configurable: `FLUXIBRI_IMAGE_TIMEOUT`, `FLUXIBRI_IMAGE_MAX_REPLY_BYTES`
  (64 MiB default), `FLUXIBRI_IMAGE_MAX_REFERENCE_BYTES` (16 MiB), prompt
  length 4000 characters, `target` up to 5120, `native_size` up to 2048,
  reference up to 4096 px.
- **Memory pressure:** the pixel-art launcher injects loopback release URLs
  for the on-demand proxies on `:8090` and `:8094`; before each render the
  worker posts `/_fluxibri/unload` so idle vision/FLUX backends are evicted
  instead of stacking large MLX heaps. Busy proxies return 409 and are left
  untouched. Structured worker errors carry `X-Fluxibri-Error-Code` and
  `error.code`/`stage`/`detail` (`oom_killed`, `timeout`, `invalid_outline`,
  `invalid_target`, `gradient_fallback_ambiguous`, `segmenter_failed`,
  `empty_alpha_mask`, `reply_too_large`, `model_unavailable`, ...).
- **Capability discovery:** `GET /healthz` and `GET /v1/models` declare
  `capability`, `operations` (`generate`, `edit`, `sprite-sheet`), `pipeline`,
  and `capabilities` (`xpixel`, `xpixel_bits`, `renderer`, `sdxl`, `cutout`,
  `cutout_sources`, `layers`, `palette_range`, `quantizers`, `dither_modes`,
  `target_range`, `native_size_range`, `native_size_presets`,
  `xpixel_native_size_range`, `high_detail_grid`, `variation_range`,
  `max_edge`, `binary_alpha`, `cutout_bbox`, `scale_factor`, `memory_release`,
  `max_request_bytes`, `max_reference_edge`) so consumers can discover
  features instead of guessing. `pixelart-sdxl` is rejected
  (`model_unavailable`) and `capabilities.sdxl` stays false until a real SDXL
  weight and route exist; do not list it in `/channels` speculatively.

For general Apple Silicon image rendering without pixel-art post-processing,
`workers/apple-image/server.py` (`:8094`) serves MFLUX (`flux2-klein-4b`) with
lazy model loading. See [Run the optional Mac image worker](operations.md#run-the-optional-mac-image-worker).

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
  tests.session.test_apple_image_worker \
  tests.session.test_pipeline \
  tests.session.test_image_runtime \
  tests.session.test_on_demand \
  tests.session.test_sand3d_worker \
  tests.session.test_model3d
python3 -m unittest powergate.test_routing
```
