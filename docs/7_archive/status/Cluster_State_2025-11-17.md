---
title: "Cluster Working State — 2025-11-17"
summary: "Post-Axera baseline of the Fluxibri K3s + KubeAI stack, including active services, model catalog, and open issues."
updated: 2025-11-17
---

## Overview

We disabled the Axera worker path and verified that the core CPU/GPU services continue to run cleanly under K3s. This snapshot captures the current state of the cluster so future changes have a known-good baseline.

## Running services

| Namespace | Component | Status | Notes |
|-----------|-----------|--------|-------|
| `kubeai-system` | `kubeai` deployment | ✅ Ready | Handles autoscaling + proxy duties; logs show healthy leader loop on `/v1/chat/completions` traffic. |
| `kubeai-system` | `open-webui`, `mcpo`, `searxng`, `n8n`, `postgres-n8n`, `splash-screen` | ✅ Ready | All pods report 1/1 and zero recent restarts. |
| `kubeai-system` | `model-qwen2-5-*`, `llama3-2-3b`, `raptor-mini` | ✅ Ready | Replica counts match expectations after Axera cleanup. |
| `kube-system` | Core add-ons (coredns, metrics-server, device plugins) | ⚠️ Mixed | AMD restarter + host-network Traefik still pending/image errors; track separately (non-blocking for inference). |
| `monitoring` | Prometheus node exporters | ⚠️ Pending | Duplicate monitoring stack remains (see cleanup note in Action Items). |

## Model catalog (post-Axera)

Active models reported by `kubectl -n kubeai-system get models`:

- Logical tiers: `llmd-micro`, `llmd-small`, `llmd-big`, plus `llama3-2-3b` for general use.
- Legacy/experimental Qwen entries kept for reference: `qwen2-5-{0.5b,1.5b,3b,7b,14b}`, coder variants, and `raptor-mini`.
- Axera-specific CRDs (`qwen3-axera-0-6b`, `qwen3-axera-1-7b`) were deleted at 11:15 CET and no pods remain with `backend=axera-npu`.

## Endpoint checks

- Started a temporary `kubectl port-forward svc/kubeai 18080:80` and issued a test POST to `/v1/chat/completions` with `model=llmd-micro`. The proxy responded `404 page not found`, indicating the service is reachable but still expects the OpenAI paths to be fronted via the Fluxibri API server (documented in Issues below).
- `kubectl logs deploy/kubeai` confirms the proxy is healthy, performing autoscaling loops, and aggregating metrics from `10.42.2.133:8080`.

## Known issues / follow-ups

1. **OpenAI `/v1` path returns 404 via direct service port.**
   - Likely due to routing expectations (Fluxibri API server usually fronts `/v1`).
   - Action: keep using the API server/Open WebUI endpoints; investigate proxy routing before exposing KubeAI directly.
2. **Pending/PODInitializing add-ons:**
   - `amdgpu-device-plugin-restarter`, `traefik-hostnet-*`, several `monitoring-prometheus-node-exporter-*` pods remain pending/ImagePullBackOff.
   - Non-blocking, but should be pruned or fixed when consolidating infra.
3. **Duplicate monitoring stack.**
   - Both `monitoring` and `prometheus` namespaces are present. Cleanup script lives in `HA_FIX_PLAN.md`; we should execute it once current work stabilizes.

## Action items

- [ ] Validate Fluxibri API server + Open WebUI still list only `llmd-*` tiers (requires client test once routing question above is answered).
- [ ] Remove obsolete `monitoring` namespace and associated Helm release as described in `CLUSTER_STATUS_README` (now archived).
- [ ] Decide whether to keep the legacy Qwen model CRDs or replace them with logical tiers only.

## References

- `kubectl get pods -A` run at 2025-11-17 11:19 CET (see logs in `docs/status/archive/Cluster_Status_2025-11-10.md` for earlier snapshots).
- Model manifests: `deploy/k3s/kubeai-ollama-models.yaml`, `deploy/k3s/kubeai-models-extended.yaml`.
- Axera profiles (currently unused): `deploy/k3s/kubeai-resource-profiles-enhanced.yaml` and `deploy/k3s/kubeai-axera-models.yaml`.
