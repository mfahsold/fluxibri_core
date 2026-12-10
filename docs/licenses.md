---
description: Fluxibri source is MIT licensed. Review separate licenses for archived components, local model weights, voice workers, and search services.
---

# Licenses

What this house is built from, and what each piece asks of us. Checked
2026-12-10 against the live upstreams; re-run the audit when a component
moves.

| Component | Role | License | What it means here |
|---|---|---|---|
| Fluxibri (this repo) | gate, harness tooling | **MIT** (`LICENSE`) | permissive: use, modify and redistribute, keeping the copyright notice |
| haru-4b (upstream, archived in `archive/`) | retired end-to-end voice model and upstream implementations | **Apache-2.0** | permissive; archived research only, not installed or started by Fluxibri Voice. The active `voice/` runtime is part of this repository under MIT |
| VibeVoice codec (in `archive/`) | acoustic tokenizer of the retired tier | Apache-2.0 | included upstream, notices in `archive/THIRD_PARTY_NOTICES.md` |
| vosk (`vosk-model-de-0.21`) | the chain's ear, on the Pi | **Apache-2.0** | model + library; weights downloaded outside Git (rule 4) |
| tiny-voca-de (code v0.1.2 + model v0.1.1 + Vocos big) | the chain's mouth, on the Pi | **Apache-2.0** | 4.5 M-parameter ONNX model and 54 MB post-filter, artifacts from GitHub releases, outside Git; output carries the upstream AI-generated watermark |
| Vocos architecture / big filter source | post-filter inside `pi-tts` | **MIT** | re-implemented by tiny-voca-de; big filter fine-tuned from `charactr/vocos-mel-24khz` (MIT), see upstream README |
| espeak-ng (via `espeakng_loader`) | phonemizer inside the TTS worker | **GPL-2.0+** | it is `dlopen`ed only inside the Pi's `pi-tts` process — the gate links nothing, so GPL stays where it runs and never crosses into `powergate/` |
| omarchy-local-ai (upstream) | engine we contribute to | **MIT** | permissive; our PR stack keeps its own files MIT-compatible |
| Omarchy | host OS flavor | **MIT** | permissive |
| llama.cpp (Jetson, Pi) | model servers | **MIT** | permissive |
| Bonsai 2.5-27B / 2-9B packs | weights + runtime | **Apache-2.0** (`models/*/NOTICE.txt`) | permissive; attribution notice shipped with the pack |
| Qwen3-4B (GGUF) | Omarchy-channel weights | **Apache-2.0** | permissive |
| MLX, mlx-lm, mlx-vlm, transformers, huggingface-hub, jinja2 | workstation model runtime | MIT/Apache-2.0 mix (PyPI metadata) | permissive; pinned in `requirements.txt` |
| Trafilatura (+ lxml, courlan, justext, htmldate) | main-text extraction in the search path (optional) | **Apache-2.0** (lxml BSD) | permissive; imported when present, the stdlib extractor keeps the runtime working without it |
| SearXNG | self-hosted search door on the T14s (`:8092`) | **AGPL-3.0** | runs as its own Docker service; its copyleft stays in that container, Fluxibri only speaks its HTTP JSON |

## The line that matters

Fluxibri is MIT so the gate, the harness and the voice runtime stay freely
usable, forkable and extendable by the household and by the community. The
models, the voice stack and the engines behind it keep their own
Apache/MIT/AGPL terms *and are reached over open interfaces only* - an
OpenAI-shaped HTTP endpoint or a unix socket. That keeps each license in its
own box: MIT governs this repository's source, the components keep theirs;
none of them bleeds into the others. Weights are artifacts outside Git (see
`models/README.md`) and are not redistributed by this repository.

## Checked against

- PyPI (pinned dependencies, `workers/apple-text/requirements.txt`,
  `trafilatura` and its dependencies)
- GitHub: omacom/omarchy, omacom/omarchy-local-ai, ggml-org/llama.cpp,
  searxng/searxng
- HuggingFace: Qwen/Qwen3-4B-GGUF
- Local files: `LICENSE`, `models/*/NOTICE.txt`, `archive/LICENSE` +
  `archive/THIRD_PARTY_NOTICES.md`
