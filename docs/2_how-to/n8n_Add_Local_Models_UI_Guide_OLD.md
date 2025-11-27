---
title: "n8n: Add Local Models to UI (Step-by-Step)"
summary: "Complete guide to making KubeAI local models appear in n8n UI - credentials setup, node configuration, and troubleshooting"
updated: 2025-11-13
---

# n8n: Add Local Models to UI (Step-by-Step)

## Overview

This guide shows **exactly** how to add KubeAI local models to n8n so they appear in the UI model selector (not just HTTP requests).

**What You'll Achieve**:
- Local models appear in n8n "OpenAI Chat Model" node
- No API key required (KubeAI doesn't validate keys)
- Works with any OpenAI-compatible endpoint

---

## Method 1: OpenAI Chat Model Node (Recommended)

This is the **native n8n way** to access models via LangChain integration.

### Step 1: Create OpenAI Credentials

1. Open n8n UI → **Credentials** menu (top right)
2. Click **+ Add Credential**
3. Search for **"OpenAI API"**
4. Click **Create New**

**Configure**:
```yaml
Credential Name:  KubeAI Local Models
API Key:          any-text-works  # KubeAI doesn't validate this
```

5. Click **Options** (gear icon) to show advanced settings
6. Set **Base URL**:
```
http://kubeai.kubeai-system.svc.cluster.local/openai/v1
```

7. **CRITICAL**: Test connection might fail (that's OK - KubeAI doesn't validate API keys)
8. Click **Save** anyway

### Step 2: Add OpenAI Chat Model Node to Workflow

1. Create a new workflow or open existing one
2. Click **+** to add node
3. Search for **"OpenAI Chat Model"**
4. Select **OpenAI Chat Model** (NOT "OpenAI" - must be the LangChain sub-node)

**Configure Node**:
```yaml
Credentials:  KubeAI Local Models  # Select the credential you just created
Model:        gpt-4                # ⚠️ This is a dummy value - see below
```

### Step 3: Override Model Name

**CRITICAL**: n8n's OpenAI Chat Model node only shows OpenAI models in dropdown. To use KubeAI models:

1. Click **Add Option** → **Model**
2. In **Model** field, manually type the KubeAI model name:
```
qwen2-5-7b
```

**Available Model Names** (from KubeAI):
- `qwen2-5-7b` - General chat (recommended)
- `qwen2-5-coder-7b` - Code generation
- `deepseek-coder-6-7b` - Code completion
- `qwen2-5-14b-instruct` - Large context (128K tokens)
- `qwen2-5-3b-instruct` - Fast inference
- `tinyllama-1-1b-cpu` - Ultra fast (CPU optimized)
- `qwen3-axera-1-7b` - Axera NPU (default `$KUBEAI_AXERA_MODEL`)
- `qwen3-axera-0-6b` - Legacy Axera tier (keep for lower memory nodes)

### Step 4: Test the Workflow

1. Add a simple trigger (e.g., **Manual Trigger** or **Chat Trigger**)
2. Connect to OpenAI Chat Model node
3. Click **Test workflow**
4. Enter a prompt in the chat
5. Verify response from local model

---

## Method 2: Ollama Chat Model Node (Alternative)

If you have Ollama running locally, use the dedicated Ollama node.

### Step 1: Create Ollama Credentials

1. **Credentials** → **+ Add Credential**
2. Search for **"Ollama"**
3. Configure:
```yaml
Credential Name:  KubeAI Ollama
Base URL:         http://kubeai.kubeai-system.svc.cluster.local/openai
```

### Step 2: Add Ollama Chat Model Node

1. Add node → Search **"Ollama Chat Model"**
2. Select **Credentials**: KubeAI Ollama
3. **Model**: Type model name manually (e.g., `qwen2-5-7b`)

**Note**: This method works if KubeAI exposes Ollama-compatible endpoints. Check with:
```bash
curl http://kubeai.kubeai-system.svc.cluster.local/api/tags
```

---

## Method 3: HTTP Request Node (Most Flexible)

For complete control over requests, use raw HTTP.

### Step 1: Add HTTP Request Node

1. Add **HTTP Request** node
2. Configure:
```yaml
Method:            POST
URL:               http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions
Authentication:    None
Body Content Type: JSON
```

### Step 2: Configure Request Body

**Body (JSON)**:
```json
{
  "model": "qwen2-5-7b",
  "messages": [
    {
      "role": "user",
      "content": "{{ $json.prompt }}"
    }
  ],
  "temperature": 0.7,
  "max_tokens": 512
}
```

**Using Environment Variable** (for Axera edge model):
```json
{
  "model": "={{ $env.KUBEAI_AXERA_MODEL }}",
  "messages": [
    {
      "role": "user",
      "content": "{{ $json.prompt }}"
    }
  ]
}
```

### Step 3: Parse Response

Add **Set** node after HTTP Request:
```yaml
Fields to Set:
  - Name:  response
    Value: {{ $json.choices[0].message.content }}
```

---

## Why Models Don't Appear in Dropdown

**Root Cause**: n8n's OpenAI Chat Model node queries OpenAI's API to fetch model list. KubeAI doesn't implement this endpoint.

**Workaround**: Manually type model names (see Method 1, Step 3).

**Alternative**: Use HTTP Request node for full control.

---

## Troubleshooting

### Issue: "Invalid API Key" Error

**Cause**: n8n tries to validate credentials against OpenAI API.

**Solution**:
1. Ignore validation error when saving credentials
2. Click **Save** anyway - KubeAI doesn't validate API keys
3. Test in workflow instead of credential test

### Issue: Models Not Appearing

**Expected Behavior**: Models won't auto-populate in dropdown.

**Solution**: Manually type model name in **Model** field (see Method 1, Step 3).

### Issue: Connection Timeout

**Symptom**: `ECONNREFUSED` or `getaddrinfo ENOTFOUND`

**Solution**: Verify KubeAI service is running:
```bash
kubectl get svc -n kubeai-system kubeai
```

Expected output:
```
NAME     TYPE        CLUSTER-IP      EXTERNAL-IP   PORT(S)   AGE
kubeai   ClusterIP   10.43.85.117    <none>        80/TCP    5d
```

**Test endpoint from n8n pod**:
```bash
kubectl exec -n kubeai-system deployment/n8n -- \
  wget -q -O- http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
```

### Issue: Model Not Found

**Symptom**: `{"error":{"message":"model 'xyz' not found"}}`

**Solution**: Check available models:
```bash
kubectl get models -n kubeai-system
```

Use exact model ID from `NAME` column.

### Issue: Slow Response

**Cause**: Model not pre-loaded, cold start required.

**Solution**:
1. Use CPU-optimized models for faster startup (`tinyllama-1-1b-cpu`, `qwen2-5-0-5b-cpu`)
2. Pre-warm model by calling it once and waiting
3. Adjust `max_tokens` to reduce response length

---

## Example Workflow: Chat with Local Model

**Nodes**:
1. **Manual Trigger** → User starts workflow
2. **Set** → Define prompt
   ```yaml
   Fields:
     - Name:  prompt
       Value: "Explain Kubernetes in 2 sentences"
   ```
3. **OpenAI Chat Model** → Generate response
   ```yaml
   Credentials: KubeAI Local Models
   Model:       qwen2-5-7b
   Prompt:      {{ $json.prompt }}
   ```
4. **Code** → Display result
   ```javascript
   return [{
     json: {
       input: $input.item.json.prompt,
       output: $input.item.json.response
     }
   }];
   ```

**Test**:
1. Click **Execute Workflow**
2. Check output in Code node
3. Verify response came from local model (not OpenAI)

---

## Best Practices

### 1. Use Environment Variables for Model Names

Define in n8n ConfigMap (`deploy/k3s/n8n-config.yaml`):
```yaml
data:
  KUBEAI_DEFAULT_MODEL: "qwen2-5-7b"
  KUBEAI_CODING_MODEL: "qwen2-5-coder-7b"
  KUBEAI_FAST_MODEL: "tinyllama-1-1b-cpu"
  # Default Axera tier (override to qwen3-axera-0-6b for legacy PVCs)
  KUBEAI_AXERA_MODEL: "qwen3-axera-1-7b"
```

Reference in workflow:
```json
{
  "model": "={{ $env.KUBEAI_DEFAULT_MODEL }}"
}
```

**Benefits**:
- Change models without editing workflows
- Easy A/B testing
- Environment-specific configurations

### 2. Add Fallback Logic

Handle model unavailability:
```javascript
// In Code node before HTTP Request
const preferredModel = $env.KUBEAI_DEFAULT_MODEL || "qwen2-5-7b";
const fallbackModel = "tinyllama-1-1b-cpu";

return [{
  json: {
    model: preferredModel,
    fallback: fallbackModel
  }
};
```

### 3. Cache Model List

Store available models in workflow static data:
```yaml
Static Data:
  - models:
    - qwen2-5-7b
    - qwen2-5-coder-7b
    - deepseek-coder-6-7b
```

Reference: `{{ $('Static Data').item.json.models[0] }}`

### 4. Monitor Performance

Add logging node:
```javascript
const startTime = new Date().getTime();
// ... model inference ...
const endTime = new Date().getTime();

return [{
  json: {
    model: $json.model,
    latency_ms: endTime - startTime,
    tokens: $json.usage.total_tokens
  }
}];
```

---

## Next Steps

1. **Explore Models**: Try different models for your use case (see "Recommended Models" in [n8n_KubeAI_Endpoint_Configuration.md](./n8n_KubeAI_Endpoint_Configuration.md))
2. **Build Workflows**: Integrate with other n8n nodes (databases, APIs, triggers)
3. **Optimize Performance**: Use CPU models for fast inference, GPU models for quality
4. **Add Monitoring**: Track model usage, latency, and errors

---

## References

- [n8n OpenAI Chat Model Docs](https://docs.n8n.io/integrations/builtin/cluster-nodes/sub-nodes/n8n-nodes-langchain.lmchatopenai/)
- [KubeAI OpenAI API Compatibility](https://www.kubeai.org/docs/openai-api/)
- [n8n KubeAI Endpoint Configuration](./n8n_KubeAI_Endpoint_Configuration.md)
- [n8n Idempotent Deployment Guide](./n8n_Idempotent_Deployment.md)
