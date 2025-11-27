---
title: "n8n KubeAI Endpoint Configuration"
summary: "How to access KubeAI local models from n8n workflows using internal Kubernetes service DNS"
updated: 2025-11-13
---

# n8n KubeAI Endpoint Configuration

## Problem

n8n workflows cannot access KubeAI models when using the external Ingress URL (`kubeai.fluxibri.lan`) because:
- KubeAI service is `ClusterIP` type (internal cluster access only)
- External DNS resolution doesn't work inside Kubernetes pods
- n8n pod needs to use internal Kubernetes service DNS

## Solution

Use the **internal Kubernetes service endpoint** instead of external Ingress URL.

### KubeAI Endpoint Configuration

```
Base URL: http://kubeai.kubeai-system.svc.cluster.local/openai/v1
```

**Breakdown**:
- `kubeai` → Service name
- `kubeai-system` → Namespace
- `svc.cluster.local` → Kubernetes internal DNS suffix
- `/openai/v1` → OpenAI-compatible API path

### Available Models

The following models are available (as of 2025-11-12):

**Coding Models**:
- `qwen2-5-coder-7b` - Qwen 2.5 Coder 7B (recommended for code generation)
- `deepseek-coder-6-7b` - DeepSeek Coder 6.7B

**General Purpose**:
- `qwen2-5-7b` - Qwen 2.5 7B (recommended for general chat)
- `qwen2-5-14b-instruct` - Qwen 2.5 14B Instruct (large context, slower)
- `qwen2-5-3b-instruct` - Qwen 2.5 3B Instruct (fast, lightweight)
- `llama3-2-3b` - Meta Llama 3.2 3B

**CPU-Optimized (fast inference)**:
- `tinyllama-1-1b-cpu` - TinyLlama 1.1B CPU-optimized
- `qwen2-5-0-5b-cpu` - Qwen 2.5 0.5B CPU-optimized
- `tinyllama-1-1b-ollama` - TinyLlama 1.1B Ollama backend
- `qwen2-5-0-5b-ollama` - Qwen 2.5 0.5B Ollama backend

**Edge / Axera NPU (low power, quantized)**:
- `qwen3-axera-1-7b` – Qwen3 1.7B Axera build (default exposed as `$KUBEAI_AXERA_MODEL`)
- `qwen3-axera-0-6b` – Legacy 0.6B tier for older PVCs / reduced memory nodes

**Experimental**:
- `qwen2-5-3b-gpu-test` - GPU test model

## n8n Workflow Configuration

**✅ INFRASTRUCTURE-AS-CODE APPROACH (RECOMMENDED)**: Credentials are pre-configured via ConfigMap. See [deploy/k3s/n8n-config.yaml](../../deploy/k3s/n8n-config.yaml) for the complete setup.

**Credentials Auto-Populated in n8n UI**: After deploying the ConfigMap, credentials appear automatically in the n8n UI credential selector. No manual credential creation needed!

