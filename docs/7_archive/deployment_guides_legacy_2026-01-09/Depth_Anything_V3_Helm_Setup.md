---
title: "Depth-Anything V3 Helm Setup"
summary: Step-by-step guide for deploying the Depth-Anything V3 service on K3s using the new Helm chart.
updated: 2025-11-20
---

## Prerequisites

- K3s or Kubernetes cluster with access to the `kubeai-system` namespace
- Fluxibri container registry (`192.168.1.12:5000`) containing the ROCm build `depth-anything-v3:rocm`
- Existing Hugging Face token stored as a Kubernetes Secret (`huggingface-token`)
- Traefik ingress controller with `websecure` entrypoint
- Local kubeconfig (e.g., `k3s-config.yaml`) and permission to pass it via `--kubeconfig` or `KUBECONFIG` for every `helm`/`kubectl` invocation below

## Chart Location

The chart lives at `deploy/k3s/depth-anything-v3/chart`. It packages the Deployment, Service, PVCs, and Ingress that previously required raw manifests.

## Configuration

Key knobs in `values.yaml`:
- `image.repository` / `image.tag`: Defaults to the ROCm build (`:rocm`) tailored for the AMD RX 7900 node
- `dataVolume` & `modelsVolume`: Storage class + size for outputs and the Hugging Face cache (defaults: 50Gi / 150Gi)
- `huggingFaceSecret`: Name/key for the secret holding `HF_TOKEN`
- `ingress.host` & `ingress.tls.secretName`: Route depth requests through Traefik with TLS
- `resources`: Includes CPU/memory plus `amd.com/gpu: "1"` to guarantee exclusive access to the AMD GPU
- `nodeSelector` / `tolerations`: Pin the workload to `codeai-fluxibriserver` (`gpu-type: amd-rdna3`) and allow the local GPU taints
- `env`: Tunables passed into the container (`DA3_MODEL_ID`, `DA3_PROCESS_RES`, etc.)

> ℹ️ **Base image**: `deploy/docker/depth-anything-v3/Dockerfile` now starts from `rocm/pytorch:rocm6.0.2_ubuntu22.04_py3.10_pytorch_2.1.2`, the only published ROCm 6.0.x tag that contains PyTorch 2.1.2. Running `docker build -t depth-anything-v3:latest -f deploy/docker/depth-anything-v3/Dockerfile .` will always pull a valid upstream layer before layering our Gradio app.

## Deploy

```bash
NAMESPACE=kubeai-system
KUBECONFIG_FILE=./k3s-config.yaml  # adjust if your kubeconfig lives elsewhere
helm upgrade --install depth-anything-v3 ./deploy/k3s/depth-anything-v3/chart \
  --kubeconfig "${KUBECONFIG_FILE}" \
  --namespace "${NAMESPACE}" \
  --create-namespace \
  --values ./deploy/k3s/depth-anything-v3/chart/values.yaml
```

If you built a fresh container locally, push it to the registry first:

```bash
docker build -t depth-anything-v3:latest -f deploy/docker/depth-anything-v3/Dockerfile .
docker tag depth-anything-v3:latest 192.168.1.12:5000/depth-anything-v3:rocm
docker push 192.168.1.12:5000/depth-anything-v3:rocm
```

## Validate

Reuse the same `KUBECONFIG_FILE` value from the deploy step (or set it again) before running the checks:

1. `kubectl --kubeconfig "${KUBECONFIG_FILE}" -n kubeai-system get pods -l app.kubernetes.io/name=depth-anything`
2. `kubectl --kubeconfig "${KUBECONFIG_FILE}" -n kubeai-system get pvc | grep depth-anything`
3. `kubectl --kubeconfig "${KUBECONFIG_FILE}" -n kubeai-system get ingress depth-anything-v3`
4. `kubectl --kubeconfig "${KUBECONFIG_FILE}" -n kubeai-system describe pod -l app.kubernetes.io/name=depth-anything | grep -A4 amd.com/gpu`
5. Browse to `https://depth.fluxibri.lan` and confirm the Gradio UI loads.

## Cleanup

```bash
helm uninstall depth-anything-v3 --kubeconfig "${KUBECONFIG_FILE}" --namespace kubeai-system
kubectl --kubeconfig "${KUBECONFIG_FILE}" -n kubeai-system delete pvc depth-anything-v3-data depth-anything-v3-models
```
