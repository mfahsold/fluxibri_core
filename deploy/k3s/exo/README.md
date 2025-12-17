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
- **Model cache:** shared RWX PVC mounted at `/models` (`EXO_HOME=/models/exo`)

## Deploy

```bash
kubectl apply -f deploy/k3s/exo/exo.yaml
kubectl -n kubeai-system rollout status ds/exo-node
```

## Verify

```bash
kubectl -n kubeai-system get pods -l app=exo -o wide
curl -s http://exo-api.kubeai-system.svc.cluster.local/v1/models | jq
```

## Notes

- Discovery defaults to UDP (`--discovery-module udp`) on port `5678`. In clustered K3s environments, you may need Netbird or manual discovery if UDP broadcast is restricted.
- Adjust inference engine and ports in `deploy/k3s/exo/exo.yaml` (`--inference-engine`, `--chatgpt-api-port`).
- Keep the shared model cache RWX so Exo can reuse downloads across nodes.
