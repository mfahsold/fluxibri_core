# Montage — Developer quickstart (canonical preview)

Purpose: give the Montage-AI team a single, documented entrypoint for building, pushing and validating preview releases in DEV.

Quick summary (one-liners)
- Local dev: `make montage-preview TAG=<git-sha>` — performs multi-arch check, mirrors image, applies DEV overlay, runs smoke and saves artifacts.
- CI (recommended): call the reusable workflow in this repo (see example below) to run the canonical flow from PRs/tags.

Canonical local flow (developer)
1. Build & push your image (app repo):
   - (example) `docker buildx build --platform linux/amd64,linux/arm64 -t registry.registry.svc.cluster.local:5000/montage-ai:dev-<sha> --push .`
2. Run the canonical preview from infra (or from your repo):
   - `make montage-preview TAG=dev-<sha>`
3. Upload artifacts produced in `./artifacts/montage-preview-*` to your PR and verify:
   - p50 < 8s, p95 < 30s (see `artifacts/*/summary.txt`)

CI integration (recommended)
- App repo should call the reusable workflow provided in `mfahsold/fluxibri_core`.
- Example (GitHub Actions, in montage-ai/.github/workflows):

```yaml
name: Preview (canonical)
on:
  push:
    tags: ['dev-*']

jobs:
  preview:
    uses: mfahsold/fluxibri_core/.github/workflows/reusable/montage-dev-preview.yml@main
    with:
      image: registry.registry.svc.cluster.local:5000/montage-ai:${{ github.ref_name }}
      deploy: true
      run_smoke: true
      runs: 10
```

What the workflow does (short)
- Verifies the image manifest is multi‑arch (CI guard). If single‑arch, it records a failure and *does not* unblock removing the DEV pin.
- Mirrors image into the internal registry (optional fallback).
- Applies the `deploy/k3s/overlays/dev` overlay (if `deploy: true`) and runs `dev-stabilize` smoke.
- Runs `preview-benchmark.sh --collect-metrics` and uploads artifacts.

Developer expectations

- Always publish a multi‑arch image for preview tags (buildx + push).
- Add `montage_time_to_preview_seconds_bucket` histogram in the app; infra prober is a temporary fallback.
- CI now rejects `localhost:5000` in *non‑dev* overlays — keep `localhost:5000` **only** for local-only docs/recipes or the `deploy/k3s/overlays/dev` overlay.
- Attach artifacts from `./artifacts/montage-preview-*` to the PR and reference the SLO checks in the PR description.

Quick triage & fixes (copy‑paste)
- Check image multi-arch manifest:
  - ./scripts/ops/check-image-multiarch.sh registry.registry.svc.cluster.local:5000/montage-ai:<tag>
  - skopeo inspect --tls-verify=false docker://registry.registry.svc.cluster.local:5000/montage-ai:<tag>
- Build & publish multi-arch (example):
  - docker buildx build --platform linux/amd64,linux/arm64 -t ${REGISTRY:-registry.registry.svc.cluster.local:5000}/montage-ai:<tag> --push .
- Push when NodePort is unreliable (port-forward):
  - kubectl -n registry port-forward svc/registry 5000:5000 &
  - docker buildx build --push -t localhost:5000/montage-ai:<tag> .
- Fix non-dev localhost occurrences:
  - git grep -n "localhost:5000" $(git diff --name-only origin/main...HEAD) || true
  - Replace with `${REGISTRY:-registry.registry.svc.cluster.local:5000}` and reference `deploy/k3s/config-global.yaml` as the SST.

If you need, run `make montage-preview TAG=<tag>` and attach `./artifacts/montage-preview-*/summary.txt` to the PR; reviewers will expect p50 < 8s, p95 < 30s.

Troubleshooting

- If the app fails on ARM: run `./scripts/ops/check-image-multiarch.sh <image>` locally and inspect manifest.
- If prober shows 5xx or 404: check `kubectl -n montage-ai get pods` and `kubectl -n montage-ai logs`.

More: full runbook and SLO definitions are in `docs/2_how-to/deploy/montage-preview-slo.md`.
