---
title: "Cluster shutdown (ops) — safe, SSH-based, dry-run first"
summary: "Runbook and automation for safely powering off the Fluxibri cluster via SSH (dry-run first)."
updated: 2026-03-09
---

## Purpose

This document describes the supported, safe, SSH-based cluster shutdown workflow used to save energy when the cluster is not needed. The automation is intentionally conservative — **dry-run first, explicit confirmation required to execute**.

## Principles ✅

- Always run a dry-run and inspect the generated plan before powering nodes off.
- Use the single source of truth: `deploy/k3s/config-global.yaml` (control-plane nodes are preserved by default).
- No hardcoded node names in long-term config — add/maintain node entries in `config-global.yaml`.
- Never run destructive shutdowns from CI; require manual `CONFIRM=true`.

## Quick safe workflow (recommended)

1. Generate a plan (non-destructive):

   DRY_RUN=true make shutdown-cluster-prepare

2. Inspect the plan file (printed path) and verify checks:
   - No critical Prometheus alerts firing
   - No local-only PVCs in use
   - No running StatefulSets that must remain

3. When you are ready to power off (manual step):

   CONFIRM=true DRY_RUN=false make shutdown-cluster-exec

> Note: The automation resolves node SSH targets from `deploy/k3s/config-global.yaml` first and only uses `SSH_USER` as a global override. To avoid remote poweroff and only perform Kubernetes drains, set `NO_SSH=true`.

## Example: dry-run then manual execution

- Dry-run + produce machine-readable plan:

  DRY_RUN=true CONFIG_GLOBAL=deploy/k3s/config-global.yaml make shutdown-cluster-prepare

- Execute (explicit confirmation required):

  CONFIRM=true NO_SSH=false make shutdown-cluster-exec

## Safety checklist (pre-shutdown)

- [ ] `make shutdown-cluster-prepare` shows `local_pvc_count=0` (or you have approved consequences)
- [ ] No `prometheus` critical firing alerts
- [ ] `kubectl get sts -A` shows no critical stateful workloads you need online
- [ ] You can physically power-on nodes (or have an out-of-band management path)

## Implementation notes (ops)

- Script: `scripts/ops/safe-cluster-shutdown.sh` — conservative defaults, config-driven whitelist, node-aware SSH resolution.
- Config: `deploy/k3s/config-global.yaml` — add node `name`/`ip`/`user` entries; control-plane nodes are kept online by default.
- Shared resolver: `scripts/ops/lib/node_ssh.sh` — canonical SSH target lookup for operational scripts.
- Dry-run output: JSON plan saved to `/tmp/safe-cluster-shutdown-logs/shutdown-plan-<timestamp>.json`.
- Testability: `make check-shutdown-script` performs a shellcheck + dry-run smoke test.

## Recovery / manual boot

- To bring nodes back up manually: power on the machines and wait for `kubectl get nodes` to show `Ready`.
- If kubelet does not rejoin, check node kubelet logs and run `sudo systemctl restart k3s` on the control plane.

### Optional: systemd timer (example)

You can emit non-destructive plans automatically (weekly) using a systemd timer. Example unit is provided at `deploy/k3s/iac/systemd/shutdown-plan.timer.example`. The timer only emits the plan (dry-run) — it does not perform any destructive action.

### Configure the default shutdown whitelist (recommended)

Add the nodes that should remain online to `deploy/k3s/config-global.yaml` under `maintenance.shutdown.shutdown_whitelist` (preferred) or `maintenance.shutdown_whitelist` (legacy key supported). Example (already present in `config-global.yaml.example`):

```yaml
maintenance:
  shutdown:
    shutdown_whitelist:
      - "codeai-worker-amd64"
      - "codeai-thinkpad-t14s-gen-6"
```

When present the automation will always keep the listed nodes online (in addition to any `control-plane` nodes declared under `cluster.nodes`). This is the recommended DRY place to specify the two developer laptops + the control plane.

### Optional: Wake-on-LAN helper

If your hardware supports Wake-on-LAN, you can add MAC addresses to an ops helper and use it to power nodes on remotely. The repository includes an example helper `scripts/ops/wake-on-lan.sh` (manual use only).
## Troubleshooting

- ImagePullBackOff on reboot: run `kubectl get pods -A -o wide` and inspect node allocatable; check registry reachability.
- Node remains `NotReady` after manual boot: check `journalctl -u k3s` and network configuration.

## Runbook snippets

- Skip SSH poweroff (only drain nodes):

  CONFIRM=true NO_SSH=true make shutdown-cluster-exec

- Force a dry-run plan to include specific whitelist entries:

  SHUTDOWN_WHITELIST="laptop01,laptop02" DRY_RUN=true make shutdown-cluster-prepare

## Security

- The script uses SSH in `BatchMode` and `ConnectTimeout` for non-interactive runs; ensure key-based auth is provisioned for the per-node `user` entries in `deploy/k3s/config-global.yaml` or for the `SSH_USER` override.
- Do not commit private keys to the repository.

## FAQ

Q: Can CI run the shutdown script?

A: No. CI should only run the dry-run checks (`make shutdown-cluster-prepare` / `check-shutdown-script`). Actual shutdowns require `CONFIRM=true` and manual approval.

---
