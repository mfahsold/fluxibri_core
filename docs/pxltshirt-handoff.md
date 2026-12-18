---
description: "Handoff contract from Fluxibri to PxlTshirt: endpoints, models, channels, and integration steps."
updated: 2026-12-18
---

# Fluxibri → PxlTshirt handoff

This document is the contract between the Fluxibri inference layer and the
PxlTshirt pixel-art pipeline. It describes what Fluxibri offers, how to
consume it, and what remains on each side. **Fluxibri owns routing, energy
admission, and worker placement. PxlTshirt owns image contracts, print
pipeline, and user experience.**

## 1. Available endpoints

Fluxibri exposes an OpenAI-compatible gateway at `http://127.0.0.1:8091`
(Powergate). All requests go through the gate — never directly to workers.

| Endpoint | Capability | Channel | Model | Status |
|---|---|---|---|---|
| `POST /v1/chat/completions` | text/vision | `vision` | `mlx-community/gemma-4-12B-it-4bit` | Live, tested |
| `POST /v1/images/generations` | image | `image` | `flux2-klein-4b` (MFLUX) | Live, tested |
| `POST /v1/images/edits` | image (edit) | `image` | `flux2-klein-4b` (MFLUX) | Live |
| `GET /power` | energy state | — | — | Live |

### Vision analysis contract

PxlTshirt sends a JPEG (max 1024×1024) with a text instruction and
receives structured JSON. The gate validates input token count and
forwards to the MLX worker.

- **Request:** `POST /v1/chat/completions` with `model: vision:mlx-community/gemma-4-12B-it-4bit`
- **Content:** multimodal (text + `image_url` with base64 JPEG)
- **Response:** `choices[0].message.content` (JSON string, parse with `extractJsonObject`)
- **Timeout:** 180 s (configurable via `FLUXIBRI_REQUEST_TIMEOUT_MS`)
- **Fields:** `visualPlan`, `subject`, `colors`, `distinctiveFeatures`, `sceneContext`, `sceneAnchors`, `recommendedFonts`, `mood`, `caption`, `viralScore`, `viralReasoning`, `isMockup`

### Image generation contract

PxlTshirt sends a prompt and receives a validated PNG.

- **Request:** `POST /v1/images/generations` with `model: image:flux2-klein-4b`
- **Body:** `{ prompt, width, height, seed? }` (width/height: 256–2048, multiples of 16)
- **Response:** `{ data: [{ b64_json }] }`
- **Validation:** PNG format, exact dimensions, non-empty bytes
- **Timeout:** 600 s (configurable via `FLUXIBRI_IMAGE_TIMEOUT_MS`)
- **Max resolution:** 2048×2048 (FLUX.2-klein-4B ceiling, 4 MP). Tested at 2048×2048: 301 s, 1.4 MB PNG.
- **Freistellen (background removal):** MFLUX output is standard opaque PNG → compatible with PxlTshirt's BEN2/BEN3 cutout (Phase C). No native transparency from MFLUX; cutout is required.
- **Freistellen-Alternative:** xpixel-flux2 produces native RGBA (no cutout needed), but max native output is ~768 px (96 px grid × 8× upscale). Insufficient for 2000 px+ without external upscale.

## 2. Powergate admission

Every request is subject to energy admission:

- **Mode:** `on` (real solar signal, simulated on this host)
- **Interactive:** allowed when surplus > 0 W (small tier, 512 tokens)
- **Background:** allowed when surplus covers batch (large tier, 2048–8192 tokens)
- **Refusal:** `503` + `Retry-After` header (120 s interactive, 900 s background)
- **Rate limiting:** `429` + `Retry-After` when inflight capacity exceeded
- **Headers:** `X-Fluxibri-Channel`, `X-Power-Model`, `X-Power-Tokens`, `X-Fluxibri-Request`

PxlTshirt's adapter already handles 429/503 via `PowergateAdmissionError` with `moveToDelayed`.

## 3. Recommended model selection

### Primary (current, meets 2000 px): flux2-klein-4b (MFLUX)

- **Already live on Fluxibri** (`:8094`), OpenAI-compatible
- **Max resolution:** 2048×2048 (4 MP ceiling), tested at 301 s
- **Standard PNG output** → compatible with PxlTshirt's BEN2/BEN3 cutout
- **License:** Apache-2.0
- **Limitation:** generic image generation, not pixel-art-specific; text-to-image (no direct image conditioning)

### Pixel-art specialist (future, needs upscale): xpixel-flux2

