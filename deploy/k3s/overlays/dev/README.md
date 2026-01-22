# DEV overlay — montage-ai

Purpose: quick reference for developers running a Montage-AI preview in the cluster using the canonical developer experience.

Quick commands
- Apply DEV overlay (repo):
  - `kubectl -k deploy/k3s/overlays/dev` (or `make dev-stabilize`)
- Local canonical preview (infra-run):
  - `make montage-preview TAG=dev-<sha>`

What this overlay does (minimal, reversible)
- Sets `FFMPEG_HWACCEL=none` for reproducible software encoding in CI
- Adds a ServiceMonitor + lightweight prober (infra fallback SLO)
- Provides a guarded DEV-only node affinity patch (temporary amd64 pin when necessary)

Removing the DEV pin
- DO NOT remove the pin until the app publishes a multi-arch manifest. Use the guarded revert patch `deploy/k3s/overlays/dev/patches/remove-montage-pin.yaml` (CI will block if image is single-arch).

Troubleshooting
- Image pull errors on ARM → run `./scripts/ops/check-image-multiarch.sh <image>` and ask the app team to publish a multi-arch manifest.
- Prober not scraped → ensure `montage-preview-prober-sm` includes the target namespace (monitoring ServiceMonitor).

See docs/2_how-to/deploy/montage-developer-quickstart.md for the full developer workflow.