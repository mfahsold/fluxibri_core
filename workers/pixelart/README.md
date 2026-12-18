# Pixel-Art Worker

Loopback image worker for pixel-art assets on `:8096`.

- Speaks the same image API as `apple-image` (`/v1/images/generations`).
- Accepts two extra request fields: `palette` (2–256 colours, default 16) and
  `target` (`WxH`, default `2048x2048`).
- Post-processing is real and tested (`fluxibri/pixelart.py`): palette lock,
  exact nearest-neighbour upscale.
- Base generation is currently a deterministic placeholder; the SDXL +
  pixel-art LoRA toolchain has to be installed before this worker serves real
  pictures. The placeholder keeps the HTTP path verifiable meanwhile.

Start: `python3 workers/pixelart/server.py --port 8096`
