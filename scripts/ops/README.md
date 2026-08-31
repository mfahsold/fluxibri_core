---
title: "Operational Scripts"
updated: 2026-08-31
---

# Operational Scripts

This folder contains operational scripts for the native workstation and Cluster
runtime families. Use the profile owner before selecting a command; native Pi
and Cluster operations do not substitute for one another.

## Native local Pi / llama.cpp

`local-pi.sh` owns the native `native-workstation` operator surface. It is
separate from Compose applications and K3s. Its Task 5 source integration
renders the `fluxibri-local-llama` user-unit template, a private sanitized
runtime environment, a verified private cache root, and a transactional
local/safe model-catalog pair. It verifies the effective loaded service through
typed D-Bus values after `daemon-reload`; textual `systemctl` output supplies
unit identity and enablement evidence, not substring checks for service
properties. Immediately before its own `systemctl --user start`, and again
before Pi is invoked after that start, `pi-local` validates the runtime, unit,
and launcher ledgers; bounded manager identity without drop-ins; and the exact
typed D-Bus effective service contract. It refuses to invoke Pi if either check
differs, but these two observations are not atomic against a malicious same-UID
user-manager mutation. A tracked source contract is not
proof that this host has an
installed service, model, or accepted llama.cpp runtime.

The catalog transaction is assembled in private staging and only then publishes
its sealed `prepared` state. A published prepared state blocks Pi and is retried
only while its sealed source and ownership evidence remain current; drift is an
explicit fail-closed operator condition, not an invitation to delete transaction
evidence. A changed tracked catalog also fails closed while a committed marker
exists; this iteration intentionally has no automatic catalog replacement or
recovery command.

Use the supported Make targets from the repository root:

```bash
# Read-only source/host prerequisite checks
make local-pi-preflight
make local-pi-check

# Explicit lifecycle decisions; install does not enable or start
make local-pi-install
make local-pi-start
make local-pi-status
make local-pi-stop
```

`make local-pi-status` delegates to bare `status`, which emits JSON;
`bash scripts/ops/local-pi.sh status --json` remains compatible. `install`
publishes managed assets but never enables, starts, restarts, or reads/changes
linger. The supported Fluxibri enable path is the explicit direct command below,
and it still does not start the service:

```bash
bash scripts/ops/local-pi.sh install --enable
```

`rollback --apply` is deliberately not a full uninstall or asset restoration.
After validating provenance, it removes only still-identical enable links that
Fluxibri created; user enablement that existed before the command is preserved.
It neither stops nor starts the service. `rollback --dry-run` is read-only, but
requires a previously captured valid `inventory-legacy` snapshot; use
`inventory-legacy` first if that evidence is absent. Dependency install,
llama.cpp build, model download, benchmark, and runtime-acceptance work remain
pending; do not use the interface alone as evidence of host readiness. See
[Local Workstation Inference](../../docs/3_reference/Local_Workstation_Inference.md)
for the canonical contract.

## Canonical Baseline

- `scripts/ops/reconcile_cluster_baseline.sh` is the canonical idempotent operator path behind `make -C deploy/k3s reconcile-config`.
- Node SSH access should be resolved from `deploy/k3s/config-global.yaml` via `scripts/ops/lib/node_ssh.sh`, not by reintroducing hardcoded per-script usernames.
- `scripts/ops/cluster-doctor.sh` treats high CPU or memory on nodes labeled `fluxibri.ai/workstation=true` as informational developer load, while the same signal on non-workstation nodes remains a health warning.

## Available Scripts

