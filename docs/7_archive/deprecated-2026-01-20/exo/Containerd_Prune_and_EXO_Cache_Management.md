---
title: "Containerd and EXO Cache Pruning Runbook"
summary: "How to free disk on Fluxibri nodes by pruning containerd layers and trimming EXO model caches, plus the remaining bottlenecks."
updated: 2025-12-21
---

## Context
- Goal: reclaim disk on worker/control-plane nodes used by stale images and cached EXO models while keeping the DaemonSet running.
- Scope: containerd content store cleanup and optional EXO model cache trimming (per-node caches in `/var/lib/exo-models`).

## Quick results (2025-12-21)
| Node | Action | containerd content (after) | Root usage (after) | Notes |
| --- | --- | --- | --- | --- |
| codeai-fluxibriserver | `k3s ctr images prune --all` + cleared EXO cache | 5.9G | 21% used | EXO now mounts shared RWX PVC (NFS 192.168.1.16:/mnt/nfs-models) |
| codeaijetson-desktop | `k3s ctr images prune --all` | 0.8G | 48% used | Shared RWX PVC mounted |
| pi-worker-1 | `k3s ctr images prune --all` + cleared EXO cache | 1.3G | 19% used | Shared RWX PVC mounted |
| raspillm8850 (control-plane) | `k3s ctr images prune --all` | 0.9G | 62% used | Shared RWX PVC mounted |

All EXO DaemonSet pods are `Running` after cleanup.

## EXO cache approach
- Current state: shared RWX PVC (`shared-models-cache`) backed by NFS `192.168.1.16:/mnt/nfs-models` via `nfs-models-pv`. EXO DaemonSet, noshard, and test all mount this PVC.
- Node packages `nfs-common` installed on all nodes to support NFS mounts.

## Procedure: prune containerd caches
Use a short-lived debug pod to run `k3s ctr` on the host:

```bash
kubectl debug node/<node> --image=busybox -- chroot /host /usr/local/bin/k3s ctr -n k8s.io images prune --all
```

Notes:
- `--all` removes unused images; necessary to reclaim space.
- Pods will re-pull images on next start. Keep the local registry reachable (`http://registry.registry.svc.cluster.local:5000`).

## Check disk and cache sizes

```bash
kubectl debug node/<node> --image=busybox -- chroot /host sh -c "df -h /; du -sh /var/lib/rancher/k3s/agent/containerd/io.containerd.content.v1.content; du -sh /var/lib/exo-models || true"
```

Use this to verify remaining content and decide if model caches should be trimmed.

## EXO model cache management (optional, per node)
- Path: `/var/lib/exo-models`
- To reclaim space (requires re-download later):

```bash
kubectl debug node/<node> --image=busybox -- chroot /host sh -c "rm -rf /var/lib/exo-models/*"
```

Do this only when the node can afford to re-fetch models.

## Recurring maintenance (cron)
- A weekly maintenance CronJob is available at `deploy/k3s/core/maintenance/image-prune-prepull-cron.yaml`.
- It runs on `codeai-fluxibriserver` Mondays at 03:00, pruning unused images and pre-pulling hot images:
  - `registry.registry.svc.cluster.local:5000/exo:latest`
  - `ghcr.io/open-webui/open-webui:main`
  - `ghcr.io/kubeai-project/kubeai:v0.22.1`
- Apply when ready:

```bash
kubectl apply -f deploy/k3s/core/maintenance/image-prune-prepull-cron.yaml
```

## Remaining bottlenecks and recommendations
- Model cache duplication: server (~68G) and pi (~17G) still hold cached models; trim if you prefer on-demand pulls or move to a shared PVC.
- CPU contention during pulls: GUI apps (Firefox/VSCode/Claude) on `codeai-worker-amd64`/server spike CPU and slow image extraction. Run heavy pulls/inference when desktops are idle or off those nodes.
- Network topology: Wi-Fi interfaces appear in EXO discovery; prefer wired-only paths for shard traffic to reduce latency/jitter.
- Control-plane containerd (13G) still prune-able with the same `k3s ctr ... prune --all` command.
- Prevent regression: schedule a weekly prune on heavy nodes and pre-pull required images (`exo:latest`, `open-webui`, `kubeai`) during off-hours.

## Validation
- Ensure EXO pods are healthy:

```bash
kubectl get pods -n kubeai-system -l app=exo -o wide
```

- Spot-check disk after pruning using the check command above.***
