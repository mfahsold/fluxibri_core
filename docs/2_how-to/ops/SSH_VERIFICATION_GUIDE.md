---
title: "SSH Connectivity Verification"
summary: "Config-driven SSH verification for the active Fluxibri cluster."
updated: 2026-03-09
---

# SSH Connectivity Verification

Use [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml) as the source of truth for SSH users and node IPs. Use [CLUSTER_STATE.md](/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md) to confirm the current live mapping before testing.

## Preferred Fleet Check

```bash
bash scripts/ops/push-registry-config.sh --check
```

This is the canonical SSH reachability check for the active cluster because it already validates the config-driven node list end to end.

## Baseline Check

```bash
bash scripts/ops/reconcile_cluster_baseline.sh --check --config deploy/k3s/config-global.yaml
```

If this passes, the node-aware SSH path and the current cluster baseline are aligned.

## Direct Node Checks

Run these only when you need a focused host-level diagnosis.

### Control Plane

```bash
ssh codeai@192.168.1.12 "hostname && uptime"
```

Expected hostname: `raspillm8850`

### Pi Worker

```bash
ssh codeai@192.168.1.219 "hostname && uptime"
```

Expected hostname: `pi-worker-1`

### AMD64 GPU Worker

```bash
ssh codeai@192.168.1.179 "hostname && uptime"
```

Expected hostname: `codeai-fluxibriserver`

### Jetson Worker

```bash
ssh codeaijetson@192.168.1.105 "hostname && uptime"
```

Expected hostname: `codeaijetson-desktop`

## Network Sanity

```bash
for ip in 192.168.1.12 192.168.1.219 192.168.1.179 192.168.1.105; do
  ping -c 1 -W 3 "$ip" >/dev/null 2>&1 && echo "OK  $ip" || echo "FAIL $ip"
done
```

## Focused SSH Diagnostics

```bash
ssh -v codeai@192.168.1.12
nc -z 192.168.1.12 22
ssh -o PubkeyAuthentication=yes -o PreferredAuthentications=publickey codeai@192.168.1.12
```
