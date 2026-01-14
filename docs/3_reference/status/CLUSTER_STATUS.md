---
title: "Cluster Status"
summary: "Current cluster status and short operational summary. See archive for historical snapshots."
updated: 2026-01-13
status: "8/8 Nodes HEALTHY"
---

# Cluster Status (Current)

**Last updated:** 2026-01-13

**Quick status:** ✅ 8/8 Nodes HEALTHY — Connectivity issue on node .157 resolved. Registry TLS trust fully established.

## Key metrics
- Nodes: 8 (1 control-plane + 7 workers)
- Monitoring: Prometheus & Grafana operational
- Energy monitoring: Kepler DaemonSet (AMD64 nodes)
- Registry:
  - Internal: `registry.registry.svc.cluster.local:5000` (ClusterIP access)
  - External/NodePort: `registry.registry.svc.cluster.local:5000` (HTTPS, fully verified)

## Recent Incidents
- **2026-01-13:** Node 192.168.1.157 lost connectivity to overlay network (TCP drop). Resolved via kernel stack reset and registry secret update.
  - See `docs/3_reference/registry-debug-findings.md` for details.

## Immediate follow-ups
- SSD rollout: GPU workers (codeai-esprimo-q958, codeai-thinkpad-t14s-gen-6, codeai-worker-amd64)
- SSD rollout: CPU workers (codeai-fluxibriserver, pi-worker-1)
- PVC cleanup CronJob (weekly)

## Historical audits
- Full audit snapshot: `docs/7_archive/status/CLUSTER_AUDIT_RESULTS_2026-01-09_archived_2026_01_09.md`

> Note: Keep this file as the single active cluster status in root; archival snapshots are preserved under `docs/7_archive/status/` for historical debugging and audits.
