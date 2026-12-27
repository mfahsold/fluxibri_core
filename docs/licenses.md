---
title: Licenses
description: Fluxibri source is MIT licensed. Review separate licenses for archived components, local model weights, voice workers, and optional external services.
updated: 2026-12-27
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Legal</div>

# Licenses

Fluxibri source is MIT licensed. Review separate licenses for archived components, local model weights, voice workers, and optional external services.

</div>

What this house is built from, and what each piece asks of us. Checked
2026-12-27 against upstream metadata and local notices; re-run the audit
whenever a component moves.

| Component | Role | License | Boundary in Fluxibri |
|---|---|---|---|
| Fluxibri (this repo) | Powergate, harness, voice runtime, clients | **MIT** (`LICENSE`) | permissive: use, modify, and redistribute with the copyright notice |
| haru-4b & VibeVoice codec (in `archive/`) | retired end-to-end voice research | **Apache-2.0** | archived only, never installed or started (`archive/THIRD_PARTY_NOTICES.md`) |
| Vosk (`vosk-model-de-0.21`) | speech recognition on Pi 5 (`:8086`) | **Apache-2.0** | library + weights staged outside Git |
| tiny-voca-de + Vocos filter | baseline German TTS on Pi 5 (`:8085`) | **Apache-2.0** / **MIT** | artifacts outside Git; output carries upstream AI-generated watermark |
| sanoTTS (`ampixa/sanoTTS`, `sanotts[piper]`) | optional German TTS on Pi 5 (`:8186`) | **MIT** (core) / **GPL-3.0** (upstream repo & `piper-tts`; per-voice dataset terms) | isolated inside its own Pi 5 worker behind `POST /tts`; no copyleft enters Powergate or this repo |
| Phonon (`gradium/phonon-40m-de` + `ptts`) | optional German TTS on Pi 5 (`:8185`) | **CC BY-NC 4.0** (gated German 40M; public English 31M **Apache-2.0**) | non-commercial weights staged outside Git and served behind `POST /tts` |
| espeak-ng (`espeakng_loader`) | phonemizer inside Pi TTS | **GPL-2.0+** | loaded only inside the Pi TTS process; never linked by Powergate |
| Smart Turn v3 (`pipecat-ai/smart-turn-v3`) | optional offline neural end-of-turn detector | **BSD-2-Clause** | staged offline with SHA-256 verification inside the isolated `voice/turn_worker_process.py` sidecar |
| ATD-Nano (`anandh8x/ATD-Nano`) | optional offline neural turn & barge-in detector | **Apache-2.0** | staged offline with SHA-256 verification inside the isolated `voice/turn_worker_process.py` sidecar |
| llama.cpp | GGUF / CUDA / NPU model servers | **MIT** | permissive; separate worker process |
| MLX, mlx-lm, mlx-vlm, transformers, huggingface-hub, jinja2 | workstation MLX runtime | **MIT / Apache-2.0** mix | permissive; isolated in worker virtualenv |
| Unsloth Core (`unsloth`) | optional workstation MLX runtime & LoRA/QLoRA trainer | **Apache-2.0** (Core only; Studio/Desktop `AGPL-3.0` is not used) | isolated in worker/training virtualenv behind the OpenAI worker contract |
| Trafilatura (+ lxml, courlan, justext, htmldate) | optional web-page text extraction | **Apache-2.0** (lxml **BSD**) | optional dependency; stdlib extractor works without it |
| DeskDive (`v0.4.2`) | optional local desktop control tool | **MIT OR Apache-2.0** | installed separately from upstream releases; routed through Powergate HTTP API |
| SearXNG | optional self-hosted search door (`:8092`) | **AGPL-3.0** | separate Docker container reached strictly over HTTP JSON; copyleft stays in that container |
| EdgeEver (`ghcr.io/tianma-if/edgeever`) | optional collaborative notebook workspace | **AGPL-3.0** | separate Docker container reached strictly over HTTP/MCP (`/mcp`); nothing copied or linked into MIT `fluxibri_core` |

## The line that matters

Fluxibri is MIT so Powergate, the harness, and the voice runtime stay freely
usable, forkable, and extendable. Model weights, voice engines, trainers, and
optional external services keep their own licenses and are reached strictly
across open seams — OpenAI-shaped HTTP, MCP, Unix sockets, or isolated
subprocesses. No copyleft or non-commercial terms cross into this repository's
MIT source, and model weights remain operator artifacts outside Git (see
`models/README.md`).

## Checked against

- Local notices: `LICENSE`, `archive/LICENSE`, `archive/THIRD_PARTY_NOTICES.md`, `deploy/optional/edgeever/README.md`, `docs/decisions.md`
- Upstream releases and model cards: `ggml-org/llama.cpp`, `searxng/searxng`, `tianma-if/edgeever`, `lymvista/DeskDive`, `unslothai/unsloth`, `ampixa/sanoTTS`, `gradium/phonon-40m-de`, `pipecat-ai/smart-turn-v3`, `anandh8x/ATD-Nano`, and PyPI metadata
