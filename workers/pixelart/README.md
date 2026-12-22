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
- XPixel's edit CLI does not accept the request's prompt. For prompt-directed
  composition, first call the FLUX image model through Powergate and pass its
  result to this worker in a second gated edit. The opaque primary canvas can
  contain padding; use the RGBA cutout layer when available, and inspect its
  contents before using it as a decal.
- Post-processing runs as the named `pixelart` pipeline (`fluxibri/pixelart.py`):
  palette lock, exact nearest-neighbour (or centred canvas) upscale, and
  optional cutout/trim.
- The standard launcher enables `--gradient-fallback`: if XPixel returns a
  completely opaque or empty alpha channel, a bounded colour heuristic removes a
  light neutral, gently varying background connected to the image edge. It
  rejects unsuitable or uniform images instead of claiming a cutout. This is
  not semantic segmentation: light subject areas connected to the border can
  be lost, so inspect the layer. The fallback is not used when the caller
  supplies a mask or a `--segmenter` command is configured. Those sources
  refine XPixel's alpha before the sprite is enlarged. If XPixel's alpha is
  entirely empty, a supplied or estimated mask replaces it; for partially
  transparent images, it is combined with the existing alpha.
- XPixel itself caps the long side at 96 and also limits the grid area; the
  requested size is an upper bound, not a guarantee of a 96-pixel square.
  Larger native grids need upstream model and prompt-cache support.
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
