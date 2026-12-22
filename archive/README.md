# Archived upstream Haru

**Haru is not Fluxibri Voice.** Haru is the upstream end-to-end speech model
(Haru-4B) and its PyTorch, MLX and vLLM implementations. The household voice
product is the measurable, replaceable **ASR → brain → TTS** chain under
`voice/`; keeping both in the same runtime made every change ambiguous about
which one was running.

The code here is retained for research and comparison only:

- `haru/`, `haru_vllm/` — the upstream model implementations;
- `haru_mlx/` — the upstream MLX inference implementation, including the
  original package, model tests, native server and native macOS app;
- `haru-web-client/`, `haru-assets/` — the upstream web/demo surface.

It is **not** started by `fluxibri voice`, not installed by `install.sh` or
`make setup-voice`, and not part of `make verify`. There is deliberately no
`--native` production fallback. To reproduce an upstream experiment, work
from the original [higurashi-ai/Haru](https://github.com/higurashi-ai/Haru)
checkout and its own instructions; do not point the household client or the
power gate at it.

The native Swift client in `voice/client/` is the one piece that stays live:
it is only a microphone, speaker and terminal surface for the split chain.

## Archived working papers

`working-papers/` holds historical design and research notes that are no
longer maintained. They are not current contracts or accepted measurements;
see [working-papers/README.md](working-papers/README.md).
