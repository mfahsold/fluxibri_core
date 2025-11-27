---
title: "n8n Idempotent Deployment Guide"
summary: "Deploy and configure n8n using ConfigMaps for zero-downtime configuration updates"
updated: 2025-11-12
---

# n8n Idempotent Deployment Guide

This guide shows how to deploy n8n using an **idempotent pattern** where configuration is separated from the deployment, allowing you to update settings without redeploying pods.

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│ n8n Deployment (Stateless)                              │
│                                                          │
│  ┌──────────────┐        ┌──────────────┐              │
│  │ ConfigMap    │◄───────│ n8n Pod      │              │
│  │ n8n-config   │        │ (restart to  │              │
│  │              │        │  apply)      │              │
│  └──────────────┘        └──────┬───────┘              │
│                                  │                       │
│  ┌──────────────┐                │                       │
│  │ Secret       │◄───────────────┘                       │
│  │ n8n-secret   │                                        │
│  │              │                                        │
│  └──────────────┘                                        │
└─────────────────────────────────────────────────────────┘
```

**Key Principles**:
1. **Configuration** → ConfigMap (non-sensitive settings)
2. **Credentials** → Secret (passwords, API keys)
3. **Deployment** → References ConfigMap + Secret
4. **Updates** → Edit ConfigMap, then rollout restart

## Quick Start

### Deploy n8n (First Time)

```bash
cd deploy/k3s

# Deploy full stack (idempotent - safe to run multiple times)
./deploy_n8n.sh
```

This creates:
- ✅ ConfigMap `n8n-config` (all settings)
- ✅ Secret `n8n-secret` (credentials)
- ✅ PostgreSQL database
- ✅ n8n deployment
- ✅ Service + Ingress

### Update Configuration (Zero Downtime)

**Method 1: Edit ConfigMap directly**

```bash
# Edit configuration
kubectl edit configmap n8n-config -n kubeai-system

# Apply changes (rolling restart)
./deploy_n8n.sh --rollout
```

**Method 2: Edit YAML file**

```bash
# Edit deploy/k3s/n8n-config.yaml
vim deploy/k3s/n8n-config.yaml

# Apply changes
./deploy_n8n.sh --config    # Update ConfigMap only
./deploy_n8n.sh --rollout   # Restart pod to apply
```

**Method 3: One-line update**

```bash
# Change KubeAI model
kubectl patch configmap n8n-config -n kubeai-system \
  --type merge \
  -p '{"data":{"KUBEAI_DEFAULT_MODEL":"qwen2-5-coder-7b"}}'

# Apply
./deploy_n8n.sh --rollout
```

## Configuration Reference

### Available Settings (ConfigMap)

Edit `deploy/k3s/n8n-config.yaml`:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: n8n-config
  namespace: kubeai-system
data:
  # Hostname and Protocol
  N8N_HOST: "n8n.fluxibri.lan"
  N8N_PROTOCOL: "https"
  N8N_PORT: "5678"
  WEBHOOK_URL: "https://n8n.fluxibri.lan/"

  # Timezone
  GENERIC_TIMEZONE: "Europe/Berlin"

  # Database Configuration
  DB_TYPE: "postgresdb"
  DB_POSTGRESDB_HOST: "postgres-n8n"
  DB_POSTGRESDB_PORT: "5432"
  DB_POSTGRESDB_DATABASE: "n8n"

  # Authentication
  N8N_BASIC_AUTH_ACTIVE: "true"

  # Metrics and Monitoring
  N8N_METRICS: "true"

  # Execution Data Retention
  EXECUTIONS_DATA_PRUNE: "true"
  EXECUTIONS_DATA_MAX_AGE: "168"  # 7 days

  # Logging
  N8N_LOG_LEVEL: "info"           # debug, info, warn, error
  N8N_LOG_OUTPUT: "console"

  # Editor Configuration
  N8N_EDITOR_BASE_URL: "https://n8n.fluxibri.lan/"

  # Workflow Settings
  WORKFLOWS_DEFAULT_NAME: "Fluxibri Workflow"
  N8N_DEFAULT_LOCALE: "en"

  # KubeAI Integration
  KUBEAI_ENDPOINT: "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
  KUBEAI_DEFAULT_MODEL: "qwen2-5-7b"
```

### Credentials (Secret)

Edit `deploy/k3s/n8n-config.yaml` (Secret section):

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: n8n-secret
  namespace: kubeai-system
type: Opaque
stringData:
  N8N_ENCRYPTION_KEY: "8f7d9c3b2a1e5f6d8c7b9a3e5f7d9c2b1a4e6f8d"
  N8N_BASIC_AUTH_USER: "fluxibri"
  N8N_BASIC_AUTH_PASSWORD: "Ham2025c0deA1"
