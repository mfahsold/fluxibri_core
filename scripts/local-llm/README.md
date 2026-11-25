# Local LLM scripts

Tooling for running models on a workstation instead of the cluster.

| Path | Purpose |
|---|---|
| `bonsai/` | Bonsai 2.5 27B and Bonsai 2 9B on Apple Silicon via MLX, an OpenAI-compatible server around them, and an ACP bridge that exposes the gate as a provider in DeepAI Code |

Model weights live in the repository-root `models/` directory and stay out of
Git. The operator guide is
[Models](../../docs/models.md); the editor
hookup is described in
[Local model in DeepAI Code](../../docs/harness-acp-bridge.md).
