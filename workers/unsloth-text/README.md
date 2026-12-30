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
| Optional small text pilot | `mlx-community/gemma-4-12B-it-4bit` | `:8099` → backend `:8299` | Standalone test channel for contract checks and quick smoke runs |

`workers/apple-vision/start.sh` remains as a compatibility wrapper and now
starts this Unsloth worker. `scripts/setup.py --install-gate` renders the
production `com.fluxibri.vision` plist from
`deploy/hosts/workstation/com.fluxibri.vision.plist.template` and the optional
`com.fluxibri.unsloth` pilot plist from
`deploy/hosts/workstation/com.fluxibri.unsloth.plist.template`.

## Files

| File | Purpose |
|---|---|
| `worker_contract.py` | stdlib-only OpenAI-compatible HTTP/SSE contract, validation, error codes; no vendor imports |
| `unsloth_mlx.py` | vendor adapter for Unsloth Core / MLX / mlx-vlm / PIL and the MLX trainer/export path |
| `server.py` | thin executable entry point composing the contract with the Unsloth adapter |
| `start.sh` | `prepare`, `fetch`, `serve`, `proxy` commands |
| `../../scripts/unsloth_dataset.py` | central opt-in SFT dataset export from local Sessiond records and feedback labels |
| `../../scripts/unsloth_train.py` | Fluxibri CLI/validation/artifact manifest; calls the vendor adapter |
| `../../scripts/promote_unsloth_artifact.py` | verified node promotion/rollback with contract qualification (Lean-checked decisions) |
| `../../scripts/check_worker_contract.py` | content-free HTTP contract probe with `--runtime` profiles |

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
| `UNSLOTH_MODEL` | `mlx-community/gemma-4-12B-it-4bit` | cached model id or local model/adapter directory |
| `UNSLOTH_MODEL_NAME` | `unsloth-mlx` | OpenAI model alias for the pilot |
| `UNSLOTH_PORT` / `UNSLOTH_BACKEND_PORT` | `8099` / `8299` | optional pilot proxy and backend ports |
| `UNSLOTH_MAX_SEQ_LENGTH` / `UNSLOTH_MAX_KV_SIZE` | `8192` / `8192` | model context / text KV window |
| `UNSLOTH_PREFILL_STEP_SIZE` | `512` | prefill step size |
| `UNSLOTH_MAX_REQUEST_BYTES` | `8388608` (pilot), `33554432` (vision plist) | request body limit (413 above) |
| `UNSLOTH_MAX_OUTPUT_TOKENS` | `8192` | per-request completion limit |
| `FLUXIBRI_ON_DEMAND_IDLE_SECONDS` | `900` | idle stop window for the proxy |
| `FLUXIBRI_ON_DEMAND_START_TIMEOUT` | `300` | backend cold-start deadline |
| `FLUXIBRI_MLX_PREFIX_CACHE` | enabled (`1`) | single-slot bounded text prefix cache for Carrier/system prompts (`0`/`false`/`off` disables; image requests always bypass) |

## Worker contract

- `GET /healthz` / `GET /health`: status, model alias, backend, version,
  `model_ready: true`, capabilities (`vision` reflects the loaded model)
- `GET /v1/models`: one model entry with capabilities
- `GET /v1/props`: minimal model/context metadata
- `POST /v1/chat/completions`: `stream=false` JSON or `stream=true` SSE;
  OpenAI tool calls (Gemma 4 uses `mlx_vlm`'s `gemma4` parser, other models
  fall back to common JSON/`<|python_tag|>` formats); `stop`,
  `max_tokens`/`max_completion_tokens`, `temperature`, `top_p`, `top_k`,
  `logit_bias`, `chat_template_kwargs`; JSON and `stream_options.include_usage`
  SSE `usage` payloads expose `prompt_tokens_details.cached_tokens`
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

## Central fine-tuning dataset, training and node artifacts

Remote workers are stateless; every conversation and explicit `fluxibri
feedback gut|schlecht` label lands in the workstation's local Sessiond state
directory (`~/.fluxibri/state`). Unsloth is a training/inference library, not
a telemetry collector, so no prompts or answers are sent to it or written to
gate/worker logs. Instead, an operator exports a local, opt-in dataset from
the central state directory:

```sh
# Explicit "gut" labels only (default); writes train.jsonl/eval.jsonl/manifest.json
python3 scripts/unsloth_dataset.py \
    --output ~/.fluxibri/training/household --overwrite

# Broader opt-in: include unlabeled clean turns (bad ones stay excluded)
python3 scripts/unsloth_dataset.py \
    --output ~/.fluxibri/training/all --labels all --context-turns 1 --overwrite
```

