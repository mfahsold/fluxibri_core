---
title: Unsloth Core MLX, GGUF training and artifact promotion
description: The Fluxibri text-worker fleet path from opt-in household data export through LoRA/QLoRA training, MLX/GGUF artifacts and hash-verified node promotion with rollback.
updated: 2026-12-24
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Training</div>

# Unsloth Core MLX, GGUF training and artifact promotion

The Fluxibri text-worker fleet path from opt-in household data export through LoRA/QLoRA training, MLX/GGUF artifacts and hash-verified node promotion with rollback.

</div>

This page collects the text-worker fleet workflow in one place: the unified Mac
worker on Unsloth Core MLX, opt-in household fine-tuning data, MLX/GGUF
artifacts, and hash-verified promotion with rollback. Powergate remains the
sole admission and routing authority; Unsloth is a local training/inference
library, never a telemetry backend or cloud fallback.

## Runtime map

| Lane | Serving runtime | Artifact / model |
|---|---|---|
| Mac unified text + vision `:8090` | Unsloth Core MLX (`workers/unsloth-text/server.py`) behind `on_demand.py` | `mlx-community/gemma-4-12B-it-4bit` |
| Mac optional text pilot `:8099` | Same Unsloth worker, separate channel | `mlx-community/gemma-4-12B-it-4bit` |
| Jetson Orin Nano `:8080` | CUDA `llama-server` behind `on_demand.py` | Unsloth Dynamic QAT GGUF `gemma-4-E2B-it-qat-GGUF:UD-Q4_K_XL` |
| T14s `:8098` / `:8089` | Hexagon NPU / ARM CPU `llama.cpp` behind `on_demand.py` | Unsloth GGUFs `qwen3.5-4b`, `qwen3.5-9b`, `qwen4-35b-a3b` |
| Pi 5 vision / ASR / TTS | AX8850 NPU / Vosk / sanoTTS / Phonon / tiny-voca-de | hardware-specific packs; Unsloth has no runtime for these engines |

The unified Mac worker is split into a stdlib-only Fluxibri contract
(`workers/unsloth-text/worker_contract.py`), a vendor adapter
(`workers/unsloth-text/unsloth_mlx.py` for Unsloth/MLX/PIL and training) and a
thin `workers/unsloth-text/server.py`. The worker exposes the same
`/v1/chat/completions`, streaming, vision, tool-call, `responses` token-count
and `chat` token-count contract as the rest of the fleet. See the
[worker README](https://github.com/mfahsold/fluxibri_core/blob/main/workers/unsloth-text/README.md)
for runtime setup and environment controls.

## Opt-in household data export

Durable conversations and explicit feedback labels live in the local Sessiond
state (`~/.fluxibri/state/sessions`); prompts and answers never enter gate or
worker logs. Export training data locally with `scripts/unsloth_dataset.py`:

```bash
# Default: only explicitly good-labelled turns; manifest has counts/hashes only
python3 scripts/unsloth_dataset.py \
  --output ~/.fluxibri/training/household --overwrite

# Broader set: clean unlabeled turns too; bad labels still excluded
python3 scripts/unsloth_dataset.py \
  --output ~/.fluxibri/training/all --labels all --context-turns 1 --overwrite
```

The exporter writes outside Git, uses `0700`/`0600` permissions, excludes
failed/empty/memory-only/bad turns, deduplicates, and makes deterministic
`train.jsonl`/`eval.jsonl` splits. Its manifest records counts and hashes
only; no prompt or answer text is copied into manifests or diagnostics.

## Train and export artifacts

Use the Unsloth virtualenv on the Mac and keep only one large model resident
on a 16 GB workstation (stop the production Gemma backend first):

```bash
workers/unsloth-text/.venv/bin/python scripts/unsloth_train.py \
  --model mlx-community/gemma-4-12B-it-4bit \
  --dataset ~/.fluxibri/training/household \
  --output models/unsloth-adapters/demo \
  --max-steps 4 --batch-size 1 --max-seq-length 256 \
  --export-gguf --gguf-method q8_0
```

`scripts/unsloth_train.py` consumes a dataset directory or plain JSONL, picks
up `eval.jsonl` automatically, forces offline `report_to="none"`, supports
llama.cpp quantization names (for example `q8_0`, `q4_k_m`) for GGUF export
and writes an `artifact.json` manifest with adapter/GGUF file hashes and
serving metadata. Pass the adapter output directory as `UNSLOTH_MODEL` for
the Mac worker. Downloaded base packs, adapters and GGUF outputs stay outside
Git under ignored model directories.

## Verify, promote and roll back

Node profiles declare explicit GGUF targets (`artifact_targets` in
`deploy/hosts/*/install.json`; Jetson `qwen3.5-4b`, T14s `qwen3.5-4b` / `qwen3.5-9b`). Use the
promoter only with an explicit confirmation:

```bash
python3 scripts/promote_unsloth_artifact.py --list-targets
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo \
  --target jetson:qwen3.5-4b --verify-only

python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo \
  --target jetson:qwen3.5-4b --confirm --restart \
  --qualify-base http://127.0.0.1:8080 --qualify-model qwen3.5-4b

python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo \
  --target jetson:qwen3.5-4b --rollback --confirm --restart
```

The promoter verifies local manifest hashes, uploads to a temporary remote
path, verifies remote size/hash, backs up the existing model with a
hash-verified sidecar, atomically replaces the model and writes a content-free
record under `~/.fluxibri/training/promotions/`. A failed qualification with
`--qualify-base`/`--qualify-model` restores the previous model when a backup
exists. Rollback accepts only a sidecar-verified backup. The pure decisions in
`fluxibri/artifact_promotion.py` are mirrored and proved in
`verification/ArtifactPromotion.lean` (`make verify-lean`).

The content-free contract probe (`scripts/check_worker_contract.py`) supports
`--runtime auto|unsloth-mlx|llama-cpp|generic`: llama.cpp builds that do not
advertise the token-count endpoint (`404`/`405`/`501`) are recorded as
`token_count_supported=false`, while strict Unsloth MLX profiles still require
`/v1/responses/input_tokens`. No model text, credentials or live host
inventory enters promotion records or diagnostics.

## Boundaries and verification

- **One authority.** Powergate owns admission, routing, energy and slots;
  workers own their local runtimes. Unsloth does not add a control plane,
  hosted provider or telemetry backend.
- **Privacy.** Datasets, adapters and manifests stay local; prompts and
  answers remain in Sessiond records. Do not commit weights, caches, tokens
  or live inventories.
- **Licences.** Review the pinned Unsloth, MLX and model-pack licences before
  redistribution; keep attribution with deployed weights.
- **Memory.** A 16 GB Mac must not run two large resident text models at once;
  unload the on-demand backend before training or loading another pack.

Relevant verification and references:

```bash
make verify-local
make verify-lean
python3 scripts/check_worker_contract.py --help
python3 -m unittest discover -s tests/session -p 'test_unsloth_worker.py'
```

See also [Operations: Run the Unsloth Core workers](operations.md#run-the-unsloth-core-mlx-workers-unified-gemma-text-pilot),
[hardware and measurements](models.md), and the
[decisions record](decisions.md).