**Credential Details** (pre-configured):
- **Name**: `KubeAI Local Models`
- **Type**: OpenAI API
- **Base URL**: `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`
- **API Key**: `not-needed-kubeai-does-not-validate` (placeholder, KubeAI doesn't validate)

**How to Use Pre-Configured Credentials**:
1. In n8n UI, add an **OpenAI Chat Model** node to your workflow
2. Open the node → **Credential to Connect With** dropdown
3. Select **"KubeAI Local Models"** (auto-populated from ConfigMap)
4. The credential loads automatically - no manual configuration needed!

**💡 NEW**: See [n8n Add Local Models to UI Guide](./n8n_Add_Local_Models_UI_Guide.md) if you need to add additional credentials manually or troubleshoot credential issues.

### Method 1: HTTP Request Node

1. Add an **HTTP Request** node to your workflow
2. Configure:

```yaml
URL:     http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions
Method:  POST
Headers:
  - Content-Type: application/json
Body (JSON):
{
  "model": "qwen2-5-7b",
  "messages": [
    {"role": "user", "content": "Your prompt here"}
  ],
  "temperature": 0.7,
  "max_tokens": 512
}
```

To target the Axera-backed model, reference the ConfigMap-provided environment variable so workflows stay portable:

```yaml
Body (JSON):
{
  "model": "={{ $env.KUBEAI_AXERA_MODEL }}",
  "messages": [
    {"role": "user", "content": "Summarize the attached IoT alert in 2 sentences."}
  ]
}
```

> `$env.KUBEAI_AXERA_MODEL` defaults to `qwen3-axera-1-7b`. Override it in `deploy/k3s/n8n-config.yaml` if you need to fall back to `qwen3-axera-0-6b`.

### Method 2: OpenAI Node (Custom Endpoint)

1. Add an **OpenAI** node to your workflow
2. Create a new credential:

```yaml
Credential Type: OpenAI API
Base URL:        http://kubeai.kubeai-system.svc.cluster.local/openai/v1
API Key:         dummy (not validated by KubeAI)
```

3. Configure node:

```yaml
Resource:  Chat
Operation: Message a model
Model:     qwen2-5-7b
Prompt:    Your prompt here
```

## Verification

Test the endpoint from n8n pod:

```bash
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- wget -q -O- http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
```

Expected output:
```json
{"object":"list","data":[{"id":"qwen2-5-7b","created":...}, ...]}
```

## Recommended Models by Use Case

| Use Case | Recommended Model | Notes |
|----------|------------------|-------|
| General Chat | `qwen2-5-7b` | Best balance of quality and speed |
| Code Generation | `qwen2-5-coder-7b` | Specialized for code, supports 32K context |
| Coding (alternative) | `deepseek-coder-6-7b` | Good for code completion |
| Large Context | `qwen2-5-14b-instruct` | Up to 128K context, slower |
| Fast Prototyping | `qwen2-5-3b-instruct` | 3x faster, good quality |
| Ultra Fast (CPU) | `tinyllama-1-1b-cpu` | CPU-optimized, instant response |
| Edge / Power-Limited | `qwen3-axera-1-7b` (`$env.KUBEAI_AXERA_MODEL`) | Runs on the Axera StackFlow NPU (low watt, INT8, 32K context) |

## Troubleshooting

### Connection Refused

**Symptom**: `Connection refused` or `Name or service not known`

**Solution**: Use the **full FQDN** including namespace:
```
http://kubeai.kubeai-system.svc.cluster.local/openai/v1
```

### Model Not Found

**Symptom**: `Model 'xyz' not found`

**Solution**: List available models:
```bash
kubectl exec -n kubeai-system $(kubectl get pods -n kubeai-system -l app=n8n -o jsonpath='{.items[0].metadata.name}') \
  -- wget -q -O- http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models | jq '.data[].id'
```

### Timeout Errors

**Symptom**: Request times out after 60s

**Solution**: Increase timeout in HTTP Request node settings or use a faster model (`tinyllama-1-1b-cpu`, `qwen2-5-0-5b-cpu`)

## Example Workflow

Here's a complete n8n workflow example:

```json
{
  "nodes": [
    {
      "name": "Manual Trigger",
      "type": "n8n-nodes-base.manualTrigger"
    },
    {
      "name": "KubeAI Chat",
      "type": "n8n-nodes-base.httpRequest",
      "parameters": {
        "url": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions",
        "method": "POST",
        "jsonParameters": true,
        "options": {
          "timeout": 120000
        },
        "bodyParametersJson": "{\n  \"model\": \"qwen2-5-7b\",\n  \"messages\": [\n    {\"role\": \"user\", \"content\": \"{{$json.prompt}}\"}\n  ],\n  \"temperature\": 0.7,\n  \"max_tokens\": 512\n}"
      }
    }
  ],
  "connections": {
    "Manual Trigger": {
      "main": [[{"node": "KubeAI Chat"}]]
    }
  }
}
```

## See Also

- [n8n Setup Guide](./n8n_Setup.md)
- [KubeAI Quick Reference](./deploy/KubeAI_Quick_Reference.md)
- [OpenAI API Compatibility](https://platform.openai.com/docs/api-reference/chat)