The exporter refuses output paths inside the Git repository, writes files
with mode `0600` in a `0700` directory, excludes failed, empty, memory-only
(default) and bad-labelled turns, deduplicates examples and splits train/eval
deterministically by session/turn id. Its manifest contains counts, splits
and file hashes only. Outputs stay local operator data.

Train from a dataset directory (the exporter's `eval.jsonl` is picked up
automatically) and export GGUF artifacts for llama.cpp nodes in the same
run:

```sh
workers/unsloth-text/.venv/bin/python scripts/unsloth_train.py \
    --model mlx-community/gemma-4-12B-it-4bit \
    --dataset ~/.fluxibri/training/household \
    --output models/unsloth-adapters/demo \
    --max-steps 4 --batch-size 1 --max-seq-length 256 \
    --export-gguf --gguf-method q8_0
```

Each JSONL line is `{"messages":[...]}` or `{"text":"..."}`; a plain JSONL
file still works. The script defaults to offline mode and `report_to="none"`;
pass `--allow-download` only when an operator intentionally downloads a
missing model. Adapters are saved under the output directory with tokenizer
and config files. `--export-gguf` invokes Unsloth's llama.cpp export path;
`fast_quantized`/`q8_0` is the quick Q8_0 path, `quantized`/`q4_k_m` selects
a smaller Q4_K_M artifact (Unsloth may need the helper/imatrix assets; first
use can require `git`, `cmake` and operator network access).

Every run writes `artifact.json` with content-free provenance and hashes:

- `unsloth_core_mlx`: pass the artifact directory as `UNSLOTH_MODEL` or
  `--model` to serve the adapter on the Mac worker.
- `llama_cpp`: GGUF files for Jetson CUDA and T14s Hexagon/CPU llama.cpp
  nodes. Copy to the node's configured model path and run the normal
  readiness/contract/quality checks before switching the Powergate channel.
  Pi vision/audio and specialist Mac workers still use their native engines
  because Unsloth has no serving runtime for them.

Verified GGUF promotion to a configured node target:

```sh
python3 scripts/promote_unsloth_artifact.py --list-targets
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo --target jetson:qwen3.5-4b --verify-only
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo --target jetson:qwen3.5-4b \
  --confirm --restart --qualify-base http://127.0.0.1:8080 --qualify-model qwen3.5-4b
# rollback restores the sidecar-verified previous model
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo --target jetson:qwen3.5-4b \
  --rollback --confirm --restart
```

The promoter verifies local hashes, uploads to a temporary remote path,
checks the remote hash, backs up an existing model with a sidecar hash, and
writes a content-free local promotion record. The allow/refuse decision is
implemented once in `fluxibri/artifact_promotion.py` and mirrored by the Lean
specification `verification/ArtifactPromotion.lean`. `check_worker_contract.py
--runtime llama-cpp` records whether the token-count endpoint is advertised;
404/405/501 is accepted as "not advertised" for llama.cpp while strict
Unsloth MLX profiles still require exact `/v1/responses/input_tokens`.

Keep only one large model resident while training on a 16 GB Mac; stop/idle
the production Gemma backend first and never train beside a second large
worker. Model weights, adapters, datasets and manifests stay outside Git.

## Fleet boundaries

- **Mac M2 Pro 16 GB:** production unified Gemma 4 12B text+vision and the
  small pilot run on Unsloth Core MLX. Do not keep two large models resident;
  the on-demand proxy owns idle release.
- **Jetson Orin Nano 8 GB:** already serves the Unsloth Dynamic QAT GGUF pack
  `gemma-4-E2B-it-qat-GGUF:UD-Q4_K_XL` through CUDA `llama.cpp`; new GGUF
  artifacts come from the Mac Unsloth training/export workflow and are copied
  to the node after qualification. Unsloth Core is not a replacement serving
  runtime there.
- **T14s Snapdragon:** `qwen3.5-4b` / `qwen3.5-9b` (Hexagon NPU) and `qwen4-35b-a3b` (CPU) use
  Unsloth GGUF packs with llama.cpp; the Hexagon/Qualcomm runtime remains
  platform-specific. LFM3 and Dust remain specialist packs. New GGUF artifacts
  follow the same central Mac export and node-qualification path.
- **Pi 5:** Vosk ASR, AX8850 vision and TTS workers have no Unsloth runtime;
  they stay on their native engines. Mac image/pixel-art/MFLUX workers also
  remain specialist workers.

## Licenses

`unsloth` Core is Apache-2.0; `unsloth_zoo` is published as
LGPL-3.0-or-later (some upstream MLX source headers mention AGPL-3.0 — check
that discrepancy before redistributing a bundled environment). `mlx-lm` and
`mlx-vlm` are MIT. Unsloth Studio/Desktop are AGPL-3.0 and are not used.
Model licenses remain separate; this repository stores no weights.
