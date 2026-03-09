---
title: "Operational Scripts"
updated: 2026-01-20
---

# Operational Scripts

This folder contains operational scripts for cluster management.

## Canonical Baseline

- `scripts/ops/reconcile_cluster_baseline.sh` is the canonical idempotent operator path behind `make -C deploy/k3s reconcile-config`.
- Node SSH access should be resolved from `deploy/k3s/config-global.yaml` via `scripts/ops/lib/node_ssh.sh`, not by reintroducing hardcoded per-script usernames.
- `scripts/ops/cluster-doctor.sh` treats high CPU or memory on nodes labeled `fluxibri.ai/workstation=true` as informational developer load, while the same signal on non-workstation nodes remains a health warning.

## Available Scripts

| Script | Purpose |
|--------|---------|
| `cluster-doctor.sh` | Diagnose cluster health issues |
| `reconcile_cluster_baseline.sh` | Canonical cluster baseline reconcile and drift check |
| `push-registry-config.sh` | Align registry `hosts.toml` config on all nodes |
| `safe-cluster-shutdown.sh` | Dry-run-first cluster shutdown planning and execution |
| `copy-secret-to-namespaces.sh` | Copy secrets across namespaces |
| `deploy-energy-manager.sh` | Deploy energy management components |
| `fix-nftables-dnat.sh` | Fix NFTables DNAT rules |
| `audit_gdpr.sh` | GDPR compliance audit |

## Deprecated Scripts

Scripts referencing KubeAI/Ollama/EXO have been archived to `docs/7_archive/deprecated-2026-01-20/scripts/`.
