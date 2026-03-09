---
title: "Canonical Deployment Guide"
summary: "The definitive guide to building, pushing, and deploying services in the Fluxibri cluster."
updated: 2026-01-23
---

## Canonical Deployment Guide

This document defines the **single canonical path** for deploying services to the Fluxibri cluster. It leverages multi-arch builds, dynamic registry detection, and Kubernetes-native configurations.

---

## 🚀 The Unified Entry Point

The `fluxibri` CLI is the primary tool for all deployment tasks. It automates the process of building images (multi-arch), pushing them to the local registry, and applying Kubernetes manifests.

### Basic Usage

```bash
# Build, push, and deploy a service
fluxibri deployment deploy <service-name>

# Build and push ONLY
fluxibri deployment deploy <service-name> --build

# Deploy ONLY (skip build/push)
fluxibri deployment deploy <service-name> --apply

# Remove a service
fluxibri deployment undeploy <service-name>
```

### Cluster Baseline First

Before broader K3s deploy or bootstrap operations, reconcile the cluster baseline through the canonical operator path:

```bash
make -C deploy/k3s reconcile-config
```

This path is intentionally idempotent and now acts as the baseline guardrail for:

- node label drift correction from `deploy/k3s/config-global.yaml`
- KEDA control-plane reconciliation
- workstation exclusion checks for stateless central services
- preflight validation before broader rollout steps

If this command stops early, fix the reported baseline issue first instead of continuing with partial manual repairs.

### Examples

```bash
# Deploy the SearXNG search engine
fluxibri deployment deploy searxng

# Deploy llama.cpp with a specific variant
fluxibri deployment deploy llama-cpp --variant rocm

# Deploy a custom customer app
fluxibri deployment deploy pxltshirt
```

---

## 🏗️ How it Works

### 1. Dynamic Registry Detection

The CLI automatically finds the local cluster registry by querying the Kubernetes API for node IPs and checking the configured registry NodePort.

- **Internal (Pods):** `registry.url` from `deploy/k3s/config-global.yaml`
- **External (Builds):** `<any-node-ip>:<registry-nodeport>`

### 1a. Preflight Gates

`deploy/k3s/pre-flight-check.sh` is the canonical preflight entrypoint for cluster-side operations.

It now fails fast on:

- unresolved placeholders in `deploy/k3s/config-global.yaml`
- node label drift versus config
- missing KEDA control-plane deployments when the `keda` namespace exists

This is deliberate: a blocked preflight means the cluster baseline is not reproducible enough yet.

### 2. Multi-Arch Build Pipeline

Fluxibri uses `docker buildx` with a custom `insecure-multiarch` builder.

- By default, images are built for both `linux/amd64` and `linux/arm64`.
- GPU-specific images (e.g., ROCm) are automatically restricted to their compatible architectures.

### 3. Service Discovery

The script looks for services in following canonical locations:

1. `images/<service>/` (for pure image definitions)
2. `deploy/k3s/apps/<service>/` (for application deployments)
3. `deploy/k3s/<service>/` (for infrastructure components)

### 4. Montage-AI Clean Deploy (Contract-Based)

Montage-AI is an external project, but it follows the same canonical flow.

**DO NOT** treat Montage-AI as a manual `kubectl apply` project.

Fluxibri owns the cluster manifests and deploy mechanics.
The Montage-AI team owns the external application source, image build correctness, runtime knobs, and release tags.

See:

- [Montage AI Deployment Contract](./Montage_AI_Deployment_Contract.md)

**DO NOT** use `docker push` directly as it defaults to HTTPS and will fail against the local NodePort registry. Use the unified `fluxibri deployment deploy` command which leverages `buildx`, an automated builder configuration, an external push registry, and a cluster-internal image reference for manifest application.

```bash
# Full deploy for Montage-AI from an external source tree
fluxibri deployment deploy montage-ai \
  --source /path/to/montage-ai \
  --tag git-<sha>
```

```bash
# Apply an already built immutable tag without rebuilding
fluxibri deployment deploy montage-ai \
  --apply \
  --tag git-<sha>
```

If you must build manually, ensure you use the custom builder:

