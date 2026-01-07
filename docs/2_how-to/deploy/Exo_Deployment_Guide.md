---
title: "Exo Deployment Guide"
summary: "Build, tag, update DaemonSets, and validate the distributed Exo inference stack"
updated: 2026-01-07
---

# Exo Deployment Guide (K3s)

This guide covers image builds, updating Kubernetes DaemonSets, health checks, and common troubleshooting for the Exo distributed inference stack.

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

## Troubleshooting

- CrashLoop with Python 3.13 `multiprocessing` context: fixed by patching `mp.set_start_method("spawn")` in container build (Dockerfile.exo-cached includes a safe wrapper).
- Registry TLS errors: install CA per docs/2_how-to/setup/Registry_TLS_Complete_Setup.md or use the temporary insecure output flag for buildx.
- Probes failing: readiness/liveness hit `/v1/models` on port 52415; increase `initialDelaySeconds` if the first start is slow due to model cache warmup.

## Next Steps

- Integrate performance dashboards (Kepler/Grafana) and run smoke tests.
- For multi-arch manifest unification, add a manifest list after both images exist; current deployment uses arch-split DaemonSets for clarity.
