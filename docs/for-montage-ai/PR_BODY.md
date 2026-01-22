# docs(operations): add canonical Montage‑AI preview SLO & verification

## Summary

Adds the canonical SLO, benchmark procedure, PromQL examples and developer troubleshooting for the Montage‑AI preview fast-path. This is the canonical developer-owned doc; Fluxibri infra will keep a short cluster runbook and link to this file.

## What changed

- Adds `docs/operations/preview-slo.md` (SLOs, metrics schema, benchmark steps, artifacts to collect)
- Provides PromQL examples and recommended histogram buckets
- Adds a short troubleshooting checklist for developers and operators

## Why

- Keep SLOs and developer instructions in the app repo (single source of truth).
- Improves observability and standardises metrics exported by Montage‑AI.

## Acceptance criteria

- [ ] Front-matter present and validated
- [ ] PromQL examples render in Grafana panels
- [ ] Benchmark script examples reproduce p50/p95 locally with provided dataset
- [ ] Add note for infra: "fluxibri_core contains cluster-specific operator runbook; see link"

## Testing

- Run the included `./scripts/ci/preview-benchmark.sh` against a dev deployment and attach `/metrics`, p50/p95 artifacts and pod logs to the PR.

## Notes for reviewers

- This doc is canonical for app-level SLOs and should be updated by Montage‑AI maintainers when the app changes.
- If you accept, infra changes are in PR: `mfahsold/fluxibri_core#<TBD>` which converts the Fluxibri runbook to a cluster-specific stub and provides mirroring/recovery recipes.
