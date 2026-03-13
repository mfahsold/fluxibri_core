---
title: "Operational Scripts"
updated: 2026-03-13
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
| `harmonize-claude.sh` | Canonical Claude CLI harmonization across nodes (`claude-local`, MCP settings, terminal profile, cleanup legacy `claude-cluster` artifacts) |
| `cluster-doctor.sh` | Diagnose cluster health issues |
| `reconcile_cluster_baseline.sh` | Canonical cluster baseline reconcile and drift check |
| `push-registry-config.sh` | Align registry `hosts.toml` config on all nodes |
| `safe-cluster-shutdown.sh` | Dry-run-first cluster shutdown planning and execution |
| `copy-secret-to-namespaces.sh` | Copy secrets across namespaces |
| `deploy-energy-manager.sh` | Deploy energy management components |
| `fix-nftables-dnat.sh` | Fix NFTables DNAT rules |
| `audit_gdpr.sh` | GDPR compliance audit |

## Claude Harmonization Modes

`scripts/ops/harmonize-claude.sh` is intentionally minimal: one canonical apply path plus optional dry-run.

```bash
# Canonical apply (same as --full)
bash scripts/ops/harmonize-claude.sh

# Dry-run drift check (no changes)
bash scripts/ops/harmonize-claude.sh --check
```

### What terminal harmonization applies

- Managed profile file: `~/.fluxibri-terminal.sh`
- One-time loader in `~/.bashrc`
- History tuning (`HISTCONTROL`, `HISTSIZE`, `histappend`)
- CLI defaults (`LESS=-FRX`, `KUBECTL_PAGER=''`)
- Shortcuts (`k`, `kgp`, `kgs`, `kgn`, `kdp`, `klog`)

### Safety and idempotency

- SSH runs with strict non-interactive defaults (`BatchMode`, `ConnectTimeout`, `ServerAlive*`)
- Existing shell config is not replaced wholesale; only managed snippets are inserted
- Legacy `claude-cluster` artifacts are removed each run without failing when absent
- `--check` performs a non-mutating drift report per node (planned changes only)

## Deprecated Scripts

Scripts referencing KubeAI/Ollama/EXO have been archived to `docs/7_archive/deprecated-2026-01-20/scripts/`.

- `cluster-harmonize.sh` is kept only as a compatibility wrapper and delegates to `harmonize-claude.sh`.
