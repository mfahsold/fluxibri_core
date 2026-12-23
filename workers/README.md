# Workers

Model runtimes and adapters run separately from Powergate. The text, vision
and 3D inference routes use OpenAI-compatible chat endpoints, and the image
route uses the image API. Voice calls its audio workers as part of the managed
session. The 3D renderer runs as a separate export step.

| Path | Service |
|---|---|
| `apple-vision/` | Unified Apple Silicon MLX worker (`mlx-vlm` on `:8090`, default `mlx-community/gemma-4-12B-it-4bit`, text + vision) |
| `apple-text/` | Optional legacy Bonsai MLX text server (`:8090`, retained for compatibility) |
| `pi-vision/` | Raspberry Pi AXCL vision HTTP worker (`:8082`, YOLOv5s detection and MobileNetV2 classification) |
| `apple-image/` | Optional Mac MLX image generation and editing via MFLUX on `:8094`. [Image worker setup](../docs/operations.md#run-the-optional-mac-image-worker) |
| `unsloth-text/` | Optional bare-metal Unsloth Core MLX text pilot on `:8099` (on-demand backend `:8299`), headless and offline; no Studio/Desktop. [Pilot setup](unsloth-text/README.md) |
| `phonon-tts/` | CPU speech synthesis from local Phonon weights through `POST /tts`. The Pi unit uses `:8185`. [Speech worker setup](../docs/operations.md#run-the-optional-phonon-speech-worker) |
| `sano-tts/` | CPU speech synthesis from the local German `de-nano` voice. The Pi unit uses `:8186`. [sanoTTS setup](../docs/operations.md#run-the-sanotts-speech-worker) |
| `pixelart/` | Composable pixel-art generation, editing, sprite-sheet, and cutout-layer worker on `:8096`. [Pixel-art pipeline](../docs/pixelart-pipeline.md) |
| `sand3d/` | Isolated Linux renderer for previews and GLB from validated Sand3D source (HTTP worker on `:8097` plus local CLI/SSH adapters). [Renderer setup](sand3d/README.md) |
| `gguf-text/` | Optional Mac llama.cpp GGUF worker on `:8095` (`smolswarm-9b` multi-agent teammate by default, `GGUF_MODEL` selects another pack) |
| `on_demand.py` | Shared stdlib HTTP proxy: keeps a worker's public port listening, starts the backend on the first admitted request, forwards streaming responses, and stops the backend after an idle window. Used by the workstation LaunchAgents and remote systemd units. |

Powergate owns channel selection and the power budget. Worker measurements
identify the host and model pack. Store weights in a local cache or model
directory outside Git.
[Measurements](../docs/models.md) · [Installation](../docs/install.md)
