# Models

Two tiers, both served by llama.cpp. The gate picks one per request; it never
loads or swaps models itself.

## Catalog

| Tier | Model | Weights | Why |
|---|---|---|---|
| large | Bonsai 2.5 27B (ternary, PrismML) | ~7.3 GB pack | Best quality per watt; decoder is bandwidth-bound, which suits a small host |
| small | Bonsai 2 9B | ~3.4 GB | Cheaper per token for short answers |

Both are Apache 2.0. The 27B pack is ternary (`{-1, 0, +1}` with group-128
FP16 scales, 1.76 bits per weight, Hadamard-rotated basis) on a Qwen3.8-27B
base, 262 144 token context, text and image input.

> **Ollama cannot serve the ternary 27B.** It loads the tensors and emits
> gibberish instead of failing. Use llama.cpp builds with ternary support
> (PrismML) or MLX on Apple Silicon. This is a silent-corruption trap, not a
> performance note.

A fallback that does run under Ollama is Inkling-2-Mini, slower per token but
installable without a custom build.

## Names

The gate sends whatever `MODEL_SMALL` / `MODEL_LARGE` say (defaults
`bonsai-9b`, `bonsai-27b`). They must match the `--alias` the llama.cpp server
was started with, otherwise the upstream rejects the rewritten request.

## Measured

Apple M2 Pro, 16 GB, MLX, 9-token prompt, 128 generated tokens:

| Config | Decode |
|---|---|
| 27B, text pack | 3.5 tok/s cold, ~12 tok/s warm |
| 27B, vision tower loaded | 1.1 tok/s |
| 9B | 4.4–27 tok/s |
| Inkling-2-Mini (Ollama) | 2–7 tok/s |

Jetson Orin numbers do not exist yet. Memory bandwidth is in the same class
as the M2 Pro, so decode should land in a similar range and prefill should be
worse. Treat any figure you have not measured on the Jetson as unknown.

The MTP draft head is slower than plain decoding at these sizes; leave it off.

## Workstation path

MLX setup, text-pack derivation and the `bonsai` runner are in
[workstation-mlx.md](workstation-mlx.md).
