---
title: "Status index"
summary: "Index of active status documents (operational snapshots, progress reports, and up-to-date status pages)."
updated: 2026-01-09
---

## Status index

This folder contains current status documents. Keep status docs concise (1-2 pages) and update only when the status materially changes.

### Active status files

- `GPU_DEPLOYMENT_STATUS.md` — GPU deployment progress and outstanding tasks
- `PHASE_3_COMPLETION_SUMMARY.txt` — Phase 3 MCP Servers completion details
- `DOCUMENTATION_SUMMARY_2026-01-09.md` — Documentation improvements and metrics
- `DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md` — Current blockers for Exo sharding (registry TLS, iptables, ZMQ)

### Guidance

- Always place status documents in `docs/3_reference/status/`.
- Archive older snapshots to `docs/7_archive/status/` with `_archived_YYYY_MM_DD` suffix and replace the root file with a short redirect stub.
- For long-running projects, use a single `TODO_BACKLOG.md` in `docs/3_reference/status/` to track outstanding items and a `CHANGELOG.md` for status changes.

- Cluster Audit (2026-01-09) summary: [CLUSTER_AUDIT_SUMMARY_2026-01-09.md](CLUSTER_AUDIT_SUMMARY_2026-01-09.md)
