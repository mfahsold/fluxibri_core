---
title: "Bonsai 2.5 27B on Apple Silicon (MLX)"
summary: "Run a ternary 27B model locally on a 16 GB Mac with MLX, plus the measured throughput and the Inkling 2 Mini fallback"
updated: 2026-11-25
---

# Bonsai 2.5 27B on Apple Silicon (MLX)

This page covers local inference on a macOS workstation with Apple Silicon.
It is the canonical page for the MLX path; the Jetson path is documented in
[operations.md](operations.md) and [../deploy/jetson/README.md](../deploy/jetson/README.md).

## Status

| Item | State | Evidence |
|---|---|---|
| Bonsai 2.5 27B text pack, M2 Pro 16 GB | Verified | 3.5–12 tok/s, streamed answers, correct German and arithmetic |
| Bonsai 2 9B multimodal pack | Verified | 6–27 tok/s, image input via `--image` |
| Inkling 2 Mini (Ollama fallback) | Verified | 2–7 tok/s on the same host, 8K context |
| MTP draft head | Measured, not used | 0.48 tok/s vs 1.12 tok/s on the same pack |
| Raspberry Pi 5 16 GB | Not evaluated | Planned experimentation |
| Jetson | Not evaluated | See [../deploy/jetson/README.md](../deploy/jetson/README.md) |

Bonsai 2.5 is ternary: weights are drawn from {−1, 0, +1} with per-group
scales and a rotated basis, so the runtime must apply a Hadamard transform.
Ollama cannot load it — the bundled engine lacks that transform and returns
silently garbled text. Use MLX (this page) or PrismML’s own llama.cpp builds.

## Prerequisites

- macOS on Apple Silicon, 16 GB unified memory or more
- `uv` for the virtual environment
- Roughly 11 GB of disk for both packs

## Install

```sh
cd scripts/local-llm/bonsai
uv venv .venv --python 3.12
uv pip install --python .venv/bin/python -r requirements.txt

.venv/bin/hf download prism-ml/Ternary-Bonsai-2-9B-mlx-2bit \
  --local-dir "$(git rev-parse --show-toplevel)/models/bonsai-9b-mlx"
.venv/bin/hf download prism-ml/Ternary-Bonsai-2.5-27B-mlx-2bit \
  --local-dir "$(git rev-parse --show-toplevel)/models/bonsai-25-mlx"
```

`models/` is already ignored by Git. Weight files must never be committed.

### Derive the text pack from the full 27B pack

The full 27B pack carries an FP16 vision tower in addition to the language
model. On a 16 GB host that tower costs more memory than it returns, so the
text pack drops it:

1. Copy `models/bonsai-25-mlx` to `models/bonsai-25-text`.
2. Remove every `vision_tower.*` tensor from `model.safetensors`
   (333 tensors in the published pack) and keep the rest unchanged.
3. Set `components.vision` to `false` in `config.json`.
4. Install a schema-v2-capable loader at `models/bonsai-25-text/runtime/`;
   the loader shipped with the pack only understands the v1 schema.

The result is the same checkpoint without the tower. It produced identical
answers to the full pack and roughly tripled throughput on the reference host.

## Run

```sh
cd scripts/local-llm/bonsai
.venv/bin/python ask.py "Explain RLHF in two sentences"
.venv/bin/python ask.py                        # chat, model stays loaded
.venv/bin/python ask.py --model 9b --image shot.png "What is in this picture?"
.venv/bin/python ask.py --temp 0 -n 64 "Answer with the number only: 2 plus 2?"
```

`BONSAI_MODELS` overrides the model root, `BONSAI=9b` changes the default
pack. Answers stream token by token; `/reset` and `/exit` work in chat mode.

## Serve it

The ACP bridge needs an OpenAI-compatible endpoint; on this workstation that
is `mlx_server.py`, which answers `/v1/chat/completions` straight from the
MLX packs (one generation at a time, model stays loaded):

```sh
cd scripts/local-llm/bonsai
.venv/bin/python mlx_server.py            # 127.0.0.1:8090/v1
make serve                                # same, via make
```

For the DeepAI Code provider the server must be up whenever a prompt runs,
so it runs as a LaunchAgent that survives reboots and crashes:

```sh
launchctl bootstrap gui/$(id -u) \
  ~/Library/LaunchAgents/com.fluxibri.bonsai-serve.plist   # install
curl -s http://127.0.0.1:8090/healthz                     # check
launchctl bootout gui/$(id -u)/com.fluxibri.bonsai-serve  # stop
```

The agent holds roughly 7 GB of unified memory while running. Stop it before
memory-heavy work; `KeepAlive` restarts it on the next boot regardless.
Logs land in `~/Library/Logs/bonsai-serve.log`.

The bridge defaults to the same port, so no provider configuration is
needed. On the Jetson, port 8090 belongs to the power gate instead — same
port, different component behind it.

## Measured throughput

M2 Pro, 16 GB, 96-token answers:

| Variant | Tokens/s |
|---|---:|
| 27B with vision tower | 1.1 |
| 27B text pack (cold) | 3.5 |
| 27B text pack (warm, no memory pressure) | up to 12 |
| 9B multimodal | 6–27 |

Two effects dominate. Loading the vision tower pushes the host into swap and
collapses throughput. Within a single process the first token also pays for
Metal kernel compilation, so short one-shot calls look slower than they are;
use chat mode for repeated questions.

## Inkling 2 Mini as fallback

`scripts/local-llm/inkling/` keeps the earlier Inkling 2 Mini paths:

- `colab-inkling.sh` boots a headless Colab T4 session, installs Ollama,
  pulls the GGUF and runs `inkling_mini_colab.ipynb`. Free tier, no GPU cost.
- `l4` manages a GCP L4 VM (`g2-standard-4`) and an IAP tunnel to port 11434.
  It reads the project from `GCP_PROJECT`; a paid billing account is required
  before GPU quota can be raised.
- `startup.sh` provisions Ollama with 32K context and q8 KV cache on that VM.
- `suite.py` runs three fixed prompts against a local Ollama endpoint.

Both cloud paths are optional. Keep a local Ollama model unloaded while
running Bonsai: two large models on 16 GB of unified memory cut throughput
roughly in half.

## Boundaries

- The 262K context window is theoretical on 16 GB; the KV cache outgrows the
  weights long before the window is full. Plan for 16K–32K in practice.
- Inkling 2 Mini always emits thinking tokens; give it a token budget of at
  least 700 or the answer is truncated before the visible text starts.
- Both packs are third-party artifacts with their own licenses; check the
  pack before redistributing anything derived from it.

## Next steps

Raspberry Pi 5 (16 GB) and Jetson are the planned next hosts. Neither has
been evaluated with these packs yet, and the Pi will not run the 27B at
interactive speed on CPU. Treat any Pi or Jetson number as unmeasured until
it appears in this table.
