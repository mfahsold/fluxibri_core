---
title: "Cluster Service Check — 2025-11-18"
summary: "Follow-up audit covering open-webui, MCPO, SearxNG, and depth-anything after the registry/node cleanup work."
updated: 2025-11-18
---

## Why this snapshot exists

After fixing the corrupted containerd pause image and restoring n8n, we ran a second pass on the remaining kubeai-system services to make sure nothing else was secretly degraded. This note captures what we found on 2025-11-18, which fixes landed immediately, and which gaps still need attention.

## Quick status table

| Component | Namespace | Node | Observation | Outcome |
|-----------|-----------|------|-------------|---------|
| `open-webui-0` (StatefulSet) | kubeai-system | `codeai-fluxibriserver` | Pod stuck Pending because the helm chart only tolerated amd taints on the Deployment, not the StatefulSet | Added `amd.com/gpu` + `fluxibri.dev/deny-models=true` tolerations to the StatefulSet template and recycled the pod → Running 1/1 |
| `mcpo-*` | kubeai-system | `raspillm8850` | Replica `mcpo-779d4db665-2hxl8` evicted with `ContainerStatusUnknown` after the control-plane hit its ephemeral-storage threshold | Deleted the dead pod so the Deployment could respawn a healthy replica (now green) |
| `searxng` | kubeai-system | `raspillm8850` | Old ReplicaSet pod (`searxng-6b94d58f8c-stbsw`) remained Evicted with `ContainerStatusUnknown`, masking the fact that the new pod was already healthy | Verified fresh ReplicaSet (`searxng-bcb565db-6tzdb`) is Running, then removed the stale pod to clear `kubectl get pods` |
| `depth-anything` | kubeai-system | `codeai-fluxibriserver` | One pod Pending (missing GPU tolerations), second in `ImagePullBackOff` because the local registry does not contain `depth-anything-v3:latest` | Scheduling fix pending; need to push/tag the image into `192.168.1.13:5000` or point to a reachable registry |

## Detailed notes

### Open WebUI StatefulSet tolerations
- Symptom: `open-webui-0` stuck Pending while the Deployment replica on the same node remained healthy.
- `kubectl describe statefulset open-webui -n kubeai-system` showed no tolerations, so the pod could not schedule onto GPU nodes that carry `amd.com/gpu` and `fluxibri.dev/deny-models=true` taints.
- Applied:
  ```bash
  kubectl patch statefulset open-webui \
    -n kubeai-system --type merge \
    -p '{"spec":{"template":{"spec":{"tolerations":[{"key":"amd.com/gpu","operator":"Exists","effect":"NoSchedule"},{"key":"fluxibri.dev/deny-models","operator":"Equal","value":"true","effect":"NoSchedule"}]}}}}'
  kubectl delete pod -n kubeai-system open-webui-0
  ```
- Result: StatefulSet rescheduled onto `codeai-fluxibriserver` and reports `1/1` ready alongside the Deployment replica.

### MCPO eviction cleanup
- `kubectl describe pod mcpo-779d4db665-2hxl8 -n kubeai-system` showed `Reason: Evicted` with the node warning `available: 2572920Ki` vs threshold `3112182830` for ephemeral storage.
- The pod stayed in `ContainerStatusUnknown`, so the Deployment never reclaimed it.
- Action: `kubectl delete pod -n kubeai-system mcpo-779d4db665-2hxl8`.
- Follow-up: Monitor `raspillm8850` disk space (`kubectl describe node raspillm8850 | grep ephemeral`) and consider pruning old images/logs; new MCPO pod is healthy.

### SearxNG ReplicaSet hygiene
- After the node storage incident, ReplicaSet `searxng-6b94d58f8c` left behind pod `searxng-6b94d58f8c-stbsw` with `ContainerStatusUnknown`.
- `kubectl get pods -n kubeai-system | grep searxng` showed both the stale pod and the new `searxng-bcb565db-6tzdb` (Running).
- Verified the new pod is live, then deleted the evicted replica:
  ```bash
  kubectl delete pod -n kubeai-system searxng-6b94d58f8c-stbsw
  ```
- Action item: keep an eye on control-plane ephemeral storage; both MCPO and SearxNG hit the same pressure condition.

### Depth-anything deployment is still blocked
- Current state: `depth-anything-7147b8976f-znjq6` Pending (missing GPU tolerations) and `depth-anything-7147b8976f-2twzm` stuck in `ImagePullBackOff`.
- Registry check: `curl http://192.168.1.13:5000/v2/_catalog` only lists `fluxibri-axera-worker`, so the target image `depth-anything-v3:latest` simply is not present.
- Next steps:
  1. Build/pull the upstream image locally, then push it to the registry mirror (`docker tag ... 192.168.1.13:5000/depth-anything-v3:latest && docker push ...`).
  2. Alternatively, change the Deployment image to a reachable registry (e.g., `ghcr.io/flux-labs/depth-anything-v3:latest`) until the mirror is populated.
  3. Mirror the toleration patch we used for Open WebUI if the workload really needs to sit on tainted GPU nodes.

## Recommendations going forward

1. **Ephemeral storage alerts** — Add `kubectl top node` + `kubectl describe node ... | grep -A3 "ephemeral-storage"` to the daily checklist so we do not silently hit the eviction threshold again.
2. **Registry hygiene** — Document which images are expected inside `192.168.1.13:5000` and set up a quick validation script (even `curl .../_catalog | jq`) before deploying workloads that rely on local mirrors.
3. **Depth-anything follow-up** — Blocked until the image exists; schedule time to build/push or retarget the Deployment, then rerun `kubectl rollout status -n kubeai-system deploy/depth-anything`.
4. **Docs** — This file plus `CLUSTER_STATUS_README.md` now point operators to the latest status so they do not rely on the 2025-11-17 snapshot alone.

## Command log (abridged)

- `kubectl get pods -n kubeai-system`
- `kubectl describe pod <name> -n kubeai-system`
- `kubectl patch statefulset open-webui ...`
- `kubectl delete pod -n kubeai-system <name>`
- `kubectl debug node/codeai-fluxibriserver --image=alpine -- cat /etc/rancher/k3s/registries.yaml`
- `curl http://192.168.1.13:5000/v2/_catalog`

These commands live in the shell history inside `logs/cluster_checks/2025-11-18-searxng-openwebui.log` for auditors.
