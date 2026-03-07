---
title: "Multi-Arch Policy"
summary: "Policy and checklists for multi-architecture image delivery in Fluxibri"
updated: 2026-03-07
---

# Multi-arch policy (developer & infra)

Goal: build, publish and deploy multi-architecture container images by default so the mixed ARM/AMD Fluxibri cluster runs reliably with minimal operator toil.

Policy (short)

- All images that run on the cluster MUST provide a multi-arch manifest (linux/amd64 + linux/arm64) OR be explicitly documented as single-arch with a scheduling/rollback plan.
- CI must build and publish multi-arch images for any service that will be scheduled on mixed nodes.
- Infra images that are single-arch must be pinned to nodes with matching arch via `nodeSelector` and documented in `docs/`.

Developer checklist (PR authors)

- [ ] Add a multi-arch `buildx` job to your repo (see example in `docs/5_development/`).
- [ ] Ensure `overlays/*` reference only multi-arch images or include an explicit `nodeSelector`.
- [ ] Add `check-image-multiarch.sh` to your preflight CI matrix or call the infra checker.

Operator checklist

- Mirror critical external images into the internal registry (mirror script available).
- Run `scripts/ops/check-image-multiarch.sh` against images referenced in overlays before deploying.

Emergency fallback

- If a critical image is single-arch and causing failures: pin that workload with `nodeSelector: {kubernetes.io/arch: amd64}` and document the exception in the PR.

Reference commands

- Mirror images: `./scripts/ops/mirror-multiarch.sh <image>...`
- Check manifests: `./scripts/ops/check-image-multiarch.sh <image>...`

Acceptance

- `make precommit` (or CI) should fail the PR if an image used in `deploy/k3s/**` is missing multi-arch support.
