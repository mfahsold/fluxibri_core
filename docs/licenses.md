# Licenses

What this house is built from, and what each piece asks of us. Checked
2026-12-06 against the live upstreams; re-run the audit when a component
moves.

| Component | Role | License | What it means here |
|---|---|---|---|
| Fluxibri (this repo) | gate, harness tooling | **AGPL-3.0** (`LICENSE`) | network-copyleft: running the gate as a service means the source of *this* repo stays available under AGPL |
| haru-4b (upstream, now in `guenther/`) | retired end-to-end voice model + the client/chain harness (separate process) | **Apache-2.0** | permissive; the gate never links it, so no license crosses the socket. The client and `haru_mlx.guenther` still run; Haru-4B itself is fallback only |
| VibeVoice codec (in `guenther/`) | acoustic tokenizer of the retired tier | Apache-2.0 | included upstream, notices in `guenther/THIRD_PARTY_NOTICES.md` |
| vosk (`vosk-model-de-0.21`) | the chain's ear, on the Pi | **Apache-2.0** | model + library; weights downloaded outside Git (rule 4) |
| tiny-voca-de | the chain's mouth, on the Pi | **Apache-2.0** | 4.5 M-parameter ONNX model, weights from its GitHub releases, outside Git |
| espeak-ng (via `espeakng_loader`) | phonemizer inside the TTS worker | **GPL-2.0+** | it is `dlopen`ed only inside the Pi's `pi-tts` process — the gate links nothing, so GPL stays where it runs and never crosses into `powergate/` |
| omarchy-local-ai (upstream) | engine we contribute to | **MIT** | permissive; our PR stack keeps its own files MIT-compatible |
| Omarchy | host OS flavor | **MIT** | permissive |
| llama.cpp (Jetson, Pi) | model servers | **MIT** | permissive |
| Bonsai 2.5-27B / 2-9B packs | weights + runtime | **Apache-2.0** (`models/*/NOTICE.txt`) | permissive; attribution notice shipped with the pack |
| Qwen3-4B (GGUF) | Omarchy-channel weights | **Apache-2.0** | permissive |
| MLX, mlx-lm, mlx-vlm, transformers, huggingface-hub, jinja2 | workstation model runtime | MIT/Apache-2.0 mix (PyPI metadata) | permissive; pinned in `requirements.txt` |

## The line that matters

Fluxibri is AGPL because the gate is the product and the product should not
close. The models, the voice stack and the engines behind it are Apache/MIT
*and are reached over open interfaces only* — an OpenAI-shaped HTTP endpoint
or a unix socket. That keeps each license in its own box: AGPL governs the
gate's source, Apache/MIT govern the components; none of them bleeds into
the others. Weights are artifacts outside Git (see `models/README.md`) and
are not redistributed by this repository.

## Checked against

- PyPI (pinned dependencies, `workers/apple-text/requirements.txt`)
- GitHub: omacom/omarchy, omacom/omarchy-local-ai, ggml-org/llama.cpp
- HuggingFace: Qwen/Qwen3-4B-GGUF
- Local files: `LICENSE`, `models/*/NOTICE.txt`, `guenther/LICENSE` +
  `guenther/THIRD_PARTY_NOTICES.md`
