---
title: "Service Coordination Playbook"
summary: "Guide to operating Open WebUI, n8n, and ComfyUI on the Fluxibri cluster with KubeAI as the shared backend." 
updated: 2025-11-18
---

## Service Coordination Playbook

Fluxibri’s user-facing experience centers on three clustered services: Open WebUI, n8n, and ComfyUI. KubeAI continues to power inference behind the scenes, but it is treated as shared infrastructure rather than a day-to-day touchpoint.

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
| **Open WebUI** | `kubeai-system` | `https://openwebui.fluxibri.lan` | Fixed replica (can scale horizontally) | `cpu-default` |
| **n8n Automation** | `kubeai-system` (`automation` compose profile) | `https://n8n.fluxibri.lan` | Queue mode (Redis) + horizontal workers | `cpu-default` |
| **ComfyUI** | `kubeai-system` | `https://comfyui.fluxibri.lan` | KEDA HTTP scale-to-zero | `gpu-low-priority` |

Use this table when adding new nodes: if a node lacks GPU resources, give it the CPU-focused workloads (n8n, orchestrator, retriever) and keep ComfyUI/vLLM pinned to the GPU node with taints + tolerations.

## 🎛️ Resource Guardrails

- **GPU scheduling**: Reserve AMD RDNA3 GPU for either ComfyUI or the “big” LLM worker using priority classes. Scaling up big worker should preempt ComfyUI automatically.
- **CPU & Memory**: Open WebUI, n8n, and the orchestrator share the control plane. Set VPA limits based on `docs/architecture/RESOURCE_STRATEGY.md` and keep `N8N_EXECUTIONS_MODE=queue` so job spikes move onto workers instead of the web pod.
- **Storage**: PVC snapshots for `comfyui-models` and `n8n-postgres` run nightly. Update `docs/architecture/RESOURCE_STRATEGY.md` when resizing.
- **Network**: Traefik terminates TLS for API + n8n; NGINX handles ComfyUI due to the KEDA HTTP interceptor requirement. Document every ingress change under version control.

## 🔍 Health + Validation Checklist

| Check | Command | Reason |
|-------|---------|--------|
| Open WebUI availability | `curl -vk https://openwebui.fluxibri.lan` | Verifies ingress, TLS, and KubeAI connectivity for the primary UI. |
| LLM round-trip | `./fluxibri ask "ping"` | Confirms orchestrator + workers + Redis are reachable. |
| n8n credentials | Login → Credentials menu (auto-populated) | Verifies ConfigMap-based secrets. |
| ComfyUI availability | `./scripts/check-comfyui-availability.sh` | Confirms GPU node + PVCs + ingress. |
| Cluster pressure | `kubectl top nodes` and Grafana dashboards | Detects contention before hitting QoS eviction. |
| Autoscaling safety | `kubectl get kedahttpscaledobjects -A` | Ensures scale-to-zero objects remain synced. |

Run the relevant line after each deployment; include results in change logs when touching multiple services.

## 🔄 Coordinated Rollout Order

1. **Open WebUI** – Roll out UI/environment changes first so users always land on the latest configuration. Reapply `deploy/k3s/open-webui-deployment.yaml` (or run the automation script) and `curl -vk https://openwebui.fluxibri.lan` to verify.
2. **n8n** – Apply ConfigMap/Secret updates, restart deployment, execute workflow smoke tests (webhook → LLM call). Queue mode ensures the web pod stays light.
3. **ComfyUI** – Apply KEDA/deployment manifests, download models via job, run quick test script, and optionally fire a real request to trigger scale-up.

This order limits downtime: the UI stays accurate, n8n routing remains stable, and ComfyUI consumes GPU resources only after the first two are healthy.

## 📅 Next Steps Toward Full Potential

- **Unified Observability**: Add dashboards tying LLM latency, n8n queue depth, and ComfyUI queue metrics together so regressions show up in one panel. Use Prometheus labels (`service="comfyui"` etc.).
- **Capacity Planning**: Document GPU/CPU overcommit ratios in `docs/architecture/RESOURCE_STRATEGY.md` and link budgets to actual Grafana alerts.
- **Automated Workload Placement**: Expand node labels (`kubeai.org/device`) + taints so new hardware slots directly into the matrix above without editing manifests beyond node selectors.
- **Disaster Recovery**: Snapshot PVCs (`comfyui-models`, `n8n-postgres`) nightly and store metadata under `backups/README.md`.

Keeping these guardrails explicit ensures KubeAI, n8n, and ComfyUI stay in lockstep even as we add nodes or new services.
