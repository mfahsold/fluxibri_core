---
title: "Service Configuration Automation Blueprint"
summary: "Git-driven workflow for configuring KubeAI, n8n, and ComfyUI across Compose and K3s environments."
updated: 2025-11-18
---

## Purpose

This blueprint describes how to automate the configuration of Fluxibri's three user-facing services—KubeAI, n8n, and ComfyUI—using the same Git-managed workflow. It builds on the existing quickstart tooling, declarative manifests, and service-specific guides so every change (from environment variables to PVC tuning) is reproducible on laptops and the production K3s cluster.

## Building Blocks

| Layer | Tooling | Notes |
|-------|---------|-------|
| Environment defaults | `.env`, `.env.local`, `pkg/config` (Viper) | `.env` stores shared defaults, `.env.local` holds developer-specific overrides; `config.LoadAll()` enforces precedence. |
| Artifact build | `./scripts/quickstart.sh` | Rebuilds CLI, workers, and container images; detects env/manifest changes and pins tags to `git rev-parse --short HEAD`. |
| Stack launcher | `./fluxibri up --non-interactive` | Starts/validates Compose or K3s workflows; preferred over ad-hoc `docker compose` commands. |
| Kubernetes deploy | `kubectl apply -f deploy/k3s/*.yaml` | Service manifests, ConfigMaps, Secrets, jobs, and scaled objects all live under version control. |
| Validation | `./fluxibri ask`, `scripts/test_comfyui_quick.sh`, n8n workflow smoke tests | Run after every config change; record results in PR notes per `AGENTS.md`. |

## Automation Flow

1. **Edit configuration in Git** (env files, manifests, workflow exports).
2. **Run `./scripts/quickstart.sh`** to rebuild images and regenerate configs (skippable for docs-only changes).
3. **Apply manifests** to the target environment (Compose profile for local tests, K3s for production) using the commands below or the helper script described later.
4. **Execute validation checklist** (service-specific commands) before merging.
5. **Commit + open PR**, referencing `AGENTS.md`, and let CI or reviewers re-run the same scripted steps.

## Service-Specific Automation

### 1. KubeAI Stack (API, orchestrator, workers)

| Aspect | Configuration Source | Deployment Action | Validation |
|--------|----------------------|-------------------|------------|
| API/orchestrator env vars | `.env` defaults + `.env.local` overrides (`KUBEAI_ENDPOINT`, TLS paths, Redis URLs) | `./scripts/quickstart.sh` → `kubectl apply -f deploy/k3s/kubeai-api.yaml` (or `fluxibri up --quick` for Compose smoke test) | `./fluxibri ask "ping"`, check orchestrator logs. |
| Worker/resource profiles | `deploy/k3s/models/*.yaml`, `.env` worker flags | `kubectl apply -f deploy/k3s/models/` | `kubectl get models`, `kubectl logs deployment/orchestrator`. |
| Redis/TLS | `deploy/k3s/redis/*.yaml`, `certs/` outputs | `./scripts/setup_tls.sh` (if needed) + `kubectl apply -f` | `redis-cli -h redis.kubeai-system.svc ping`. |

Automation Tips:
- Keep `.env.example` in sync when adding new knobs.
- Use `config.MustGetString()` for required envs so missing values fail fast.
- Record every resource-profile tweak in `CHANGELOG.md` under `[Unreleased]`.

### 2. n8n Automation Layer

| Aspect | Configuration Source | Deployment Action | Validation |
|--------|----------------------|-------------------|------------|
| Credentials / endpoints | `deploy/k3s/n8n-config.yaml` (ConfigMap + Secrets) | `kubectl apply -f deploy/k3s/n8n-config.yaml && kubectl rollout restart deployment/n8n -n kubeai-system` | Log into n8n, ensure "KubeAI Local Models" credential exists. |
| Queue mode | `.env` / `.env.local` (`N8N_EXECUTIONS_MODE=queue`, Redis URL) + worker deployment | Compose: `docker compose --profile automation up -d n8n n8n-worker`; K3s: `kubectl apply -f deploy/k3s/n8n-worker.yaml` | `redis-cli llen bull:jobs:wait`, workflow execution latency. |
| Observability | `deploy/k3s/n8n-service-monitor.yaml` (`N8N_METRICS=true`) | Apply manifest; Prometheus scrape config auto-updates | `curl -sf https://n8n.fluxibri.lan/n8n/metrics`. |