```

**⚠️ Security Note**: Keep secrets out of git! Use SealedSecrets or Vault in production.

## Common Operations

### Check Current Configuration

```bash
# Show all settings
./deploy_n8n.sh --show-config

# Get specific value
kubectl get configmap n8n-config -n kubeai-system -o jsonpath='{.data.KUBEAI_DEFAULT_MODEL}'
```

### Check Deployment Status

```bash
./deploy_n8n.sh --status
```

### Update KubeAI Endpoint

```bash
# Edit ConfigMap
kubectl edit configmap n8n-config -n kubeai-system

# Change KUBEAI_ENDPOINT or KUBEAI_DEFAULT_MODEL
# Save and exit

# Apply changes
./deploy_n8n.sh --rollout
```

### Change Log Level

```bash
# Set to debug
kubectl patch configmap n8n-config -n kubeai-system \
  --type merge \
  -p '{"data":{"N8N_LOG_LEVEL":"debug"}}'

./deploy_n8n.sh --rollout

# View logs
kubectl logs -n kubeai-system -l app=n8n -f
```

### Change Timezone

```bash
kubectl patch configmap n8n-config -n kubeai-system \
  --type merge \
  -p '{"data":{"GENERIC_TIMEZONE":"America/New_York"}}'

./deploy_n8n.sh --rollout
```

### Uninstall n8n

```bash
./deploy_n8n.sh --uninstall
```

## Deployment Script Reference

```bash
./deploy_n8n.sh [OPTIONS]

Options:
  (no args)       Deploy or update n8n (idempotent)
  --config        Update ConfigMap only (no pod restart)
  --rollout       Force rollout restart (apply config changes)
  --show-config   Show current configuration
  --status        Show deployment status
  --uninstall     Remove n8n completely
  --help          Show help
```

## Workflow: Changing Configuration

**Scenario**: You want to change the default KubeAI model from `qwen2-5-7b` to `qwen2-5-coder-7b`.

### Step 1: Edit ConfigMap

```bash
kubectl edit configmap n8n-config -n kubeai-system
```

Change:
```yaml
  KUBEAI_DEFAULT_MODEL: "qwen2-5-coder-7b"  # Changed from qwen2-5-7b
```

Save and exit (`:wq` in vim).

### Step 2: Apply Changes

```bash
./deploy_n8n.sh --rollout
```

This:
1. ✅ Performs a rolling restart of the n8n pod
2. ✅ New pod loads the updated ConfigMap
3. ✅ Old pod terminates gracefully
4. ✅ Zero downtime (service stays available)

### Step 3: Verify

```bash
# Check pod environment
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- env | grep KUBEAI_DEFAULT_MODEL

# Expected: KUBEAI_DEFAULT_MODEL=qwen2-5-coder-7b
```

## Troubleshooting

### ConfigMap changes not applied

**Symptom**: You edited the ConfigMap but n8n still uses old values.

**Solution**: Restart the pod to load new config:
```bash
./deploy_n8n.sh --rollout
```

**Why**: Kubernetes ConfigMaps are mounted at pod startup. Changes require pod restart.

### Pod won't start after config change

**Symptom**: Pod in `CrashLoopBackOff` after updating ConfigMap.

**Solution**: Check logs and revert bad config:
```bash
# Check logs
kubectl logs -n kubeai-system -l app=n8n --tail=50

# Revert to previous config
kubectl rollout undo deployment/n8n -n kubeai-system
```

### Can't access n8n after deployment

**Symptom**: `https://n8n.fluxibri.lan/` returns connection refused.

**Solution**: Check pod, service, and ingress:
```bash
./deploy_n8n.sh --status

# Check pod logs
kubectl logs -n kubeai-system -l app=n8n -f
```

## Advanced: GitOps Integration

For production, track ConfigMap in git and use ArgoCD/FluxCD:

```bash
# ArgoCD example
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: n8n
spec:
  source:
    repoURL: https://github.com/mfahsold/fluxibri_core
    path: deploy/k3s
    targetRevision: main
  destination:
    namespace: kubeai-system
  syncPolicy:
    automated:
      prune: true
      selfHeal: true
```

## Best Practices

1. **Always use ConfigMaps** for non-sensitive settings
2. **Always use Secrets** for passwords, API keys, tokens
3. **Version control** ConfigMap changes in git
4. **Test changes** in staging before production
5. **Use rollout restart** to apply config changes safely
6. **Monitor logs** after config changes
7. **Document** why you changed a setting (git commit message)

## See Also

- [n8n Setup Guide](./n8n_Setup.md)
- [n8n KubeAI Endpoint Configuration](./n8n_KubeAI_Endpoint_Configuration.md)
- [Kubernetes ConfigMaps](https://kubernetes.io/docs/concepts/configuration/configmap/)
- [Kubernetes Secrets](https://kubernetes.io/docs/concepts/configuration/secret/)
