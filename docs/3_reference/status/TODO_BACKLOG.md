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
- Documentation: Finish `BUILD_AND_DEPLOY.md` validation (owner: docs)

### Notes

- Use labels `status/backlog` and `status/priority` when creating issues from backlog items.

- When an item is done, add a short note to `docs/3_reference/status/CHANGELOG.md` and remove it from this TODO.
