# DEPRECATED

KubeAI is now a **legacy stack**. Fluxibri's primary inference engine is **Exo** per the PRD and v2 migration plan.

## Current Status (2025-12-17)

**Exo Migration**: IN PROGRESS
- ✅ Exo Docker image building
- ⏳ DaemonSet deployment pending
- ⏳ Open WebUI integration pending

## Use Instead

Primary inference engine:
- `deploy/k3s/exo/exo.yaml` - Exo DaemonSet deployment
- `deploy/k3s/exo/README.md` - Exo documentation
- `docs/2_how-to/deploy/Exo_Quick_Reference.md` - Quick reference

## Why Exo?

| Feature | KubeAI | Exo |
|---------|--------|-----|
| Architecture | Master-worker | P2P mesh |
| Model Partitioning | Manual sharding | Automatic |
| Device Discovery | Manual config | Auto-discovery (UDP) |
| Hardware Support | GPU-focused | CPU, GPU, NPU, mixed |
| API | Custom + OpenAI | OpenAI-compatible |
| Setup Complexity | High (Helm, CRDs) | Low (single DaemonSet) |

## Important Exception

**Axera NPU integration** still uses KubeAI Model CRD until device mounting is resolved (see `CLUSTER_STATE.md`).

Files still active:
- `deploy/k3s/kubeai/models/qwen3-4b-axera.yaml`
- `deploy/k3s/kubeai/helm/values-fluxibri.yaml` (Axera ResourceProfile)

## Rollback Plan

If Exo has issues, KubeAI can be re-enabled:

```bash
# Scale up KubeAI models
kubectl scale model qwen2-5-3b-instruct -n kubeai-system --replicas=1

# Revert Open WebUI
helm upgrade open-webui ./chart -n kubeai-system -f values-kubeai.yaml
```

## Legacy Manifests

These files remain for:
1. Historical reference
2. Emergency rollback
3. Axera NPU integration (active)

**Do not delete** without consulting the migration plan: `docs/5_development/cluster_cleanup_plan.md`

---

**Deprecated**: 2025-12-17
**Removal Target**: 2025-12-31 (except Axera)