| Script | Purpose |
|--------|---------|
| `harmonize-claude.sh` | Canonical Claude CLI harmonization across nodes (`claude-local`, MCP settings, terminal profile, cleanup legacy `claude-cluster` artifacts) |
| `cluster-doctor.sh` | Diagnose cluster health issues |
| `harden-nodes.sh` | Dynamic kubelet storage/GC hardening (eviction + image GC thresholds, config-driven nodes, check/apply modes) |
| `setup-reboot-forensics.sh` | Configure persistent journald + boot-forensics snapshots on workstation nodes |
| `analyze-reboot-forensics.sh` | Analyze latest reboot forensics snapshot for crash signatures |
| `workstation-gpu-stability.sh` | Apply/revert workstation GUI GPU mitigation (force Xorg fallback) |
| `reconcile_cluster_baseline.sh` | Canonical cluster baseline reconcile and drift check |
| `onboard-k3s-worker.sh` | Script-first worker onboarding via SSH (token fetch, join, Ready verification) |
| `push-registry-config.sh` | Align registry `hosts.toml` config on all nodes |
| `safe-cluster-shutdown.sh` | Dry-run-first cluster shutdown planning and execution |
| `copy-secret-to-namespaces.sh` | Copy secrets across namespaces |
| `deploy-energy-manager.sh` | Deploy energy management components |
| `fix-nftables-dnat.sh` | Fix NFTables DNAT rules |
| `audit_gdpr.sh` | GDPR compliance audit |
| `openwebui-ux-sync.sh` | Detect/sync OpenWebUI UX version drift (repo vs cluster) |

## Open WebUI UX Drift Control

To keep UI versioning frictionless and avoid stale `subPath` mounts in running pods, use the canonical UX drift workflow:

```bash
# Check repo-vs-cluster UX version (non-mutating)
bash scripts/ops/openwebui-ux-sync.sh --check

# Sync custom UX assets via kustomize and verify rollout
bash scripts/ops/openwebui-ux-sync.sh --sync
```

Equivalent Make targets:

```bash
make -C deploy/k3s openwebui-ux-check
make -C deploy/k3s openwebui-ux-sync
```

Best-practice note:
- `deploy/k3s/apps/open-webui/kustomization.yaml` keeps configMap hash suffixes enabled for generated custom UX assets. This makes UX asset changes mutate the Deployment template reference and trigger a safe rollout automatically.

## Dynamic Storage Hardening

Use the canonical storage tuning path to keep node disk usage usable for services under pressure.

```bash
# Dry-run/check all nodes from config-global.yaml
bash scripts/ops/harden-nodes.sh --check

# Apply all nodes
bash scripts/ops/harden-nodes.sh --apply

# Apply one node
bash scripts/ops/harden-nodes.sh --apply --node codeai-worker-amd64
```

This writes kubelet args via `/etc/rancher/k3s/config.yaml.d/30-fluxibri-storage-gc.yaml` with percentage-based
eviction/image-GC thresholds and restarts `k3s`/`k3s-agent` only on targeted nodes.

Operational note:
- `--apply` uses `sudo -n` and requires passwordless sudo for the target user.
- If a node has SSH but no passwordless sudo, use `kubectl debug node/<name> -n kube-system -- chroot /host ...` as root fallback.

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

## Reboot Forensics (Workstation Stability)

For workstation nodes with sporadic unexpected reboots, use the canonical capture + analysis flow:

```bash
# One-time setup (root)
sudo bash scripts/ops/setup-reboot-forensics.sh

# Inspect current setup
sudo bash scripts/ops/setup-reboot-forensics.sh --status

# Analyze latest captured snapshot
bash scripts/ops/analyze-reboot-forensics.sh
```

This captures previous/current boot journals on every startup into `/var/log/fluxibri/boot-forensics/` and provides a quick signature summary (GPU lockups, OOM, watchdog, thermal, I/O errors).

## Workstation GPU Mitigation

If reboot forensics repeatedly show `msm_dpu`/`hangcheck` GPU lockups around `gnome-shell`, apply the conservative workstation mitigation:

```bash
# Apply (root)
sudo bash scripts/ops/workstation-gpu-stability.sh

# Check current state
bash scripts/ops/workstation-gpu-stability.sh --status

# Revert
sudo bash scripts/ops/workstation-gpu-stability.sh --revert
```

The mitigation forces Xorg login by setting `WaylandEnable=false` in `/etc/gdm3/custom.conf`. This is reversible and intended for workstation stability only.
