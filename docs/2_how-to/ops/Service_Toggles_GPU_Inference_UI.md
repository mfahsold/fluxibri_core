---
title: "Service Toggles, GPU Glance, and Inference Layered UI"
summary: "How to enable/disable Exo shards, verify GPU readiness, and reach the layered Inference UI."
updated: 2025-12-21
---

## What this covers
- Quick kubectl snippets to enable/disable sharded Exo, the single-node Exo deployment, and the `inference-image-layered` UI.
- Lightweight GPU visibility checks (CLI and Grafana) plus pod health.
- How to open the layered Inference UI from a workstation via port-forward.

## Prerequisites
- kubectl pointed at the Fluxibri cluster with credentials that can scale deployments/daemonsets.
- Repository scripts available locally (`scripts/ops/exo_gpu_probe.sh`).
- LAN/DNS entries for `fluxibri.lan` (for splash screen and Grafana).

## Fast service toggles

| Service | Enable | Disable | Notes |
| --- | --- | --- | --- |
| Exo (sharded, DaemonSet) | `kubectl scale -n kubeai-system ds/exo --replicas=1` | `kubectl scale -n kubeai-system ds/exo --replicas=0` | Uses distributed shards across AMD + Jetson + laptop where schedulable. |
| Exo (single node, fallback) | `kubectl scale -n kubeai-system deploy/exo-noshard --replicas=1` | `kubectl scale -n kubeai-system deploy/exo-noshard --replicas=0` | Keeps a non-sharded replica for models that cannot shard. |
| Inference Layered UI | `kubectl scale -n default deploy/inference-image-layered --replicas=1` | `kubectl scale -n default deploy/inference-image-layered --replicas=0` | Uses the AMD GPU on `gpu-worker-amd` (requests 1 `amd.com/gpu`). |

Validation after scaling:

```bash
kubectl get pods -n kubeai-system -l app=exo -o wide
kubectl get pods -n default -l app=inference-image-layered -o wide
```

## GPU visibility and monitoring

- Quick device probe per Exo pod (tinygrad devices + OpenCL platforms):

```bash
scripts/ops/exo_gpu_probe.sh
```

- Resource view from the control plane:

```bash
kubectl top nodes --use-protocol-buffers
kubectl top pods -A --use-protocol-buffers | head
```

- Dashboards: Grafana at `https://grafana.fluxibri.lan` (GPU, node, and pod dashboards). Use the splash screen (see below) for a quick link.

## Access the Inference layered UI

1) Confirm the pod is running:

```bash
kubectl get pods -n default -l app=inference-image-layered -o wide
```

2) Port-forward the service to your workstation and open the UI:

```bash
kubectl -n default port-forward svc/inference-image-layered 7869:80
# then browse http://localhost:7869
```

3) If the UI is stale or stuck, restart the deployment:

```bash
kubectl rollout restart deploy/inference-image-layered -n default
```

The deployment uses `/var/lib/exo-models` on `gpu-worker-amd` for weights and requests 30Gi memory plus an AMD GPU.

## Splash screen quick actions

The Fluxibri splash screen (`https://fluxibri.lan`) now renders a control board that:
- Shows copy-to-clipboard snippets for the toggles above.
- Links to Grafana for GPU/pod dashboards.
- Provides the Inference Layered port-forward command and rollout check.

Manifest: `deploy/k3s/apps/dashboard/splash-screen.yaml` (ConfigMap-backed HTML served by nginx).
