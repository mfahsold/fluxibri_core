# Model packs

Weights are third-party artifacts and live outside Git. This README is the
only tracked file in `models/`; everything else in a checkout or Hugging Face
cache is operator data. Don't commit checkpoints, tokens, or local inventories.

## Reference checkout packs

The optional workers and legacy rollback lookup these directories under
`models/` (overridable with the matching environment variable):

| Directory | Consumer / status | Approximate size |
|---|---|---|
| `flux2-klein-4b-q4/` | Optional MFLUX image worker (`FLUXIBRI_IMAGE_MODEL_DIR`) | ~4.3 GB |
| `smolswarm-9b/` | Optional llama.cpp GGUF worker `:8095` (`GGUF_MODEL`) | ~5.6 GB |
| `bonsai-25-text/` | Legacy ternary text rollback pack (`BONSAI_MODELS`) | ~7.2 GB |
| `bonsai-9b-mlx/` | Legacy Bonsai 9B MLX rollback pack (`BONSAI_MODELS`) | ~3.4 GB |

The active Mac text/vision worker serves
`mlx-community/gemma-4-12B-it-4bit` from the Hugging Face cache, not from this
checkout directory; `MLX_MODEL` / `VISION_MODEL` override it. Additional
experimental packs may sit alongside these directories for comparison; keep
their status documented in the operator inventory rather than deleting packs
other measurements may still need.

## Hugging Face cache packs

Workers using MLX, `mlx-vlm`, `parakeet-mlx`, XPixel and optional speech
experiments resolve packs from `~/.cache/huggingface/hub`. The reference
stack uses the cached models on demand; a metadata-only Hugging Face cache
entry has no weights and is not usable until downloaded. The model and
measurement catalog in [../docs/models.md](../docs/models.md) records which
packs are qualified for a role, and [../AGENTS.md](../AGENTS.md) keeps local
operator inventories out of Git.

Model downloads are explicit operator actions; no installer or application
downloads weights merely because a cache entry is absent.
