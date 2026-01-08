---
title: "Exo Deployment Guide"
summary: "Build, tag, update DaemonSets, and validate the distributed Exo inference stack"
updated: 2026-01-08
---

# Exo Deployment Guide (K3s)

> **📖 For comprehensive vLLM vs. Exo comparison and decision guidance, see [LLM Inference Stack Guide](../../3_reference/LLM_Inference_Stack_Guide.md).**  
> This guide focuses on Exo build/deployment operations.

This guide covers image builds, updating Kubernetes DaemonSets, health checks, and common troubleshooting for the Exo distributed inference stack.

- Deployment modes overview: docs/2_how-to/deploy/Deployment_Modes.md
- Default deploy targets now run a kube-context guard and a post-deploy Exo smoke test (see below for env toggles).

## Build & Tags

We maintain split DaemonSets per architecture. Build and tag images per-arch:

```bash
# AMD64
docker buildx build --builder distributed-builder \
  --platform linux/amd64 \
  -t 192.168.1.12:5000/exo:v2-stdout-amd64-fix \
  -f Dockerfile.exo-cached \
  --push

# ARM64
docker buildx build --builder distributed-builder \
  --platform linux/arm64 \
  -t 192.168.1.12:5000/exo:v2-fixed-arm64 \
  -f Dockerfile.exo-cached \
  --push
```

If the registry CA is not yet installed locally, use the documented temporary fallback output format (`registry.insecure=true`). Prefer CA trust for production.

### Preflight guard (kube context)

All deploy targets in deploy/k3s run `predeploy` first. By default the guard expects the API server at `https://192.168.1.12:6443`. Override or bypass:

```bash
# Point guard at a different API server (e.g., local k3s)
KUBE_GUARD_EXPECT_SERVER=https://127.0.0.1:6443 make -C deploy/k3s deploy

# Skip guard (not recommended)
SKIP_KUBE_GUARD=1 make -C deploy/k3s deploy
```

## Update DaemonSets

```bash
kubectl set image ds/exo-cluster-amd64 -n kubeai-system exo=192.168.1.12:5000/exo:v2-stdout-amd64-fix
kubectl set image ds/exo-cluster-arm64 -n kubeai-system exo=192.168.1.12:5000/exo:v2-fixed-arm64
kubectl rollout status ds/exo-cluster-amd64 -n kubeai-system --timeout=180s
kubectl rollout status ds/exo-cluster-arm64 -n kubeai-system --timeout=180s
```

If a pod remains stuck in `PodInitializing` while pulling an image from the self-signed registry, pre-pull on the node:

```bash
for host in 192.168.1.16 192.168.1.157 192.168.1.12; do
  ssh codeai@$host "sudo ctr -n k8s.io images pull --skip-verify 192.168.1.12:5000/exo:v2-stdout-amd64-fix" || true
done
```

## Health Checks

API check (OpenAI-compatible):

```bash
curl -s http://exo-api.default.svc.cluster.local:8000/v1/models | jq
```

Expected: JSON with available models.

### Automated smoke test

- `make -C deploy/k3s deploy` and `quick-deploy` automatically run `smoke-exo` unless `SKIP_SMOKE=1`.
- Configure the target API and TLS mode:
  ```bash
  SMOKE_API_URL=https://api.fluxibri.lan SMOKE_INSECURE=1 make -C deploy/k3s deploy
  ```
- Run manually anytime:
  ```bash
  make -C deploy/k3s smoke-exo
  # or directly
  API_URL=http://exo-api.default.svc.cluster.local:8000 bash scripts/exo-smoke.sh
  ```

## Troubleshooting

- CrashLoop with Python 3.13 `multiprocessing` context: fixed by patching `mp.set_start_method("spawn")` in container build (Dockerfile.exo-cached includes a safe wrapper).
- Registry TLS errors: install CA per docs/2_how-to/setup/Registry_TLS_Complete_Setup.md or use the temporary insecure output flag for buildx.
- Probes failing: readiness/liveness hit `/v1/models` on port 52415; increase `initialDelaySeconds` if the first start is slow due to model cache warmup.

## Next Steps

- Integrate performance dashboards (Kepler/Grafana) and run smoke tests.
- For multi-arch manifest unification, add a manifest list after both images exist; current deployment uses arch-split DaemonSets for clarity.
