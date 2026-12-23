# Unsloth Core MLX worker

Bare-metal, headless runtime using the `unsloth` Core package on Apple MLX.
It is a replaceable worker behind the normal Fluxibri worker contract, not a
new control plane:

- no Unsloth Studio/Desktop, no web UI, no built-in agent tools, no LAN listener
- offline by default: `HF_HUB_OFFLINE=1`, `TRANSFORMERS_OFFLINE=1`; model
  downloads are an explicit `start.sh fetch` step
- single-threaded: MLX work stays on the thread that loaded the model
- Powergate remains the admission, energy and routing authority; Sessiond owns
  conversations and leases; `workers/on_demand.py` owns start/idle/unload

## Two configurations

| Configuration | Model | Address | Role |
|---|---|---|---|
| Production unified text + vision | `mlx-community/gemma-4-12B-it-4bit` | `:8090` → backend `:8290` | Replaces the old `mlx_vlm server` backend behind `com.fluxibri.vision`; keeps the same model id, `logit_bias`, tools, streaming, vision and token counting |
| Optional small text pilot | `mlx-community/Llama-3.2-1B-Instruct-4bit` | `:8099` → backend `:8299` | Standalone test channel for contract checks and quick smoke runs |

`workers/apple-vision/start.sh` remains as a compatibility wrapper and now
starts this Unsloth worker. `scripts/setup.py --install-gate` renders the
production `com.fluxibri.vision` plist from
`deploy/hosts/workstation/com.fluxibri.vision.plist.template` and the optional
`com.fluxibri.unsloth` pilot plist from
`deploy/hosts/workstation/com.fluxibri.unsloth.plist.template`.

## Files

| File | Purpose |
|---|---|
| `server.py` | stdlib OpenAI-compatible HTTP server + Unsloth Core MLX engine adapter |
| `start.sh` | `prepare`, `fetch`, `serve`, `proxy` commands |
| `../../scripts/unsloth_train.py` | small LoRA/QLoRA training with Unsloth Core on MLX |
| `../../scripts/check_worker_contract.py` | content-free HTTP contract probe |

The worker is in `workers/unsloth-text/`; `.venv/`, downloaded model files and
compiled caches (`~/.cache/fluxibri/unsloth-compiled/`) are local operator
artifacts ignored by Git.

## Prepare and run

```sh
workers/unsloth-text/start.sh prepare   # uv venv --python 3.12 + pinned unsloth
workers/unsloth-text/start.sh fetch     # explicit operator download (network)
workers/unsloth-text/start.sh proxy     # optional pilot: :8099 -> :8299
# or foreground backend for debugging:
workers/unsloth-text/start.sh serve
```

The production unified worker is normally started through the LaunchAgent:

```sh
python3 scripts/setup.py --install-gate
# or re-render/restart only the vision agent while testing:
workers/unsloth-text/.venv/bin/python workers/unsloth-text/server.py \
  --host 127.0.0.1 --port 8290 \
  --model mlx-community/gemma-4-12B-it-4bit \
  --model-name mlx-community/gemma-4-12B-it-4bit \
  --max-seq-length 8192 --max-kv-size 8192 --prefill-step-size 512 \
  --max-request-bytes 33554432
```

Environment overrides for `start.sh` / the pilot:

| Variable | Default | Meaning |
|---|---|---|
| `UNSLOTH_VERSION` | `2026.12.14` | pinned Core package version |
| `UNSLOTH_MODEL` | `mlx-community/Llama-3.2-1B-Instruct-4bit` | cached model id or local model/adapter directory |
| `UNSLOTH_MODEL_NAME` | `unsloth-mlx` | OpenAI model alias for the pilot |
| `UNSLOTH_PORT` / `UNSLOTH_BACKEND_PORT` | `8099` / `8299` | optional pilot proxy and backend ports |
| `UNSLOTH_MAX_SEQ_LENGTH` / `UNSLOTH_MAX_KV_SIZE` | `8192` / `8192` | model context / text KV window |
| `UNSLOTH_PREFILL_STEP_SIZE` | `512` | prefill step size |
| `UNSLOTH_MAX_REQUEST_BYTES` | `8388608` (pilot), `33554432` (vision plist) | request body limit (413 above) |
| `UNSLOTH_MAX_OUTPUT_TOKENS` | `8192` | per-request completion limit |
| `FLUXIBRI_ON_DEMAND_IDLE_SECONDS` | `900` | idle stop window for the proxy |
| `FLUXIBRI_ON_DEMAND_START_TIMEOUT` | `300` | backend cold-start deadline |

