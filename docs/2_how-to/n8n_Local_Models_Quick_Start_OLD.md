---
title: "n8n Local Models Quick Start"
summary: "30-second guide to using KubeAI local models in n8n workflows"
updated: 2025-11-13
---

# n8n Local Models Quick Start

## 🚀 Fast Track (3 Steps)

### Step 1: Create Credential (30 seconds)

1. n8n UI → **Credentials** → **+ Add Credential**
2. Search **"OpenAI API"** → **Create New**
3. Configure:
   ```
   Credential Name: KubeAI Local Models
   API Key:         any-text-works
   ```
4. Click **Options** (gear icon)
5. Set **Base URL**:
   ```
   http://kubeai.kubeai-system.svc.cluster.local/openai/v1
   ```
6. Click **Save** (ignore validation errors)

### Step 2: Add Node to Workflow (30 seconds)

1. Workflow → **+** → Search **"OpenAI Chat Model"**
2. Select credential: **KubeAI Local Models**
3. Click **Add Option** → **Model**
4. Type model name: `qwen2-5-7b`

### Step 3: Test (10 seconds)

1. Connect a trigger node
2. Click **Execute Workflow**
3. Enter prompt → Get local model response ✅

---

## 📋 Available Models (Copy-Paste Ready)

**General Chat**:
```
qwen2-5-7b
```

**Code Generation**:
```
qwen2-5-coder-7b
```

**Fast Inference**:
```
tinyllama-1-1b-cpu
```

**Edge / Low Power**:
```
qwen3-axera-1-7b
qwen3-axera-0-6b
```

---

## 🔧 Alternative: HTTP Request Node

**Fastest setup** (no credentials needed):

```yaml
Method: POST
URL:    http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions

Body (JSON):
{
  "model": "qwen2-5-7b",
  "messages": [
    {"role": "user", "content": "Your prompt here"}
  ]
}
```

---

## 🆘 Troubleshooting (1-Minute Fixes)

**Models don't appear in dropdown?**  
→ **Expected**. Manually type model name (e.g., `qwen2-5-7b`)

**"Invalid API Key" error?**  
→ **Ignore**. Click **Save** anyway. KubeAI doesn't validate keys.

**Connection refused?**  
→ Check n8n is in `kubeai-system` namespace:
```bash
kubectl get pods -n kubeai-system | grep n8n
```

---

## 📖 Full Guides

- [Complete UI Setup Guide](./n8n_Add_Local_Models_UI_Guide.md) - Detailed walkthrough
- [Endpoint Configuration](./n8n_KubeAI_Endpoint_Configuration.md) - Model list, examples
- [Deployment Guide](./n8n_Idempotent_Deployment.md) - n8n installation

---

## 💡 Pro Tips

**Use environment variables** for model names:
```yaml
# In n8n ConfigMap
KUBEAI_DEFAULT_MODEL: "qwen2-5-7b"

# In workflow
{
  "model": "={{ $env.KUBEAI_DEFAULT_MODEL }}"
}
```

**Test endpoint from n8n pod**:
```bash
kubectl exec -n kubeai-system deployment/n8n -- \
  wget -q -O- http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
```

---

**Last Updated**: 2025-11-12  
**Status**: ✅ Verified working on n8n 1.x + KubeAI 0.x
