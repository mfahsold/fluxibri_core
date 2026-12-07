# Workers

Replaceable model and relay services. The heavy dependencies live here; the
Powergate stays free of them and talks to every worker through an open
interface.

| Path | Service |
|---|---|
| `apple-text/` | MLX OpenAI-compatible text server for Apple Silicon (`:8090`) |
| `apple-vision/` | MLX vision server (`:8081`) |

Channel selection, token limits, and power assumptions do not live in the
workers; they live in Powergate policy. Measured host/model values and
operation are in [docs/models.md](../docs/models.md) and
[docs/install.md](../docs/install.md). Weights live under `models/` and stay
outside Git.
