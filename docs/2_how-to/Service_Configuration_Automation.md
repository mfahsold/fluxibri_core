---
title: "Service Configuration Automation Blueprint"
summary: "Git-driven workflow for Open WebUI, n8n, ComfyUI, and KubeAI model manifests on K3s."
updated: 2025-11-18
---

## Purpose

This blueprint describes how to automate the configuration of Fluxibri's primary user-facing services—Open WebUI, n8n, and ComfyUI—using the same Git-managed workflow. KubeAI remains the backend foundation (API server + workers), but day-to-day operator actions now focus on these three clustered apps. The process builds on the existing quickstart tooling, declarative manifests, and service-specific guides so every change (from environment variables to PVC tuning) is reproducible on laptops and the production K3s cluster.

## Building Blocks

| Layer                | Tooling                                                                     | Notes                                                                                                                    |
| -------------------- | --------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| Environment defaults | `.env`, `.env.local`, `pkg/config` (Viper)                                  | `.env` stores shared defaults, `.env.local` holds developer-specific overrides; `config.LoadAll()` enforces precedence.  |
| Artifact build       | `./scripts/quickstart.sh`                                                   | Rebuilds CLI, workers, and container images; detects env/manifest changes and pins tags to `git rev-parse --short HEAD`. |
| Stack launcher       | `./fluxibri up --non-interactive`                                           | Starts/validates Compose or K3s workflows; preferred over ad-hoc `docker compose` commands.                              |
| Kubernetes deploy    | `kubectl apply -f deploy/k3s/*.yaml`                                        | Service manifests, ConfigMaps, Secrets, jobs, and scaled objects all live under version control.                         |
| Validation           | `./fluxibri ask`, `scripts/test_comfyui_quick.sh`, n8n workflow smoke tests | Run after every config change; record results in PR notes per `AGENTS.md`.                                               |

## Automation Flow

1. **Edit configuration in Git** (env files, manifests, workflow exports).
2. **Run `./scripts/quickstart.sh`** to rebuild images and regenerate configs (only when container bits changed—skip for pure config edits).
3. **Apply manifests** to the target environment (Compose profile for local tests, K3s for production) using the commands below or the helper script described later.
4. **Execute validation checklist** (service-specific commands) before merging.
5. **Commit + open PR**, referencing `AGENTS.md`, and let CI or reviewers re-run the same scripted steps.

## IaC Guardrails

- **Lint everything with one command**: `make kustomize-lint` now builds the dev/prod overlays and runs `kubeconform` (when available). The target automatically installs pinned `kustomize`/`kubeconform` binaries via `scripts/install/install_kustomize_tools.sh`, so contributors do not need to manage those tools manually. The same command runs inside the pre-commit hook and minimal CI workflow, keeping drift from landing.
- **Pre-commit badge of honor**: The repo-level `.pre-commit-config.yaml` includes a `kustomize-lint` entry so every commit path exercises the overlays before code review. Use `SKIP=kustomize-lint pre-commit run --all-files` only when working fully offline, then re-run without `SKIP` before pushing.
- **CI equivalence**: GitHub Actions inherits the same hook by running `python -m pre_commit run --all-files`, guaranteeing that PRs see identical results to local runs.

## Service-Specific Automation

### 1. Open WebUI (Primary UI)

| Aspect                      | Configuration Source                                                                                                         | Deployment Action                                                                | Validation                                                        |
| --------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| Deployment + ingress        | `deploy/k3s/bases/openwebui/open-webui-deployment.yaml`, `deploy/k3s/open-webui-nginx-ingress.yaml` (if dual ingress needed) | `kubectl apply -k deploy/k3s/overlays/<env>` (script handles this automatically) | `curl -vk https://openwebui.fluxibri.lan` or visit the UI.        |
| Defaults (models, API base) | `.env` → `OPENAI_API_BASE_URL`, `DEFAULT_MODELS`, TLS secret references                                                      | Update `.env`/`.env.local` + re-run `scripts/ops/service_config_apply.sh`        | Confirm UI shows desired model list and points at KubeAI gateway. |
| Storage                     | PVC inside `open-webui-deployment.yaml` (`open-webui-data`)                                                                  | `kubectl get pvc open-webui-data -n kubeai-system`                               | Expect status `Bound`; resize via manifest if needed.             |

Automation Tips:
- Treat TLS secrets (`fluxibri-wildcard-tls`) as shared infrastructure; script assumes they already exist.
- When toggling features (OpenAI/Ollama bridges), change env vars inside the manifest and let the script roll them out.

