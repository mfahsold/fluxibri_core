---
title: "Canonical Deployment Guide"
summary: "The definitive guide to building, pushing, and deploying services in the Fluxibri cluster."
updated: 2026-01-20
---

# Canonical Deployment Guide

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

The script automatically finds the local cluster registry by querying the Kubernetes API for node IPs and attempting to connect to the registry on port `30500`.

- **Internal (Pods):** `registry.registry.svc.cluster.local:5000`
- **External (Builds):** `<any-node-ip>:30500`

### 2. Multi-Arch Build Pipeline

Fluxibri uses `docker buildx` with a custom `insecure-multiarch` builder.

- By default, images are built for both `linux/amd64` and `linux/arm64`.
- GPU-specific images (e.g., ROCm) are automatically restricted to their compatible architectures.

### 3. Service Discovery

The script looks for services in following canonical locations:

1. `images/<service>/` (for pure image definitions)
2. `deploy/k3s/apps/<service>/` (for application deployments)
3. `deploy/k3s/<service>/` (for infrastructure components)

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
| `ImagePullBackOff` | Check if the image exists: `curl http://<registry-ip>:30500/v2/_catalog` |
| Build slow | Ensure you are using the `insecure-multiarch` builder which uses native nodes for speed. |

---

## 📜 Next Steps

- See [Service Endpoints Reference](../../3_reference/Service_Endpoints.md) for a list of all cluster services.
- See [Environment Setup](../dev/Environment_Setup.md) to prepare your local machine for deployments.