Automation Tips:
- Export workflows to `infra/n8n/workflows/*.json` and include them in PRs to keep IaC + automation logic aligned.
- Avoid manual UI credential edits; rely on ConfigMap overrides documented in `docs/how-to/n8n_Infrastructure_as_Code_Summary.md` and `docs/how-to/n8n_Setup.md`.

### 3. ComfyUI Image Generation

| Aspect | Configuration Source | Deployment Action | Validation |
|--------|----------------------|-------------------|------------|
| Deployment + ingress | `deploy/k3s/comfyui-keda-deployment.yaml` | `kubectl apply -f deploy/k3s/comfyui-keda-deployment.yaml` | `curl -vk https://comfyui.fluxibri.lan`, `scripts/test_comfyui_quick.sh`. |
| Autoscaling | `deploy/k3s/keda-comfyui-scaler.yaml`, `deploy/k3s/keda-comfyui-cpu-scaler.yaml` | Apply manifests; ensure KEDA CRDs installed | `kubectl get kedahttpscaledobjects -n kubeai-system`. |
| Models/custom nodes | PVC manifests + downloader jobs | `kubectl apply -f deploy/k3s/jobs/sdxl-models-downloader.yaml` and monitor job logs | `kubectl exec` into pod to list `/workspace/ComfyUI/models/checkpoints`. |

Automation Tips:
- Keep ROCm env vars (`HSA_OVERRIDE_GFX_VERSION`, `HIP_VISIBLE_DEVICES`) in manifests so GPU swaps only require Node label updates.
- Use the KEDA HTTP add-on (already wired) to keep ComfyUI scaled-to-zero until the first request.

## Local Automation Script

To operationalize this workflow without GitHub Actions, use `scripts/ops/service_config_apply.sh`:

```bash
# Rebuild artifacts, apply the manifests, and run smoke tests
scripts/ops/service_config_apply.sh --validate

# Skip the rebuild step if ./scripts/quickstart.sh already ran
scripts/ops/service_config_apply.sh --skip-build --validate
```

What the script does:

1. Runs `./scripts/quickstart.sh` (unless `--skip-build` is set) so container images and binaries stay in sync with repo changes.
2. Applies the critical manifests for n8n and ComfyUI (`deploy/k3s/n8n-config.yaml`, `deploy/k3s/n8n.yaml`, `deploy/k3s/comfyui-keda-deployment.yaml`, and both KEDA scaler files).
3. Optionally performs validation: `./fluxibri ask "ping"` for the KubeAI path and `./scripts/check-comfyui-availability.sh` for GPU readiness.

This keeps the automation entirely local while following the same Git-managed steps spelled out above. Extend the script (or wrap it in `make service-config`) if you need to add more manifests later.

## Validation Checklist (All Services)

- `./fluxibri ask "ping"` returns a valid response (KubeAI path).
- n8n workflow with OpenAI node completes using ConfigMap-injected credential.
- `curl -vk https://comfyui.fluxibri.lan` succeeds after idle scale-up.
- `kubectl get kedahttpscaledobjects -A` shows ComfyUI scaler in Ready state.
- Grafana dashboard (`Service Health Board`) displays metrics for all three services.

## Next Steps

1. Hook the helper script into `make` or the `./fluxibri` CLI (e.g., `./fluxibri service-config --validate`) for one-command rollouts.
2. Add automated exports for n8n workflows post-merge (`n8n export:workflow --all`).
3. Extend `./fluxibri up --non-interactive` with a `--validate` flag that chains the cross-service smoke tests above, giving operators a single entry point.
