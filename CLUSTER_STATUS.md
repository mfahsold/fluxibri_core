---
title: "Cluster Status"
summary: "Current cluster status and short operational summary. See archive for historical snapshots."
updated: 2026-01-09
status: "8/8 Nodes HEALTHY"
---

# Cluster Status (Current)

**Last updated:** 2026-01-09

**Quick status:** ✅ 8/8 Nodes HEALTHY — control-plane SSD migration completed; SSD rollout planned for GPU/CPU workers.

## Key metrics
- Nodes: 8 (1 control-plane + 7 workers)
- Monitoring: Prometheus & Grafana operational
- Energy monitoring: Kepler DaemonSet (AMD64 nodes)
- Registry: Private registry reachable at `192.168.1.12:5000`

## Immediate follow-ups
- SSD rollout: GPU workers (codeai-esprimo-q958, codeai-thinkpad-t14s-gen-6, codeai-worker-amd64)
- SSD rollout: CPU workers (codeai-fluxibriserver, pi-worker-1)
- PVC cleanup CronJob (weekly)
- Consider migrating registry to a dedicated node (post-rollout)

## Historical snapshots & audits
- Full audit snapshot: `docs/7_archive/status/CLUSTER_AUDIT_RESULTS_2026-01-09_archived_2026_01_09.md`
- Older snapshot: `docs/7_archive/CLUSTER_STATUS_2026_01_05_archived_2026_01_09.md`

> Note: Keep this file as the single active cluster status in root; archival snapshots are preserved under `docs/7_archive/status/` for historical debugging and audits.
