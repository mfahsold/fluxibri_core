# Pixel-Art Worker

Loopback image worker for pixel-art assets on `:8096`.

- Speaks the same image API as `apple-image`:
  `/v1/images/generations` and `/v1/images/edits`.
- Accepts two extra request fields: `palette` (2–256 colours, default 16) and
  `target` (`WxH`, default `2048x2048`).
- `edits` uses the installed XPixel MLX 4-bit renderer to transform the supplied
  reference image into a native 1x pixel-art sprite. `cutout=true` returns
  `cutout_b64_json` as a 4-channel RGBA layer alongside an RGB delivery image.
- Post-processing is real and tested (`fluxibri/pixelart.py`): palette lock,
  exact nearest-neighbour upscale.
- XPixel is the installed default semantic image-to-image renderer:
  `rhinoc/xpixel-flux2`, Apple MLX 4-bit, 64px native grid, 4-step backbone.
  The generation endpoint retains a deterministic placeholder for text-only
  requests; PxlTshirt must use the edit endpoint with an original image.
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