```bash
# Example manual build+push using the cluster builder
docker buildx build --builder insecure-multiarch --push -t "${REGISTRY_HOST}:${REGISTRY_PORT}/montage-ai" .
```

Overrides (optional):

- `--source` — source directory of the external project
- `--tag` / `IMAGE_TAG` — immutable image tag for the deployment
- `--registry` — override the external push registry endpoint
- `--cluster-registry` — override the cluster-internal manifest registry prefix

### 5. Data Ingest (Large Media & Datasets)

For large files (e.g. >1GB) or massive datasets (e.g. Montage-AI 22GB), do **NOT** use `kubectl cp`. Instead, use the canonical `fluxibri-sync` utility which provides a robust and performant rsync-over-kubectl transfer.

#### Pattern: Agnostic Transfer Bridge

The utility launches a temporary OCI container (`alpine:latest`) mounting your target PVC. This "bridge" provides `rsync` functionality without modifying your application pods.

```bash
# Push local data to a PVC (e.g. Montage-AI input)
./scripts/ops/fluxibri-sync.sh push ./local/data montage-ai-input-nfs -n montage-ai --dest-path /input

# Pull remote data from a PVC (e.g. for local backup)
./scripts/ops/fluxibri-sync.sh pull ./backups/data montage-ai-output-nfs -n montage-ai
```

**Benefits:**

- ✅ **Resumability**: Supports partial transfers and delta-syncs (inherent `rsync` behavior).
- ✅ **Agnostic**: Works with any PVC from any storage class (NFS, local-path, Longhorn).
- ✅ **Optimized**: Compression is disabled by default for media; use `--compress` for text/code.
- ✅ **Robust**: Isolated bridge pod ensures no impact on running app services.

> **Performance Note (KISS vs SOTA):**
>
> - **Medium Datasets (1MB - 20GB):** `fluxibri-sync.sh` is the canonical, easy-to-use path.
> - **Large/Extreme Datasets (>50GB):** Since the transfer streams through the Kubernetes API server, speed is limited by the control-plane's throughput. For maximum speed, consider a direct node-side sync (e.g., mounting the NFS share directly on your workstation or using an SSH-based rsync to the storage node if configured).

---

## ✅ What Developers Must Implement & Configure

This section is the **developer checklist** for making a service deployable with the canonical flow.

### A) Service Packaging (required)

Choose at least one of these canonical locations:

- `images/<service>/` (for pure image definitions)
- `deploy/k3s/apps/<service>/` (for application deployments)
- `deploy/k3s/<service>/` (for infrastructure components)

### B) Accessing the Service (Issue 3329)

To ensure a consistent developer experience, use the canonical discovery script to find your service's URL:

```bash
# General syntax
./scripts/ops/get-service-url.sh <service-name> [namespace]

# Example: Get URL for Montage-AI
./scripts/ops/get-service-url.sh montage-ai-web montage-ai
```

The script will detect:

1. **Ingress**: If a hostname is defined (e.g., `montage-ai.local`).
2. **NodePort**: If no ingress exists, it falls back to the NodePort on the control plane IP.
3. **LoadBalancer**: If an external IP is assigned.

---

## 🌐 One Canonical Access Method

If your service has an Ingress but you cannot reach the hostname, follow these steps:

1. **Local DNS**: Add the IP to your `/etc/hosts`:

   ```text
   <CONTROL_PLANE_IP>  montage-ai.local  searxng.fluxibri.lan
   ```

2. **Wildcard (SST)**: The cluster's `dnsmasq` serves `*.fluxibri.lan` pointing to the control plane. Point your system DNS to `<CONTROL_PLANE_IP>:30053` or use a local forwarder.

---

## 🏷️ Labels & Resource Tiers

- **Image-only:** `images/<service>/` with `Dockerfile` (or `Dockerfile.<variant>`)
- **App deployment:** `deploy/k3s/apps/<service>/kustomization.yaml`
- **Infra component:** `deploy/k3s/<service>/kustomization.yaml`

### B) Kubernetes Manifests (required for k8s deploys)

- Provide a `kustomization.yaml` entrypoint.
- Ensure `app.kubernetes.io/name` and `fluxibri.ai/tier` labels are set.
- Define `resources.requests` and `resources.limits` (use tiers in `deploy/k3s/config-global.yaml`).

