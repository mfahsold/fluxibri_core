# Model packs

Weights live here and never enter Git. `scripts/local-llm/bonsai/ask.py`
expects these directory names:

| Directory | Content | Size |
|---|---|---|
| `bonsai-25-text/` | Bonsai 2.5 27B, ternary, text-only pack (vision tower dropped) | ~7.3 GB |
| `bonsai-9b-mlx/` | Bonsai 2 9B, MLX | ~3.4 GB |

The vision pack of the 27B model additionally carries 333 `vision_tower.*`
tensors; the text pack is derived from it, see
[../docs/models.md](../docs/models.md#derive-the-text-pack-from-the-full-27b-pack).

`BONSAI_MODELS=/path/to/models` overrides the lookup for both packs.
