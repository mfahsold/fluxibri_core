---
title: "KubeAI Quick Reference - CPU Worker Deployment"
summary: Quick command reference for deploying KubeAI with CPU-only vLLM workers on K3s
updated: 2025-11-03
---

# KubeAI Quick Reference

Quick reference for deploying CPU-only LLM inference workers using KubeAI on K3s.

## Project Context

**KubeAI** (formerly llm-d / Substratus Lingo) is a Kubernetes-native AI inference platform supporting:

- **vLLM**: High-performance LLM serving (GPU + CPU)
- **Ollama**: Lightweight model serving
- **FasterWhisper**: Speech-to-text
- **Infinity**: Embeddings generation

## Prerequisites

- K3s cluster with 2+ nodes (control-plane + worker)
- Worker node: 4+ CPU cores, 8GB+ RAM
- Helm 3.8+ installed on controller

## Installation (5 commands)

```bash
# 1. Add Helm repository
helm repo add kubeai https://www.kubeai.org && helm repo update

# 2. Install KubeAI operator
helm install kubeai kubeai/kubeai \
  --namespace kubeai-system \
  --create-namespace \
  --wait --timeout 10m

# 3. Apply CPU worker models
kubectl apply -f deploy/k3s/kubeai-cpu-models.yaml

# 4. Watch deployment
kubectl get pods -n kubeai-system -w

# 5. Test inference (after Pod is Ready 1/1)
curl -X POST http://$(kubectl get svc kubeai -n kubeai-system -o jsonpath='{.spec.clusterIP}')/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2-5-0-5b-cpu","messages":[{"role":"user","content":"Hello"}]}'
```

## Deployed Models

| Model                  | Status        | Replicas        | Use Case            |
| ---------------------- | ------------- | --------------- | ------------------- |
| **qwen2-5-0-5b-cpu**   | minReplicas=1 | Always-on       | Fast general chat   |
| **tinyllama-1-1b-cpu** | minReplicas=0 | Scale-from-zero | On-demand inference |

## Common Commands

### Check Status

```bash
# List models
kubectl get models -n kubeai-system

# Check Pods
kubectl get pods -n kubeai-system -l app.kubernetes.io/component=model

# View logs
kubectl logs -n kubeai-system -l model=qwen2-5-0-5b-cpu --tail=100 -f

# Get API endpoint
kubectl get svc kubeai -n kubeai-system
```

### Test Inference

```bash
# Get service IP
KUBEAI_IP=$(kubectl get svc kubeai -n kubeai-system -o jsonpath='{.spec.clusterIP}')

# Chat completion
curl -X POST http://$KUBEAI_IP/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-0-5b-cpu",
    "messages": [{"role": "user", "content": "Explain Kubernetes"}],
    "max_tokens": 100
  }' | jq '.choices[0].message.content'

# List available models
curl http://$KUBEAI_IP/v1/models | jq '.data[].id'
```

### Troubleshooting

```bash
# Pod stuck in Pending
kubectl describe pod -n kubeai-system <pod-name> | grep -A 10 Events

# Model download progress (check logs)
kubectl logs -n kubeai-system <pod-name> --follow

# Resource usage
kubectl top nodes
kubectl top pods -n kubeai-system

# Delete and recreate model (force redeploy)
kubectl delete model qwen2-5-0-5b-cpu -n kubeai-system
kubectl apply -f deploy/k3s/kubeai-cpu-models.yaml
```

## Integration with Open Web UI

Update Open Web UI to use KubeAI:

```bash
# Get KubeAI service endpoint
kubectl get svc kubeai -n kubeai-system

# Edit Open Web UI deployment
kubectl set env deployment/open-webui -n kubeai-system \
  OPENAI_API_BASE_URL=http://kubeai.kubeai-system.svc.cluster.local/v1 \
  OPENAI_API_KEY=sk-dummy
```

## Performance Expectations (4-core Intel i7)

| Model          | Tokens/s | First Token Latency | Memory |
| -------------- | -------- | ------------------- | ------ |
| Qwen2.5-0.5B   | 8-12     | 2-5s                | ~4GB   |
| TinyLlama-1.1B | 5-8      | 3-6s                | ~5GB   |

## Upgrading

```bash
# Update Helm repository
helm repo update

# Upgrade KubeAI operator
helm upgrade kubeai kubeai/kubeai -n kubeai-system

# Update models (edit YAML then apply)
kubectl apply -f deploy/k3s/kubeai-cpu-models.yaml
```

## Cleanup

```bash
# Delete models
kubectl delete model --all -n kubeai-system

# Uninstall KubeAI
helm uninstall kubeai -n kubeai-system

# Delete namespace
kubectl delete namespace kubeai-system
```

## Key Differences from llm-d

**KubeAI IS llm-d** (renamed project):

- Old name: `substratusai/lingo` → `substratusai/llm-d`
- Current name: `kubeai-project/kubeai`
- Helm repo changed: `llm-d` → `kubeai`
- API version: `kubeai.org/v1` (not `llmd.io/v1`)

## Next Steps

1. **Full documentation**: See `docs/2_how-to/deploy/KubeAI_CPU_Worker_Setup.md`
2. **Add more models**: Edit `deploy/k3s/kubeai-cpu-models.yaml`
3. **GPU support** (when hardware available): Change `resourceProfile: gpu:1`
4. **Multi-node deployment**: See `docs/2_how-to/deploy/Multinode_Deployment_Strategy.md`

## References

- **KubeAI Documentation**: <https://www.kubeai.org/docs/>
- **GitHub**: <https://github.com/kubeai-project/kubeai>
- **vLLM CPU Backend**: <https://docs.vllm.ai/en/latest/getting_started/installation/cpu.html>