### C) Configuration Management (required)

- **Use ConfigMaps/Secrets** for runtime configuration (no hardcoded values).
- Provide a `configmap.yaml` (or env/values) and wire it into the Deployment.
- For Go services, load configuration via `config.LoadAll()` and Viper (no `os.Getenv()`).

### D) Hardware & Resource Requirements (required)

- **CPU/RAM**: declare `requests`/`limits` based on the tier templates in `deploy/k3s/config-global.yaml`.
- **GPU**: request GPU resources only via device‑plugin resource keys (e.g., `nvidia.com/gpu`), plus node selectors/tolerations.
- **Disk**: define PVC size/storageClass; avoid `local-path` for replicas > 1 (use RWX storage where needed).
- **Network**: expose via Service + Ingress; no hardcoded IPs/ports; use service DNS internally.
- **Health**: provide readiness/liveness probes and resource‑aware limits.

### E) Inference Integration (when applicable)

- Use the llama-box API via Service DNS or dynamic discovery (see [LLM API Usage](../dev/LLM_API_USAGE.md)).
- RPC distributed inference is optional and should be enabled via Kustomize overlays, not ad‑hoc changes.

### F) Configuration & Secrets (required)

- **No hardcoded IPs/ports/credentials.** Use config or service DNS.
- If secrets are needed, add examples under `deploy/k3s/secrets/dev/` (gitignored) and document required keys.

### G) Build & Deploy Hooks (optional, but recommended)

- `build.sh` for custom build steps.
- `smoke.sh` for post-deploy validation.

---

## ✅ SOTA Stable Deployment Policy (Recommended)

Use this as the **default standard** when you need to guarantee “latest stable” across services.

### 1) Define “Stable” and the Source of Truth

- Each service must have a **single release channel** (for example: `stable`, `prod`, `dev`).
- “Stable” must map to a **specific immutable image digest** (not a floating tag).

### 2) GitOps as the Control Plane

- Desired state lives in Git (Kustomize/Helm).
- Cluster state must match Git (drift detection required).

### 3) Pin by Digest (No Mutable Tags in Prod)

- Use image digests in manifests for production.
- Allow `latest`/`main` only in dev environments.

### 4) Automated Updates + Promotion

- Use a bot to propose digest updates (Renovate or GitOps image automation).
- Promote changes through **dev → staging → prod** with approvals.

### 5) Policy Enforcement (Admission)

- Enforce digest-only images in prod namespaces (policy engine).
- Require labels, resource limits, and probes.

### 6) Supply Chain Integrity

- Sign images and verify signatures at admission time.
- Generate SBOMs and scan for critical CVEs before promotion.

### 7) Rollback + SLO Guards

- Use canary or blue/green rollouts for risky updates.
- Auto-rollback on SLO regression.

---

## 🛡️ Deployment Best Practices

- **Never hardcode IPs**: Always use service names or dynamic detection.
- **Use Kustomize**: Prefer `kustomization.yaml` over raw deployment files for modular configuration.
- **Labeling**: Ensure all resources have the `app.kubernetes.io/name` and `fluxibri.ai/tier` labels.
- **Resource Limits**: Always define `requests` and `limits` using the tiered templates in `deploy/k3s/config-global.yaml`.

---

## 🔍 Troubleshooting

| Symptom | Check |
| :--- | :--- |
| `Could not detect registry` | Ensure `kubectl get nodes` works and the registry is running. |
| `ImagePullBackOff` | Check if the image exists via NodePort discovery (see below). |
| Build slow | Ensure you are using the `insecure-multiarch` builder which uses native nodes for speed. |

### Registry check (dynamic)

```bash
REGISTRY_NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
REGISTRY_NODE_PORT=$(kubectl get svc -n registry registry -o jsonpath='{.spec.ports[0].nodePort}')
curl -s "http://${REGISTRY_NODE_IP}:${REGISTRY_NODE_PORT}/v2/_catalog" | jq
```

---

## 📜 Next Steps

- See [Service Endpoints Reference](../../3_reference/Service_Endpoints.md) for a list of all cluster services.
- See [Environment Setup](../dev/Environment_Setup.md) to prepare your local machine for deployments.
