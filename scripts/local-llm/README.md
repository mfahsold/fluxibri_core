# Local LLM scripts

Tooling for running models on a workstation instead of the cluster.

| Path | Purpose |
|---|---|
| `bonsai/` | Bonsai 2.5 27B and Bonsai 2 9B on Apple Silicon via MLX |
| `inkling/` | Inkling 2 Mini on Ollama, Colab T4 and GCP L4 |

Model weights live in the repository-root `models/` directory and stay out of
Git. The operator guide is
[Bonsai 2.5 27B on Apple Silicon](../../docs/2_how-to/hardware/APPLE_SILICON_BONSAI_MLX.md).