- **Best pixel-art quality:** direct photo→pixel-art, native hard edges (99–100 % purity), native RGBA
- **Native output too small:** max ~768 px (96 px grid × 8× upscale) → must be upscaled to 2000 px+ externally
- **Native transparency** means no cutout needed (but upscale may soften edges)
- **License:** code Apache-2.0, base Apache-2.0, weights CC BY-SA 4.0
- **Not yet integrated** — requires Fluxibri worker adapter and an upscale step

### Vision: gemma-4-12B-it-4bit (MLX)

- Already live on Fluxibri (`:8090`)
- Multimodal (text + vision), German reasoning, tool calling
- 6.8 GB RAM, ~0 % CPU idle

### Cutout: BEN2 (existing) vs BEN3 (candidate)

- BEN2: current production path
- BEN3: MIT, 1024×1024, 3 mask candidates, RGBA + 8-bit alpha, image+video
- A/B test on same fixtures required before switch

## 4. What PxlTshirt needs to do

1. **Set environment variables:**
   ```
   FLUXIBRI_POWERGATE_ENABLED=true
   FLUXIBRI_POWERGATE_URL=http://127.0.0.1:8091
   FLUXIBRI_VISION_MODEL=vision:mlx-community/gemma-4-12B-it-4bit
   FLUXIBRI_IMAGE_MODEL=image:flux2-klein-4b
   FLUXIBRI_JOB_CLASS=background
   ```

2. **Keep production disabled** (`NODE_ENV=production` disables the adapter). Only enable in development/staging.

3. **Set image size to 2048** (`FLUXIBRI_IMAGE_SIZE=2048`) for maximum print resolution. Generation takes ~5 min at 2048×2048. For faster iteration, use 1024 (then xBRZ upscales to 2048→4096).

4. **Model-free mode** (`MODEL_FREE_LOCAL=true`) must still reject before queueing — already implemented.

4. **No silent fallback** to Google/Gemini/Imagen — already enforced.

5. **Validate all responses** — already implemented (PNG dimensions, MIME, JSON schema).

6. **Retry-After handling** — already implemented via `PowergateAdmissionError` + `moveToDelayed`.

## 5. What Fluxibri needs to do (future)

1. **xpixel-flux2 worker** — create `workers/xpixel-flux2/` with OpenAI-compatible `/v1/images/generations` endpoint (or extend image channel contract).
2. **Channel entry** — add `image:xpixel-flux2` to `CHANNELS_JSON` with appropriate `draw_w` and `timeout_s`.
3. **Measurement** — run PxlTshirt test images through xpixel-flux2, record real RAM/latency/quality (no manufacturer numbers).
4. **Alias** — add `pixel` or `xpixel` to `MODEL_POOLS_JSON.aliases` if multi-worker routing is desired.

## 6. Test results (Fluxibri side)

| Test | Result |
|---|---|
| Image generation through gate (MFLUX) | ✅ 512×512 PNG, 19 s, channel=image |
| Image generation through gate (MFLUX, 2048×2048) | ✅ 2048×2048 PNG, 301 s, 1.4 MB, channel=image |
| Vision analysis through gate (Gemma 4) | ✅ JSON response, 39.6 s, channel=vision |
| Powergate mode | ✅ on (real energy, not phantom) |
| `make verify-local` | ✅ 194 Powergate + 172 Harness + 10 ACP tests |
| `mkdocs build --strict` | ✅ |
| `check_links.py` | ✅ 43 files |
| `check_strings.py` | ✅ |
| `make doctor` | ✅ all channels reachable |

## 7. Known limitations

- Powergate runs in normal mode (`mode=on`) with simulated solar (PV=0 W on this host). Real solar operation requires a connected meter.
- SmolSwarm 9B worker (`:8095`) is opt-in and can be stopped when idle (9.6 GB RAM).
- Image worker (MFLUX) loads model lazily (low idle RAM).
- Colima runs as x86_64 on Apple Silicon (QEMU overhead). Consider aarch64 migration with backup.
- xpixel-flux2 is not yet integrated — requires worker adapter.

## 8. Contact

- Fluxibri repo: `/Users/matthiasfahsold/Projects/fluxibri_core`
- PxlTshirt repo: `/Users/matthiasfahsold/Projects/PxlTshirt`
- Fluxibri docs: `docs/models.md`, `docs/architecture.md`, `docs/operations.md`
- PxlTshirt requirements: `docs/AI_MODEL_REQUIREMENTS.md`