## Worker contract

- `GET /healthz` / `GET /health`: status, model alias, backend, version,
  `model_ready: true`, capabilities (`vision` reflects the loaded model)
- `GET /v1/models`: one model entry with capabilities
- `GET /v1/props`: minimal model/context metadata
- `POST /v1/chat/completions`: `stream=false` JSON or `stream=true` SSE;
  OpenAI tool calls (Gemma 4 uses `mlx_vlm`'s `gemma4` parser, other models
  fall back to common JSON/`<|python_tag|>` formats); `stop`,
  `max_tokens`/`max_completion_tokens`, `temperature`, `top_p`, `top_k`,
  `logit_bias`, `chat_template_kwargs`
- `POST /v1/chat/completions/input_tokens` and
  `POST /v1/responses/input_tokens`: exact prompt token count for Powergate's
  `chat` / `responses` context counters (`{"input_tokens": N}`)
- vision models accept inline `data:image/...;base64,...` content parts on
  user messages; one image per request; remote HTTP image URLs are refused
  with `400 unsupported_content` so the worker never fetches content
- audio and embeddings are not served here
- errors are JSON `{"error":{"message","type","code"}}` plus
  `X-Fluxibri-Error-Code` (`invalid_request`, `unsupported_content`,
  `context_length_exceeded`, `invalid_max_tokens`, `invalid_logit_bias`,
  `request_too_large`, `invalid_json`, `unsupported_tools`, `empty_answer`,
  `generation_failed`, ...)

Validate a running worker without printing prompts or answers:

```sh
python3 scripts/check_worker_contract.py --base http://127.0.0.1:8290 \
    --model mlx-community/gemma-4-12B-it-4bit --require-tools
```

## Small training smoke and GGUF export

```sh
workers/unsloth-text/.venv/bin/python scripts/unsloth_train.py \
    --model mlx-community/Llama-3.2-1B-Instruct-4bit \
    --dataset /path/to/local-train.jsonl \
    --output models/unsloth-adapters/demo \
    --max-steps 4 --batch-size 1 --max-seq-length 256
```

Each JSONL line is `{"messages":[...]}` or `{"text":"..."}`. The script
defaults to offline mode; pass `--allow-download` only when an operator
intentionally downloads a missing model. Adapters are saved with
`adapters.safetensors`, `adapter_config.json` and tokenizer files under the
output directory; `--export-gguf` additionally invokes Unsloth's llama.cpp
export path (`fast_quantized` Q8_0 by default, needs `git`/`cmake` for the
first helper build under `~/.unsloth`).

## Fleet boundaries

- **Mac M2 Pro 16 GB:** production unified Gemma 4 12B text+vision and the
  small pilot run on Unsloth Core MLX. Do not keep two large models resident;
  the on-demand proxy owns idle release.
- **Jetson Orin Nano 8 GB:** already serves the Unsloth Dynamic QAT GGUF pack
  `gemma-4-E2B-it-qat-GGUF:UD-Q4_K_XL` through CUDA `llama.cpp`; Unsloth Core
  there is an offline QLoRA → GGUF export path, not a faster serving runtime.
- **T14s Snapdragon:** `qwen3-8b` (Hexagon NPU) and `qwen4-35b-a3b` (CPU) use
  Unsloth GGUF packs with llama.cpp; the Hexagon/Qualcomm runtime remains
  platform-specific. LFM3 and Dust remain specialist packs.
- **Pi 5:** Vosk ASR, AX8850 vision and TTS workers have no Unsloth runtime;
  they stay on their native engines. Mac image/pixel-art/MFLUX workers also
  remain specialist workers.

## Licenses

`unsloth` Core is Apache-2.0; `unsloth_zoo` is published as
LGPL-3.0-or-later (some upstream MLX source headers mention AGPL-3.0 — check
that discrepancy before redistributing a bundled environment). `mlx-lm` and
`mlx-vlm` are MIT. Unsloth Studio/Desktop are AGPL-3.0 and are not used.
Model licenses remain separate; this repository stores no weights.
