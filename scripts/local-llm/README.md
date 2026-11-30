# Local LLM scripts

Tooling for running models on an Apple Silicon workstation instead of the
Jetson: the same packs, measured on the machine in front of you.

| Path | Purpose |
|---|---|
| `bonsai/` | Bonsai 2.5 27B and Bonsai 2 9B on Apple Silicon via MLX, an OpenAI-compatible server around them, and an ACP bridge that exposes the gate as a provider in DeepAI Code |
| `asm/` | Optional micro tier: an OpenAI-compatible relay around `asm-llm` (Qwen3-0.6B, pure x86-64 assembly) inside a Lima VM; `--model asm` in `ask.py`. Measured numbers and limits in [Models](../../docs/models.md) |

Model weights live in the repository-root `models/` directory and stay out of
Git. The operator guide is
[Models](../../docs/models.md); the editor
hookup is described in
[Local model in DeepAI Code](../../docs/harness-acp-bridge.md).
