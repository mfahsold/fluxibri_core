---
title: "Depth-Anything V3 Helm Setup"
summary: Step-by-step guide for deploying the Depth-Anything V3 service on K3s using the new Helm chart.
updated: 2025-11-14
---

## Prerequisites

- K3s or Kubernetes cluster with access to the `kubeai-system` namespace
- Fluxibri container registry (`192.168.1.13:5000`) containing the `depth-anything-v3` image
- Existing Hugging Face token stored as a Kubernetes Secret (`huggingface-token`)
- Traefik ingress controller with `websecure` entrypoint

## Chart Location

The chart lives at `deploy/k3s/depth-anything-v3/chart`. It packages the Deployment, Service, PVCs, and Ingress that previously required raw manifests.

## Configuration

Key knobs in `values.yaml`:
- `image.repository` / `image.tag`: Which container build to run
- `dataVolume` & `modelsVolume`: Storage class + size for outputs and model cache
- `huggingFaceSecret`: Name/key for the secret holding `HF_TOKEN`
- `ingress.host` & `ingress.tls.secretName`: Route depth requests through Traefik with TLS
- `resources`: CPU/memory requests and limits for the pod

## Deploy

```bash
NAMESPACE=kubeai-system
helm upgrade --install depth-anything-v3 ./deploy/k3s/depth-anything-v3/chart \
  --namespace "${NAMESPACE}" \
  --create-namespace \
  --values ./deploy/k3s/depth-anything-v3/chart/values.yaml
```

## Validate

1. `kubectl -n kubeai-system get pods -l app.kubernetes.io/name=depth-anything`
2. `kubectl -n kubeai-system get pvc | grep depth-anything`
3. `kubectl -n kubeai-system get ingress depth-anything-v3`
4. Browse to `https://depth.fluxibri.lan` and confirm the Gradio UI loads.

## Cleanup

```bash
helm uninstall depth-anything-v3 --namespace kubeai-system
kubectl -n kubeai-system delete pvc depth-anything-v3-data depth-anything-v3-models
```
