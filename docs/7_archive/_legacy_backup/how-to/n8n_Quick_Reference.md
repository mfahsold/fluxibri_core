---
title: "n8n Quick Reference"
summary: "Common n8n operations and commands for Fluxibri"
updated: 2025-11-13
---

# n8n Quick Reference

## Access

| Resource | URL | Credentials |
|----------|-----|-------------|
| **Web UI** | `https://n8n.fluxibri.lan/` | User: `fluxibri` |
| **Webhook Base** | `https://n8n.fluxibri.lan/webhook/` | (configured in workflows) |
| **KubeAI Endpoint** | `http://kubeai.kubeai-system.svc.cluster.local/openai/v1` | (internal, from n8n pod) |

## Deployment Commands

```bash
cd deploy/k3s

# Deploy or update
./deploy_n8n.sh

# Check status
./deploy_n8n.sh --status

# Update config only
./deploy_n8n.sh --config

# Apply config changes
./deploy_n8n.sh --rollout

# Show current config
./deploy_n8n.sh --show-config

# Uninstall
./deploy_n8n.sh --uninstall
```

## Configuration

### Edit ConfigMap

```bash
# Edit in cluster
kubectl edit configmap n8n-config -n kubeai-system

# Or edit file
vim deploy/k3s/n8n-config.yaml
./deploy_n8n.sh --config
./deploy_n8n.sh --rollout
```

### Common Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `KUBEAI_ENDPOINT` | `http://kubeai.kubeai-system.svc.cluster.local/openai/v1` | KubeAI API endpoint |
| `KUBEAI_DEFAULT_MODEL` | `qwen2-5-7b` | Default LLM model |
| `KUBEAI_AXERA_MODEL` | `qwen3-axera-1-7b` | Axera NPU model exposed to workflows |
| `N8N_LOG_LEVEL` | `info` | Log level (debug, info, warn, error) |
| `EXECUTIONS_DATA_MAX_AGE` | `168` | Execution history retention (hours) |
| `GENERIC_TIMEZONE` | `Europe/Berlin` | Timezone for schedules |

### One-Line Updates

```bash
# Change default model
kubectl patch configmap n8n-config -n kubeai-system \
  --type merge -p '{"data":{"KUBEAI_DEFAULT_MODEL":"qwen2-5-coder-7b"}}'
./deploy_n8n.sh --rollout

# Enable debug logging
kubectl patch configmap n8n-config -n kubeai-system \
  --type merge -p '{"data":{"N8N_LOG_LEVEL":"debug"}}'
./deploy_n8n.sh --rollout

# Change timezone
kubectl patch configmap n8n-config -n kubeai-system \
  --type merge -p '{"data":{"GENERIC_TIMEZONE":"America/New_York"}}'
./deploy_n8n.sh --rollout
```

## Troubleshooting

### Check Pod Status

```bash
kubectl get pods -n kubeai-system -l app=n8n
```

### View Logs

```bash
# Recent logs
kubectl logs -n kubeai-system -l app=n8n --tail=50

# Follow logs
kubectl logs -n kubeai-system -l app=n8n -f

# Specific pod
kubectl logs -n kubeai-system n8n-79bbd6f88c-zw6pj -f
```

### Test KubeAI Endpoint

```bash
# From n8n pod
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- wget -q -O- http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
```

### Restart Pod

```bash
# Graceful restart (rolling)
kubectl rollout restart deployment/n8n -n kubeai-system
kubectl rollout status deployment/n8n -n kubeai-system

# Force delete pod (recreates immediately)
kubectl delete pod -n kubeai-system -l app=n8n
```

### Check Database Connection

```bash
# PostgreSQL pod
kubectl get pods -n kubeai-system -l app=postgres-n8n

# Test connection from n8n pod
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- sh -c 'apk add postgresql-client && psql -h postgres-n8n -U n8n -d n8n -c "SELECT version();"'
```

### Backup Workflows

```bash
# Export all workflows
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- n8n export:workflow --all --output=/tmp/workflows.json

# Copy to local
kubectl cp kubeai-system/$(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}'):/tmp/workflows.json \
  ./n8n-workflows-backup-$(date +%Y%m%d).json
```

### Reset Admin Password

```bash
# Update secret
kubectl patch secret n8n-secret -n kubeai-system \
  --type merge \
  -p '{"stringData":{"N8N_BASIC_AUTH_PASSWORD":"NewPassword123"}}'

# Restart pod
kubectl rollout restart deployment/n8n -n kubeai-system
```

## KubeAI Integration

### Available Models

```bash
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- wget -q -O- http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models | \
  python3 -m json.tool
```

### Test Chat Completion

```bash
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- sh -c "cat > /tmp/test.json << 'EOF'
{
  \"model\": \"qwen2-5-7b\",
  \"messages\": [{\"role\": \"user\", \"content\": \"Hello!\"}]
}
EOF
wget -q -O- --post-file=/tmp/test.json \
  --header='Content-Type: application/json' \
  http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions"
```

### Workflow HTTP Request Node

```yaml
URL:     {{ $env.KUBEAI_ENDPOINT }}/chat/completions
Method:  POST
Headers:
  - Content-Type: application/json
Body:
{
  "model": "{{ $env.KUBEAI_DEFAULT_MODEL }}",
  "messages": [{"role": "user", "content": "{{ $json.prompt }}"}]
}
```
> Target the Axera tier with `"model": "{{ $env.KUBEAI_AXERA_MODEL }}"`.

## Performance

### Resource Limits

```yaml
# n8n pod
requests:
  cpu: 250m
  memory: 512Mi
limits:
  cpu: 1000m
  memory: 1Gi

# PostgreSQL pod
requests:
  cpu: 250m
  memory: 256Mi
limits:
  cpu: 500m
  memory: 512Mi
```

### Scale Up

```bash
# Increase n8n resources
kubectl patch deployment n8n -n kubeai-system -p \
  '{"spec":{"template":{"spec":{"containers":[{"name":"n8n","resources":{"limits":{"cpu":"2000m","memory":"2Gi"}}}]}}}}'
```

## See Also

- [n8n Idempotent Deployment Guide](./n8n_Idempotent_Deployment.md)
- [n8n KubeAI Endpoint Configuration](./n8n_KubeAI_Endpoint_Configuration.md)
- [n8n Setup Guide](./n8n_Setup.md)
- [n8n Official Documentation](https://docs.n8n.io/)
