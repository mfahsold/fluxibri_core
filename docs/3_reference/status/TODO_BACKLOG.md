---
title: "Status Backlog & TODO"
summary: "Single backlog for outstanding status-related tasks and next actions."
updated: 2026-01-09
---

## Status Backlog & TODO

This single backlog consolidates outstanding tasks referenced from status documents. Keep items small, actionable, and assigned where possible.

### Open items (collected from moved documents)

- GPU Deployment: Debug container healthcheck endpoint (owner: infra)
- GPU Deployment: Verify `rocm-smi` inside GPU pod (owner: infra)
- PHASE 3: Integration testing with AI agents (owner: ops)
- PHASE 3: Prometheus metrics + Grafana dashboards (owner: monitoring)
- Documentation: Merge `docs/index.md` with new structure (owner: docs)
- Docs: Create `service.build.yaml` example for montage-ai (owner: docs) — Effort: 1-2h
- Docs: Create `docs/2_how-to/deploy/Flux_Automation_Template.md` from montage-ai example (owner: docs) — Effort: 2-3h
- Docs: Add `docs/3_reference/Environment_Variables.md` for canonical FLUXIBRI_* env vars (owner: docs) — Effort: 30m
- Docs: Add one-liner `make setup-builder` to DX quick-ref and `docs/3_reference/Multi_Arch_Build.md` (owner: docs) — Effort: 30m

- Documentation: Finish `BUILD_AND_DEPLOY.md` validation (owner: docs)
- Inference: Implement model deployment strategy (local registry / offline pull) to avoid digest mismatch failures (owner: infra)
- Inference: Uncordon or reprovision `codeai-fluxibriserver` after BIOS fix (owner: infra)
- Inference: Decide whether to keep live test status page or use archived snapshots and a short active status (owner: ops/docs)

### Notes

- Use labels `status/backlog` and `status/priority` when creating issues from backlog items.

- When an item is done, add a short note to `docs/3_reference/status/CHANGELOG.md` and remove it from this TODO.

- Infra: SSD rollout for GPU workers (owner: infra) — Estimate: 2-3h
- Infra: SSD rollout for CPU workers (owner: infra) — Estimate: 2-3h
- Infra: PVC cleanup CronJob (owner: infra) — Estimate: 1h
- Infra: Migrate registry to dedicated node (owner: infra/ops) — Est: 4h (proposal)
