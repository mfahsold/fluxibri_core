---
title: "IaC Roadmap for Fluxibri Core Services"
summary: "Strategic plan to treat KubeAI, Open WebUI, n8n, and ComfyUI as fully declarative infrastructure with room for future services."
updated: 2025-11-18
---

## Why this exists

Fluxibri now anchors its user experience around four pillars:

1. **KubeAI** – inference/control plane (API, orchestrator, workers, model registries).
2. **Open WebUI** – user interface for prompt workflows.
3. **n8n** – automation engine bridging external systems with Fluxibri models.
4. **ComfyUI** – GPU image generation surface.

All four already have manifests, but they live in different subtrees, depend on manual steps, and lack a unified change-management flow. This roadmap defines the infrastructure-as-code baseline for today and lays out the path to onboard more services without recreating tooling.

## Current inventory snapshot

| Area | Repository location | Notes |
|------|---------------------|-------|
| KubeAI core services | `deploy/k3s/kubeai-*.yaml`, `deploy/k3s/orchestrator.yaml`, `deploy/k3s/worker-*.yaml` | Split by component; some files duplicated between CPU and GPU variants. |
| Open WebUI | `deploy/k3s/bases/openwebui/*`, `deploy/k3s/overlays/*` | Deployment, ingress, pipelines PVC, and DB seed/job are now bundled via the base; legacy standalone JSON is deprecated. |
| n8n | `deploy/k3s/n8n.yaml`, `deploy/k3s/n8n-config.yaml`, `deploy/k3s/n8n-worker.yaml` | Includes Postgres + ConfigMaps, but workflow exports live in `infra/n8n/`. |
| ComfyUI | `deploy/k3s/comfyui-keda-deployment.yaml`, `deploy/k3s/keda-comfyui-*.yaml`, `deploy/k3s/jobs/` | KEDA HTTP scaler, PVC jobs, ROCm env baked in manifests. |
| Service helper script | `scripts/ops/service_config_apply.sh` | Convenience wrapper; **not** the long-term IaC interface. |
| Observability + ingress | `deploy/k3s/ingress-*.yaml`, `deploy/k3s/monitoring/`, Grafana dashboards | Managed but not linked to service releases. |

## Gaps blocking true IaC

1. **Packaging** – No single overlay bundles the four services; operators juggle multiple `kubectl apply` sequences. We need deterministic bundles per environment (dev, staging, prod).
2. **Configuration sources of truth** – `.env`/`.env.local` drive Compose + CLI while Kubernetes relies on inline env vars and Secrets. Values drift because there is no generated ConfigMap/Secret pipeline.
3. **Model deployments** – Files such as `kubeai-ollama-models.yaml` and `kubeai-models-optimized.yaml` are applied manually. Versioned model packs should align with service releases and become part of the same bundle.
4. **Validation hooks** – Tests exist (`./scripts/test_comfyui_quick.sh`, `./fluxibri ask`), but they are not codified as pre-flight gates per service change.
5. **GitOps integration** – No controller (Argo CD/Flux) is consuming the repo, so IaC still relies on humans running scripts. We need to design for GitOps even if rollout happens manually at first.

## Target architecture

```
repo /
 ├── deploy/
 │   └── k3s/
 │       ├── bases/
 │       │   ├── kubeai/
 │       │   ├── openwebui/
 │       │   ├── n8n/
 │       │   └── comfyui/
 │       └── overlays/
 │           ├── dev/
 │           ├── staging/
 │           └── prod/
 ├── infra/
 │   └── workflows/ (n8n exports, ComfyUI presets)
 ├── environments/
 │   └── <env>/values.yaml (central config)
 └── pipelines/
     └── validate_<service>.sh (or Make targets)
```

Key traits:

- **Kustomize overlays (or Helm)** own the bundling logic; `kustomization.yaml` for each service references shared patches (node selectors, secrets, TLS).
- **Config pipeline** converts `.env` + `environments/<env>/values.yaml` into Kubernetes Secrets/ConfigMaps via `ytt` or `kustomize configMapGenerator`. Developers edit YAML, not shell scripts.
- **Model packs** live in `deploy/k3s/bases/models/` with clear semver tags and are referenced from the overlays. Upgrading a model is a PR that bumps the pack version.
- **Validation harness** codifies smoke tests per service (e.g., `make validate-openwebui`) so CI and humans share the same entrypoints.
- **GitOps-ready**: once overlays are stable, Argo CD/Flux controllers can sync `deploy/k3s/overlays/prod`. Until then, `kubectl apply -k deploy/k3s/overlays/prod` replaces ad-hoc scripts.

## Roadmap (phased)

### Phase 1 – Consolidate manifests (Week 1)
- [ ] Create `deploy/k3s/bases/{kubeai,openwebui,n8n,comfyui}` directories with `kustomization.yaml` referencing existing YAML.
- [ ] Introduce `deploy/k3s/overlays/{dev,prod}` to pull in the four services + model packs.
- [ ] Move helper script out of the critical path; document new `kubectl apply -k` commands.

### Phase 2 – Config + secret normalization (Week 2)
- [ ] Define `environments/dev/values.yaml` and `environments/prod/values.yaml` for shared settings (API endpoints, Redis URLs, TLS cert names).
- [ ] Generate ConfigMaps/Secrets via `kustomize configMapGenerator` or `ytt`; remove inline env duplication in manifests.
- [ ] Add lint (`kubeval`/`kubeconform`) and schema checks to CI for the generated YAML.

### Phase 3 – Model-pack orchestration (Week 3)
- [ ] Package Ollama/KubeAI model lists under `deploy/k3s/bases/models/` with version tags.
- [ ] Reference model packs from overlays so rollout = Git change.
- [ ] Add automated sanity test (`kubectl get configmap kubeai-models -o yaml | jq`) in CI.

### Phase 4 – Validation harness + GitOps (Weeks 4-5)
- [ ] Create dedicated `make validate-openwebui`, `make validate-n8n`, `make validate-comfyui` targets invoking existing smoke tests.
- [ ] Add `kustomize build` + validation to CI pipelines.
- [ ] Stand up Argo CD (or Flux) pointing at `deploy/k3s/overlays/prod`; document bootstrap steps.

## Immediate actions

1. **Decide on packaging tool** (baseline recommendation: `kustomize`, Helm optional for future templating). Document decision in `docs/architecture/IaC_Service_Roadmap.md` (this file).
2. **Create base/overlay directories** and move existing YAML in follow-up PR.
3. **Draft environment value files** and prove the generation path for one service (e.g., n8n credentials config).
4. **Plan CI additions** (lint + `kustomize build` smoke test) so IaC drift is caught before merge.

## How this scales to more services

When a new service (e.g., Open WebUI Pipelines UI, analytics dashboards, or another backend) arrives:

1. Add a base under `deploy/k3s/bases/<service>` with its manifests.
2. Reference shared patches (node selectors, TLS secrets) using `patchesStrategicMerge`.
3. Update overlays to include the new base, plus any model pack or secret dependencies.
4. Extend validation harness with a lightweight smoke test.
5. Document service-specific guardrails in `docs/architecture/Service_Coordination_Playbook.md` and link back here.

This keeps everything declarative while letting us scale horizontally without reinventing processes for each service.
