# Archived sources

Nothing in this directory is built, tested, or supported. It is kept for
reading and for the commit history, not as an alternative runtime path.

## `go-control-plane/` (frozen 2026-11-25)

The Go platform that Fluxibri started with: API server, orchestrator, CLI,
dashboard, device plugins, generated protobuf code, the energy-scheduler
product, and the Go module files. Last real change was March 2026; the
toolchain is not installed on the current development machine.

Why it is gone: every capability it carried now has an off-the-shelf owner.

| Retired component | Owner today |
|---|---|
| `cmd/api_server`, `cmd/orchestrator` | LiteLLM plus K3s Services |
| `cmd/fluxibri`, `cmd/fluxibri-dashboard` | `make` targets, Open WebUI, Grafana |
| `cmd/axera-device-plugin`, `cmd/qualcomm-device-plugin` | CUDA on the Jetson; NPU experiments never reached production |
| `products/energy-scheduler` | Kepler telemetry on the cluster |

Reviving something from here is a new decision, not a revert: move the
package back out of `_archive/` (Go ignores directories starting with `_`),
restore `go.mod`, and add a build lane to the `Makefile`.

## What replaced the platform

- Local inference: MLX on Apple Silicon (`scripts/local-llm/bonsai/`),
  documented in `docs/2_how-to/hardware/APPLE_SILICON_BONSAI_MLX.md`.
- Local applications: `deploy/compose/`.
- Cluster: `deploy/k3s/` with the manifests it already had.
