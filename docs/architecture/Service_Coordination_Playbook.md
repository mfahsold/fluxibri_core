---
title: "Service Coordination Playbook"
summary: "Guide to operating KubeAI, n8n, and ComfyUI together on the Fluxibri cluster without starving resources."
updated: 2025-11-18
---

## Service Coordination Playbook

Fluxibri currently exposes three user-facing pillars:

1. **KubeAI-backed LLM stack** (API server, orchestrator, workers)
2. **n8n automation layer** (workflow runner + Postgres/Redis)
3. **ComfyUI image generation** (GPU-heavy, scale-to-zero)

This playbook documents how to keep those services reproducible via infrastructure-as-code while squeezing maximum value out of the available hardware.

## 🧱 Shared IaC Pipeline

See the detailed workflow in [`docs/how-to/Service_Configuration_Automation.md`](../how-to/Service_Configuration_Automation.md); the table below summarizes the same stages at a glance. For day-to-day rollouts run `scripts/ops/service_config_apply.sh --validate` so the same steps execute with one command.

| Stage | Description | Applies To |
|-------|-------------|------------|
| Author | Update manifests or docker compose profiles (`deploy/k3s/*.yaml`, `.env`, `.env.local`). | All services |
| Validate | Run `./scripts/quickstart.sh` locally (builds images, runs tests) + service-specific smoke tests (`./scripts/test_comfyui_quick.sh`, `./fluxibri ask`, `n8n import`). | All |
| Apply | `kubectl apply -f` or `docker compose --profile automation up -d <svc>` from CI or operator workstation. | All |
| Observe | Grafana dashboards + service-specific health checks. | All |

When proposing changes, bundle the manifest edits, `.env.example` updates, and workflow exports in a single PR referencing `AGENTS.md`.

## 📊 Service Matrix

| Service | Namespace / Profile | Entry Point | Scaling Mode | Priority |
|---------|--------------------|-------------|--------------|----------|
| **KubeAI (LLM API + workers)** | `kubeai-system` | `https://api.fluxibri.lan/v1` | Static baseline replicas + cascade scheduler | `gpu-high-priority` for big workers, `cpu-default` for orchestrator |
| **n8n Automation** | `kubeai-system` (`automation` compose profile) | `https://n8n.fluxibri.lan` | Queue mode (Redis) + horizontal workers | `cpu-default` |
| **ComfyUI** | `kubeai-system` | `https://comfyui.fluxibri.lan` | KEDA HTTP scale-to-zero | `gpu-low-priority` |

Use this table when adding new nodes: if a node lacks GPU resources, give it the CPU-focused workloads (n8n, orchestrator, retriever) and keep ComfyUI/vLLM pinned to the GPU node with taints + tolerations.

## 🎛️ Resource Guardrails

- **GPU scheduling**: Reserve AMD RDNA3 GPU for either ComfyUI or the “big” LLM worker using priority classes. Scaling up big worker should preempt ComfyUI automatically.
- **CPU & Memory**: n8n and orchestrator share the control plane. Set VPA limits based on `docs/architecture/RESOURCE_STRATEGY.md` and keep `N8N_EXECUTIONS_MODE=queue` so job spikes move onto workers instead of the web pod.
- **Storage**: PVC snapshots for `comfyui-models` and `n8n-postgres` run nightly. Update `docs/architecture/RESOURCE_STRATEGY.md` when resizing.
- **Network**: Traefik terminates TLS for API + n8n; NGINX handles ComfyUI due to the KEDA HTTP interceptor requirement. Document every ingress change under version control.

## 🔍 Health + Validation Checklist

| Check | Command | Reason |
|-------|---------|--------|
| LLM round-trip | `./fluxibri ask "ping"` | Confirms orchestrator + workers + Redis are reachable. |
| n8n credentials | Login → Credentials menu (auto-populated) | Verifies ConfigMap-based secrets. |
| ComfyUI availability | `./scripts/check-comfyui-availability.sh` | Confirms GPU node + PVCs + ingress. |
| Cluster pressure | `kubectl top nodes` and Grafana dashboards | Detects contention before hitting QoS eviction. |
| Autoscaling safety | `kubectl get kedahttpscaledobjects -A` | Ensures scale-to-zero objects remain synced. |

Run the relevant line after each deployment; include results in change logs when touching multiple services.

## 🔄 Coordinated Rollout Order

1. **KubeAI baseline** – Rebuild API + orchestrator images via `./scripts/quickstart.sh`, apply manifests, run `./fluxibri ask`. This validates Redis, TLS certs, and worker registration.
2. **n8n** – Apply ConfigMap/Secret updates, restart deployment, execute workflow smoke tests (webhook → LLM call). Queue mode ensures the web pod stays light.
3. **ComfyUI** – Apply KEDA/deployment manifests, download models via job, run quick test script, and optionally fire a real request to trigger scale-up.

This order limits downtime: ComfyUI depends on GPU capacity but not vice-versa, so fix LLM/n8n first before tapping GPU time.

## 📅 Next Steps Toward Full Potential

- **Unified Observability**: Add dashboards tying LLM latency, n8n queue depth, and ComfyUI queue metrics together so regressions show up in one panel. Use Prometheus labels (`service="comfyui"` etc.).
- **Capacity Planning**: Document GPU/CPU overcommit ratios in `docs/architecture/RESOURCE_STRATEGY.md` and link budgets to actual Grafana alerts.
- **Automated Workload Placement**: Expand node labels (`kubeai.org/device`) + taints so new hardware slots directly into the matrix above without editing manifests beyond node selectors.
- **Disaster Recovery**: Snapshot PVCs (`comfyui-models`, `n8n-postgres`) nightly and store metadata under `backups/README.md`.

Keeping these guardrails explicit ensures KubeAI, n8n, and ComfyUI stay in lockstep even as we add nodes or new services.
