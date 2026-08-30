---
title: "Configuration Management Guide"
summary: "How to manage environment variables and cluster-wide configuration in Fluxibri."
updated: 2026-08-30
---

## Overview

Fluxibri uses a hierarchical configuration system. While local development uses `.env` files and Docker Compose, the production cluster uses **Kustomize**, **ConfigMaps**, and **Secrets** anchored in a single source of truth.

## 🏁 Configuration Priority (Highest to Lowest)

### 1. In-Cluster (Production/K3s)

1. **Kubernetes Secrets** (Passwords, Keys)
2. **ConfigMaps** (Application behavior)
3. **Global Config**: `deploy/k3s/config-global.yaml` (Infrastructure settings)
4. **Base Manifests**: `deploy/k3s/base/` (Idempotent defaults)

### 2. Local Development (Mode B)

1. **Process environment variables** (e.g., `export LITELLM_MASTER_KEY=...`)
2. **`.env.local`** (Developer-specific overrides, gitignored)
3. **`.env`** (Repository defaults, tracked in git)
4. **Code defaults** (`viper.SetDefault()` in `pkg/config/config.go`)

---

## 🏗️ Managing Cluster Configuration

The single source of truth for the cluster is **`deploy/k3s/config-global.yaml`**.

### Scaling / Resource Tiers

To change the resource allocation for a tier (e.g., `gpu` or `medium`), update the values in `config-global.yaml`. Verify the selected context and rendered intent before the explicit mutating reconcile step:

```bash
kubectl config current-context
make -C deploy/k3s validate
make -C deploy/k3s diff
make -C deploy/k3s reconcile-config
make -C deploy/k3s health
```

`reconcile-config` is mutating: it runs `reconcile_cluster_baseline.sh --apply` and can update corresponding ConfigMaps and manifests across the cluster. Run it only after the preceding context, validation, and diff review.

### Updating LLM Models (Fleet of 4)

Models are defined in the **LiteLLM** configuration. To update a model name or routing logic:

1. Edit `deploy/k3s/llama-box/litellm.yaml`.
2. Apply the change: `kubectl apply -f deploy/k3s/llama-box/litellm.yaml`.

---

## 💻 Local Developer Workflow (Docker Compose)

### ✅ CORRECT: Using the Reload Script

For developers running the local stack (`Mode B`):

```bash
# 1. Edit configuration
vim .env.local

# 2. Reload services
./scripts/reload_config.sh
```

### ❌ WRONG: Common Mistakes

- **Don't** use `docker compose restart`. Changes to `.env` files are not detected by Docker Compose automatically; you must use `--force-recreate` (handled by `reload_config.sh`).
- **Don't** hardcode IPs in `.env`. Use service discovery names (e.g., `litellm:4000`).

---

## 🏷️ Standard Environment Variables

| Variable | Default (Local) | Notes |
| :--- | :--- | :--- |
| `LITELLM_URL` | `http://localhost:4000` | Local proxy entry point |
| `LLAMA_BOX_URL` | `http://localhost:8080` | Native llama-box endpoint |
| `REGISTRY_URL` | `localhost:5000` | Local build registry |
| `LOG_LEVEL` | `info` | Debugging depth |

---

## 🛡️ Troubleshooting

### Verify Cluster Config

```bash
# Check the live ConfigMap used by apps
kubectl get configmap cluster-config -o yaml

# Audit for drift (between Git and Live)
scripts/ops/cluster-audit.sh
```
