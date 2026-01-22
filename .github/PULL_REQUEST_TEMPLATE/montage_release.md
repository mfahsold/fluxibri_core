---
name: Montage release / preview
about: Checklist for promoting a Montage-AI build into DEV/preview
---

### Summary
Describe the change and the image/tag being promoted:

- Image: `registry.../montage-ai:{{tag}}`
- PR / Issue: 

### Checklist (required)
- [ ] Multi-arch manifest published (amd64 + arm64). See `./scripts/ops/check-image-multiarch.sh`.
- [ ] App exports `montage_time_to_preview_seconds_bucket` (preferred) OR infra probe validated (accepted fallback).
- [ ] Run `make montage-preview TAG=<tag>` locally and attach artifacts from `./artifacts/montage-preview-*`.
- [ ] Smoke: p50 < 8s, p95 < 30s (attach `summary.txt` from `preview-benchmark`).
- [ ] Update `docs/for-montage-ai/preview-slo-canonical.md` if SLOs changed.
- [ ] CI: `check-multiarch.yml` and `check-no-hardcoded-registries.yml` green.
- [ ] CI preflight: no non‑dev overlays reference `localhost:5000` (run `make check-no-localhost-registries` locally).
- [ ] Request review from `@montage-ai` team and `@infra-maintainers` (CODEOWNERS).

### Notes for reviewers
- If image is single-arch, DO NOT remove DEV amd64 pin until a multi-arch image is available.
- If app histogram missing: accept infra prober data and open app PR to add histogram metric.
