---
title: "Models"
summary: "What runs where, how it is installed, and how fast it actually goes"
updated: 2026-11-25
---

# Models

Two tiers. The gate picks one per request and never loads or swaps a model
itself. On the Jetson both are served by llama.cpp; on the workstation by
[mlx_server.py](../scripts/local-llm/bonsai/mlx_server.py), which exposes the
same OpenAI surface on the same port.

## Catalog

| Tier | Model | Weights | Why |
|---|---|---|---|
| large | Bonsai 2.5 27B (ternary, PrismML) | ~7.3 GB text pack | Best quality per watt; decoding is bandwidth-bound, which suits a small host |
| small | Bonsai 2 9B | ~3.4 GB | Cheaper per token for short answers |

Both are Apache 2.0. The 27B pack is ternary (`{-1, 0, +1}` with group-128
FP16 scales, 1.76 bits per weight, Hadamard-rotated basis) on a Qwen3.8-27B
base, 262 144 token context, text and image input.

> **Ollama cannot serve the ternary 27B.** It loads the tensors and emits
> gibberish instead of failing. Use llama.cpp builds with ternary support
> (PrismML) or MLX on Apple Silicon. This is a silent-corruption trap, not a
> performance note.

## Names

The gate sends whatever `MODEL_SMALL` / `MODEL_LARGE` say (defaults
`bonsai-9b`, `bonsai-27b`). They must match the `--alias` the llama.cpp
server was started with, otherwise the upstream rejects the rewritten request.
The MLX server answers to both names.

## Measured

Apple M2 Pro, 16 GB, MLX, unless noted. The number is wall time divided by
generated tokens, so it includes prefill — that is what a turn feels like, not
a kernel benchmark.

| Config | Decode | Note |
|---|---|---|
| 27B text pack, warm | 7.5–10.3 tok/s | 96-token answer, 9.2 s (2026-11-25) |
| 27B text pack, cold | ~3.5 tok/s | first call pays model load and kernel compilation |
| 27B vision tower loaded | 1.1 tok/s | pushes a 16 GB host into swap |
| 9B multimodal | 6–27 tok/s | image input via `ask.py --image` |
| MTP draft head | 0.5 tok/s | slower than plain decoding at these sizes; leave it off |

These agree with third-party benchmarks for the same pack (7.7–9.0 tok/s on a
32 GB M2 Pro; published 12–21 tok/s figures are estimates that assume no
memory pressure). The real lever is swap: a 16 GB host with the model resident
has roughly 1 GB left, and every pageout is a stalled token.

Jetson Orin numbers do not exist yet. Memory bandwidth is in the same class as
the M2 Pro, so decode should land in a similar range and prefill should be
worse. Treat any figure you have not measured on the Jetson as unknown.

## Install (Apple Silicon)

Prerequisites: macOS on Apple Silicon with 16 GB unified memory or more, `uv`,
and ~11 GB of disk for both packs.

```sh
cd scripts/local-llm/bonsai
uv venv .venv --python 3.12
uv pip install --python .venv/bin/python -r requirements.txt

.venv/bin/hf download prism-ml/Ternary-Bonsai-2-9B-mlx-2bit \
  --local-dir "$(git rev-parse --show-toplevel)/models/bonsai-9b-mlx"
.venv/bin/hf download prism-ml/Ternary-Bonsai-2.5-27B-mlx-2bit \
  --local-dir "$(git rev-parse --show-toplevel)/models/bonsai-25-mlx"
```

`models/` is ignored by Git. Weight files must never be committed.

### Derive the text pack from the full 27B pack

The published 27B pack carries an FP16 vision tower in addition to the language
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

The ACP bridge needs an OpenAI-compatible endpoint; on this workstation that is
`mlx_server.py`, which answers `/v1/chat/completions` straight from the MLX
packs (one generation at a time, model stays loaded):

```sh
cd scripts/local-llm/bonsai
.venv/bin/python mlx_server.py            # 127.0.0.1:8090/v1
make serve                                # same, via make
```

For the DeepAI Code provider the server must be up whenever a prompt runs, so
it runs as a LaunchAgent that survives reboots and crashes:

```sh
launchctl bootstrap gui/$(id -u) \
  ~/Library/LaunchAgents/com.fluxibri.bonsai-serve.plist   # install
curl -s http://127.0.0.1:8090/healthz                     # check
launchctl bootout gui/$(id -u)/com.fluxibri.bonsai-serve  # stop
```

`make doctor` checks this server and lists the models it answers to.

The agent holds roughly 7–10 GB of unified memory while running. Stop it before
memory-heavy work; `KeepAlive` restarts it on the next boot regardless. Logs
land in `~/Library/Logs/bonsai-serve.log`.

The bridge defaults to the same port, so no provider configuration is needed.
On the Jetson, port 8090 belongs to the power gate instead — same port,
different component behind it.

## Boundaries

- The 262K context window is theoretical on 16 GB; the KV cache outgrows the
  weights long before the window is full. Plan for 16K–32K in practice. At 16K
  the same host decodes ~15 % slower than at 1K.
- One generation at a time. A second request waits for the lock; the gate's
  token caps exist to keep that wait short.
- Both packs are third-party artifacts with their own licenses; check the pack
  before redistributing anything derived from it.
- Raspberry Pi 5 (16 GB) is a planned host and will not run the 27B at
  interactive speed on CPU. Treat any Pi or Jetson number as unmeasured until
  it appears in the table above.
