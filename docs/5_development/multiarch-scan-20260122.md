---
title: "Multi-arch scan — deploy/k3s (2026-01-22)"
summary: "Scan of images referenced in deploy/k3s; remediation actions and quick fixes for DEV."
updated: 2026-01-22
---

Executive summary

- Scan date: 2026-01-22
- Critical outcome: most infra images are multi-arch. The application image `ghcr.io/mfahsold/montage-ai:main-5744b1f` is **amd64-only** and requires app-side multi-arch publishing or an internal amd64 mirror.
- Actions performed: mirrored `registry.k8s.io/dns/k8s-dns-node-cache:1.23.1`, `python:3.11-slim`, and `rancher/klipper-lb:v0.4.13` into the internal registry; added DEV patches to use the mirrored dns cache; pinned `montage-ai-web` to amd64 in DEV as a short-term mitigation.

Findings (high-level)

- OK (multi-arch present or internal mirror available):
  - `registry.k8s.io/dns/k8s-dns-node-cache:1.23.1` (mirrored)
  - `python:3.11-slim` (mirrored)
  - `rancher/klipper-lb:v0.4.13` (mirrored)
  - core infra images (prometheus, grafana, busybox, etc.) — multi-arch

- Action required (app teams):
  - `ghcr.io/mfahsold/montage-ai:main-5744b1f` — currently **amd64-only**; publish multi-arch manifest (amd64+arm64) or push an arm64 build. Infra will keep DEV pinned to amd64 until resolved.

Short remediation checklist (what infra did)

1. Mirrored critical public images to `localhost:5000` (internal registry).
2. Added DEV overlay patch to replace node-local-dns image with the mirrored image (reversible):
   - `deploy/k3s/overlays/dev/patches/patch-nodelocaldns-image.yaml`
3. Short-term: pinned `montage-ai-web` to `kubernetes.io/arch=amd64` in DEV overlay (revert after multi-arch image published).
4. Deployed an in-cluster prober + ServiceMonitor so SLOs can be recorded until app instrumentation ships.

Recommended next steps (priority)

- App: publish multi-arch images for all release tags (buildx manifest push) and add histogram instrumentation for `montage_time_to_preview_seconds_bucket`.
- Infra: add a CI preflight job that runs `scripts/ops/check-image-multiarch.sh` against images referenced in overlays (GH Action already added).
- Infra: add an automated mirror step for critical images that are not multi-arch (optional; requires policy decision).

Artifacts & references

- Mirror verification: `localhost:5000/registry.k8s.io/dns/k8s-dns-node-cache:1.23.1`
- DEV patch: `deploy/k3s/overlays/dev/patches/patch-nodelocaldns-image.yaml`
- Smoke artifacts: `docs/for-montage-ai/artifacts/montage-preview-20260122/`

</details>
