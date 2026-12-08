# Model packs

Weights live here and never enter Git.

The active workstation worker (`workers/apple-vision/start.sh`) serves
`mlx-community/gemma-4-12B-it-4bit` from the Hugging Face cache, not from this
directory; `MLX_MODEL` overrides the model. This directory holds the legacy
ternary Bonsai packs used by `workers/apple-text/server.py`, kept for
compatibility and rollback:

| Directory | Content | Size |
|---|---|---|
| `bonsai-25-text/` | Bonsai 2.5 27B, ternary, text-only pack (vision tower dropped) | ~7.3 GB |
| `bonsai-9b-mlx/` | Bonsai 2 9B, MLX | ~3.4 GB |

The vision pack of the 27B model additionally carries 333 `vision_tower.*`
tensors; the text pack is derived from it. See
[../docs/models.md](../docs/models.md) for the measurements and the legacy
pack notes.

`BONSAI_MODELS=/path/to/models` overrides the lookup for both packs.
