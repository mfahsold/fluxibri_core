# Unsloth Core MLX text pilot

Bare-metal, headless text worker using only the `unsloth` Core package on
Apple MLX. It is a replaceable worker behind the normal Fluxibri worker
contract, not a new control plane:

- no Unsloth Studio/Desktop, no web UI, no built-in agent tools, no LAN listener
- binds `127.0.0.1:8099` behind the stdlib `workers/on_demand.py` proxy
- backend port `8299`; the proxy owns startup, idle stop and
  `POST /_fluxibri/unload`
- no network access while serving: `HF_HUB_OFFLINE=1` and
  `TRANSFORMERS_OFFLINE=1`; download a model only with the explicit `fetch` step
- one model per process, one generation at a time (MLX runs on the thread that
  loaded the model)
- Powergate remains the admission, energy and routing authority; Sessiond owns
  conversations and leases

## Files

| File | Purpose |
|---|---|
| `server.py` | stdlib OpenAI-compatible HTTP server + Unsloth Core MLX engine adapter |
| `start.sh` | `prepare`, `fetch`, `serve`, `proxy` commands |
| `../../scripts/unsloth_train.py` | small LoRA/QLoRA training with Unsloth Core on MLX |
| `../../scripts/check_worker_contract.py` | HTTP contract probe for health, models, chat, SSE, tools, errors, multimodal rejection |

The worker is in `workers/unsloth-text/`; `.venv/` and downloaded model files
are local operator artifacts and are ignored by Git.

## Prepare and run

```sh
workers/unsloth-text/start.sh prepare   # uv venv --python 3.12 + pinned unsloth
workers/unsloth-text/start.sh fetch     # explicit operator download (network)
workers/unsloth-text/start.sh proxy     # on-demand proxy :8099 -> backend :8299
# or foreground backend for debugging:
workers/unsloth-text/start.sh serve
```

Environment overrides:

| Variable | Default | Meaning |
|---|---|---|
| `UNSLOTH_VERSION` | `2026.12.14` | pinned Core package version |
| `UNSLOTH_MODEL` | `mlx-community/Llama-3.2-1B-Instruct-4bit` | cached model id or local model/adapter directory |
| `UNSLOTH_MODEL_NAME` | `unsloth-mlx` | OpenAI model alias returned by `/v1/models` |
| `UNSLOTH_PORT` / `UNSLOTH_BACKEND_PORT` | `8099` / `8299` | proxy and backend loopback ports |
| `UNSLOTH_MAX_SEQ_LENGTH` | `4096` | model/template context limit |
| `UNSLOTH_MAX_REQUEST_BYTES` | `8388608` | request body limit (413 above) |
| `UNSLOTH_MAX_OUTPUT_TOKENS` | `8192` | per-request completion limit |
| `FLUXIBRI_ON_DEMAND_IDLE_SECONDS` | `900` | idle stop window for the proxy |
| `FLUXIBRI_ON_DEMAND_START_TIMEOUT` | `300` | backend cold-start deadline |

To serve a trained adapter, pass its directory as `UNSLOTH_MODEL`; Unsloth
Core detects `adapter_config.json` and reloads it onto its recorded base model
from the local Hugging Face cache. The base model must already be cached.

## Worker contract

- `GET /healthz` / `GET /health`: status, model alias, backend, version,
  `model_ready: true`, capabilities
- `GET /v1/models`: one model entry with capabilities
- `GET /v1/props`: minimal model/context metadata
- `POST /v1/chat/completions`: `stream=false` JSON or `stream=true` SSE;
  OpenAI tool calls for common JSON/`<|python_tag|>` formats; `stop`,
  `max_tokens`/`max_completion_tokens`, `temperature`, `top_p`, `top_k`,
  `chat_template_kwargs`
- multimodal `image_url`/audio content is rejected with
  `400 unsupported_content`; the existing unified Gemma MLX worker remains the
  production vision path
- errors are JSON `{"error":{"message","type","code"}}` plus
  `X-Fluxibri-Error-Code` (`invalid_request`, `unsupported_content`,
  `context_length_exceeded`, `invalid_max_tokens`, `request_too_large`,
  `invalid_json`, `unsupported_tools`, `empty_answer`,
  `generation_failed`)

Validate a running worker without printing prompts or answers:

```sh
python3 scripts/check_worker_contract.py --base http://127.0.0.1:8099 \
    --model unsloth-mlx --expect-text-only
```

## Small training smoke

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
export path when its build prerequisites are present.

## Hardware and license boundaries

- **Mac M2 Pro 16 GB:** the pilot runtime and small LoRA/QLoRA fine-tunes are
  supported. Do not keep this model loaded beside Gemma 12B; use the on-demand
  proxy and unbind the production lane first.
- **Jetson Orin Nano 8 GB:** not a serving replacement. Keep llama.cpp CUDA;
  Unsloth Core on Jetson is only an offline QLoRA → GGUF experiment.
- **T14s / Pi 5:** keep the Hexagon NPU, AX8850, Vosk and TTS workers.
- `unsloth` Core is Apache-2.0; `unsloth_zoo` is published as
  LGPL-3.0-or-later (some upstream MLX source headers mention AGPL-3.0 — check
  that discrepancy before redistributing a bundled environment). `mlx-lm` and
  `mlx-vlm` are MIT. Unsloth Studio/Desktop are AGPL-3.0 and are not used.
  Model licenses remain separate; this repository stores no weights.
