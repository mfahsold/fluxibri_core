# Workers

Replaceable model services. Heavy ML dependencies live here; Powergate stays
free of them and talks to every worker through an OpenAI-compatible HTTP
interface.

| Path | Service |
|---|---|
| `apple-vision/` | Unified Apple Silicon MLX worker (`mlx-vlm` on `:8090`, default `mlx-community/gemma-4-12B-it-4bit`, text + vision) |
| `apple-text/` | Optional legacy Bonsai MLX text server (`:8090`, retained for compatibility) |
| `pi-vision/` | Raspberry Pi AXCL vision HTTP worker (`:8082`, YOLOv5s detection and MobileNetV2 classification) |

Channel selection, token limits, and power assumptions do not live in the
workers; they live in Powergate policy. Measured host/model values and
operation are in [docs/models.md](../docs/models.md) and
[docs/install.md](../docs/install.md). Weights live in the Hugging Face cache
or under `models/` and stay outside Git.
