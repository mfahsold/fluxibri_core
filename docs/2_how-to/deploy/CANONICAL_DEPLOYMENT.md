---
title: "Canonical Deployment Guide"
summary: "The definitive guide to building, pushing, and deploying services in the Fluxibri cluster."
updated: 2026-01-23
---

## Canonical Deployment Guide

This document defines the **single canonical path** for deploying services to the Fluxibri cluster. It leverages multi-arch builds, dynamic registry detection, and Kubernetes-native configurations.

---

## 🚀 The Unified Entry Point

The `./scripts/deploy.sh` script is the primary tool for all deployment tasks. It automates the process of building images (multi-arch), pushing them to the local registry, and applying Kubernetes manifests.

### Basic Usage

```bash
# Build, push, and deploy a service
./scripts/deploy.sh <service-name>

# Build and push ONLY
./scripts/deploy.sh <service-name> --build

# Deploy ONLY (skip build/push)
./scripts/deploy.sh <service-name> --apply
```

### Examples

```bash
# Deploy the SearXNG search engine
./scripts/deploy.sh searxng

# Deploy llama.cpp with ROCm (AMD GPU) support
./scripts/deploy.sh llama-cpp rocm

# Deploy a custom customer app
./scripts/deploy.sh pxltshirt
```

---

## 🏗️ How it Works

### 1. Dynamic Registry Detection

The script automatically finds the local cluster registry by querying the Kubernetes API for node IPs and the registry NodePort.

- **Internal (Pods):** `registry.registry.svc.cluster.local:5000`
- **External (Builds):** `<any-node-ip>:<registry-nodeport>`

### 2. Multi-Arch Build Pipeline

Fluxibri uses `docker buildx` with a custom `insecure-multiarch` builder.

- By default, images are built for both `linux/amd64` and `linux/arm64`.
- GPU-specific images (e.g., ROCm) are automatically restricted to their compatible architectures.

### 3. Service Discovery

The script looks for services in following canonical locations:

1. `images/<service>/` (for pure image definitions)
2. `deploy/k3s/apps/<service>/` (for application deployments)
3. `deploy/k3s/<service>/` (for infrastructure components)

### 4. Montage-AI Clean Deploy (DEV)

Montage-AI is an external project, but it follows the same canonical flow.

**DO NOT** use `docker push` directly as it defaults to HTTPS and will fail against the local NodePort registry. Use the unified deploy script which leverages `buildx` and the `insecure-multiarch` builder (which is configured to handle the HTTP registry correctly).

```bash
# Full deploy for Montage-AI
./scripts/deploy.sh montage-ai
```

If you must build manually, ensure you use the custom builder:

```bash
# Example manual build+push using the cluster builder
docker buildx build --builder insecure-multiarch --push -t <registry-ip>:30500/montage-ai .
```

Overrides (optional):

- `REGISTRY_HOST` / `REGISTRY_PORT` — override registry endpoint
- `IMAGE_TAG` — override image tag for the deployment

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

#### Performance Tuning for Large Media Files

For large video/image assets (MXF, MP4, PNG, etc.), use `--no-compress` to skip compression since media files are already compressed:

```bash
# Large media files without compression (much faster)
./scripts/ops/fluxibri-sync.sh push ./videos montage-ai-input-nfs -n montage-ai --no-compress

# With bandwidth limit (useful for production systems)
./scripts/ops/fluxibri-sync.sh push ./large-dataset my-pvc --no-compress --bwlimit=50000
```

#### Resumable Transfers

The sync script now includes `--inplace` and `--partial` by default, enabling resumable transfers. If a transfer is interrupted, simply run the same command again to continue from where it left off.

```bash
# Initial transfer (interrupted)
./scripts/ops/fluxibri-sync.sh push ./data my-pvc -n montage-ai

# Resume the same transfer (continues from last checkpoint)
./scripts/ops/fluxibri-sync.sh push ./data my-pvc -n montage-ai
```

**Benefits:**

- ✅ **Resumability**: Supports partial transfers and delta-syncs with `--inplace` and `--partial`.
- ✅ **Agnostic**: Works with any PVC from any storage class (NFS, local-path, Longhorn).
- ✅ **Performant**: Compression auto-disabled for media files; bandwidth limiting available.
- ✅ **Robust**: Isolated bridge pod ensures no impact on running app services.
- ✅ **Fixed kubectl exec**: Properly handles rsync flags without kubectl parsing errors.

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
| `error: unknown flag: --partial` | Update to latest `fluxibri-sync.sh` which includes kubectl exec fix. |
| Slow media transfer | Use `--no-compress` for video/image files (already compressed). |
| Transfer interrupted | Rsync will resume automatically - just run the same command again. |

### Large Media Transfer Best Practices

When syncing large media datasets (video, images, audio):

1. **Disable compression**: Media files are already compressed, so `-z` wastes CPU and slows down transfer
   ```bash
   ./scripts/ops/fluxibri-sync.sh push ./media my-pvc --no-compress
   ```

2. **Use bandwidth limiting**: Prevent network saturation on production systems
   ```bash
   ./scripts/ops/fluxibri-sync.sh push ./media my-pvc --bwlimit=50000
   ```

3. **Keep bridge pod for multiple syncs**: Reuse the same bridge pod for efficiency
   ```bash
   ./scripts/ops/fluxibri-sync.sh push ./data1 my-pvc --keep
   ./scripts/ops/fluxibri-sync.sh push ./data2 my-pvc --keep
   # Delete manually when done: kubectl delete pod bridge-my-pvc
   ```

4. **Monitor transfer progress**: The script shows progress with `-P` flag by default

5. **For very large datasets (>100GB)**: Consider using direct node access via SSH + rsync to NFS mount point for maximum speed (bypasses API server)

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