### 2. n8n Automation Layer

| Aspect                  | Configuration Source                                                               | Deployment Action                                                                                                       | Validation                                                    |
| ----------------------- | ---------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| Credentials / endpoints | `deploy/k3s/bases/n8n/n8n-config.yaml` (ConfigMap + Secrets)                       | `kubectl apply -k deploy/k3s/overlays/<env>` (rollout restarts handled automatically)                                   | Log into n8n, ensure "KubeAI Local Models" credential exists. |
| Queue mode              | `.env` / `.env.local` (`N8N_EXECUTIONS_MODE=queue`, Redis URL) + worker deployment | Compose: `docker compose --profile automation up -d n8n n8n-worker`; K3s: `kubectl apply -f deploy/k3s/n8n-worker.yaml` | `redis-cli llen bull:jobs:wait`, workflow execution latency.  |
| Observability           | `deploy/k3s/n8n-service-monitor.yaml` (`N8N_METRICS=true`)                         | Apply manifest; Prometheus scrape config auto-updates                                                                   | `curl -sf https://n8n.fluxibri.lan/n8n/metrics`.              |

Automation Tips:
- Export workflows to `infra/n8n/workflows/*.json` and include them in PRs to keep IaC + automation logic aligned.
- Avoid manual UI credential edits; rely on ConfigMap overrides documented in `docs/2_how-to/n8n_Infrastructure_as_Code_Summary.md` and `docs/2_how-to/n8n_Setup.md`.

### 3. ComfyUI Image Generation
- **Foundational KubeAI services**: Remain managed via their own manifests, but the helper script only assumes they are healthy (`./fluxibri ask "ping"`). Use the same Git workflow for API/worker changes when needed.

| Aspect               | Configuration Source                                                                                         | Deployment Action                                                                   | Validation                                                                |
| -------------------- | ------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| Deployment + ingress | `deploy/k3s/bases/comfyui/comfyui-keda-deployment.yaml`                                                      | `kubectl apply -k deploy/k3s/overlays/<env>`                                        | `curl -vk https://comfyui.fluxibri.lan`, `scripts/test_comfyui_quick.sh`. |
| Autoscaling          | `deploy/k3s/bases/comfyui/keda-comfyui-scaler.yaml`, `deploy/k3s/bases/comfyui/keda-comfyui-cpu-scaler.yaml` | Included via overlays (ensure KEDA CRDs installed)                                  | `kubectl get kedahttpscaledobjects -n kubeai-system`.                     |
| Models/custom nodes  | PVC manifests + downloader jobs                                                                              | `kubectl apply -f deploy/k3s/jobs/sdxl-models-downloader.yaml` and monitor job logs | `kubectl exec` into pod to list `/workspace/ComfyUI/models/checkpoints`.  |

Automation Tips:
- Keep ROCm env vars (`HSA_OVERRIDE_GFX_VERSION`, `HIP_VISIBLE_DEVICES`) in manifests so GPU swaps only require Node label updates.
- Use the KEDA HTTP add-on (already wired) to keep ComfyUI scaled-to-zero until the first request.

## Local Automation Script

To operationalize this workflow without GitHub Actions, use `scripts/ops/service_config_apply.sh`:

```bash
# Apply the prod overlay (Open WebUI, n8n, ComfyUI, KubeAI core/models, monitoring)
scripts/ops/service_config_apply.sh --overlay prod

# Apply dev overlay + validations (fluxibri ask + ComfyUI check)
scripts/ops/service_config_apply.sh --overlay dev --validate
```

What the script does:

1. Calls `kubectl apply -k deploy/k3s/overlays/<env>` so every change flows through Kustomize.
2. Applies Open WebUI, n8n, ComfyUI, KubeAI core + model packs, and monitoring resources in one shot.
3. Optionally performs validation: `./fluxibri ask "ping"` for the KubeAI API path and `./scripts/check-comfyui-availability.sh` for GPU readiness.

Need a full rebuild? Run `./scripts/quickstart.sh` manually beforehand, then rerun the automation script to redeploy the overlay.

By default the script refuses to run with a dirty working tree (matching `./scripts/quickstart.sh` expectations). Pass `--allow-dirty` only when you intentionally need to build images from uncommitted changes. Extend the script (or wrap it in `make service-config`) if you need to add more manifests later.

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
