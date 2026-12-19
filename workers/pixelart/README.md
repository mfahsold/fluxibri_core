# Pixel-Art Worker

Loopback image worker for pixel-art assets on `:8096` (`pixelart-xpixel`).

- Speaks the same image API as `apple-image`:
  `/v1/images/generations`, `/v1/images/edits`, and `/v1/images/sprite-sheet`,
  plus capability discovery on `GET /v1/models` and `GET /healthz`.
- Accepts extra request fields: `palette` (2–256 colours, default 32),
  `target` (`WxH` up to `4096x4096`, default `4096x4096`), `cutout` (boolean),
  `native_size` (12–96), `variation` (0–11), and an optional base64 `mask`.
- `edits` uses the installed XPixel MLX 4-bit renderer (`--xpixel`,
  auto-detected in `.venv/bin/xpixel`) to transform the supplied reference image
  into a native 1× pixel-art sprite. With `cutout=true` (or an explicit `mask`
  or `--segmenter` CLI), the primary `data[0].b64_json` stays an opaque RGB PNG
  at the target canvas size while the 4-channel RGBA cutout is returned in both
  `data[0].cutout_b64_json` and `data[0].layers.cutout`.
- Post-processing runs as the named `pixelart` pipeline (`fluxibri/pixelart.py`):
  palette lock, exact nearest-neighbour (or centred canvas) upscale, and
  optional cutout/trim.
- XPixel is the default semantic image-to-image renderer: `rhinoc/xpixel-flux2`,
  Apple MLX 4-bit, 4-step backbone. The text-only generation endpoint retains a
  deterministic placeholder unless `--renderer` is configured; reference-based
  clients should use `/v1/images/edits`.
- License boundary: XPixel code and the FLUX.2 base are Apache-2.0; trained
  LoRA/quantized weights are CC BY-SA 4.0. Keep model attribution with the
  deployment and review share-alike obligations before redistributing weights.

Prepare once:

```sh
workers/pixelart/start.sh prepare
```

Start:

```sh
workers/pixelart/start.sh
```

The worker stays behind Powergate on `:8096`; never point clients directly at it.
