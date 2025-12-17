---
title: "Exo Deployment (K3s)"
summary: "Run the Exo distributed inference daemonset and expose its ChatGPT-compatible API."
updated: 2025-12-17
---

## Overview

- **Namespace:** `kubeai-system`
- **DaemonSet:** `exo-node`
- **Service:** `exo-api` (ClusterIP)
- **API base:** `http://exo-api.kubeai-system.svc.cluster.local/v1`
- **Model cache:** hostPath at `/var/lib/exo-models` mounted to `/models` (per-node cache)

## Deploy

```bash
docker build -f deploy/k3s/exo/Dockerfile -t 192.168.1.12:5000/exo:latest .
docker push 192.168.1.12:5000/exo:latest

kubectl apply -f deploy/k3s/exo/exo.yaml
kubectl -n kubeai-system rollout status ds/exo-node
```

## Verify

```bash
kubectl -n kubeai-system get pods -l app=exo -o wide
curl -s http://exo-api.kubeai-system.svc.cluster.local/v1/models | jq
```

## Notes

- The DaemonSet uses a hostPath cache so each node maintains its own shard store; Exo syncs shards over the P2P mesh.
- The init container ensures `/models/exo` and `/models/huggingface` are writable by the `exo` user (uid 1000).
- The bundled Dockerfile adds `clang` + `llvmlite` (pinned for Tinygrad compatibility), a `sitecustomize` shim for deprecated `initialize()`/legacy pass-manager symbols, and a tinygrad LLVM pass-manager fallback.
- Memory defaults assume Tinygrad-backed models; 12Gi limits are recommended for 1B models to avoid OOMKills.
- Discovery defaults to UDP (`--discovery-module udp`) on port `5678`. In clustered K3s environments, you may need Netbird or manual discovery if UDP broadcast is restricted.
- The manifest currently targets `amd64` nodes only; build/push a multi-arch image before widening scheduling.
- Adjust inference engine and ports in `deploy/k3s/exo/exo.yaml` (`--inference-engine`, `--chatgpt-api-port`).
- Keep the shared model cache RWX so Exo can reuse downloads across nodes.
