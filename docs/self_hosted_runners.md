---
title: CI minimal plan
summary: Minimal, low-cost CI strategy
updated: 2025-09-23
---

# Self-hosted runner guidance

For heavy builds (C libraries, image builds, model downloads) we recommend using your own CI host or dedicated self-hosted runners.

Key points:
- Use `gh` CLI + OIDC to upload signed artifacts from the host (avoid storing long-lived tokens in GitHub).
- Provision runners with enough disk and CPU for model builds (e.g., 16+ vCPUs, 64GB RAM, NVMe).
- Install `syft`, `cosign`, `docker`, `buildx`, and `gh` on runners.
- Use `scripts/ci/run_local_release.sh` (not yet added) to perform image builds, SBOM creation and cosign signing, then upload release assets.

Security:
- Keep cosign keys offline; use ephemeral keys or hardware security modules when possible.
- Use strict ACLs for runner machines and limit who can trigger release workflows.
