---
title: "n8n Local Models Quick Start (30 Seconds)"
summary: "Fastest path to using KubeAI local models in n8n workflows (infrastructure-as-code)"
updated: 2025-11-13
---

# n8n Local Models Quick Start (30 Seconds)

## ✅ Credentials Pre-Configured via ConfigMap

**You don't need to create credentials manually!** They're auto-populated from ConfigMap.

### 🚀 3 Steps to Use Local Models

#### 1. Verify Credentials (10 seconds)

Open n8n UI → **Credentials** menu → Look for **"KubeAI Local Models"**

**If missing**: Deploy ConfigMap:

```bash
cd deploy/k3s
kubectl apply -f n8n-config.yaml
kubectl rollout restart deployment/n8n -n kubeai-system
```

#### 2. Add Node to Workflow (10 seconds)

- n8n UI → **+** → Search **"OpenAI Chat Model"**
- **Credential**: Select **"KubeAI Local Models"** (dropdown)
- **Model**: Type `qwen2-5-7b` (manual input - dropdown won't work)

#### 3. Test Workflow (10 seconds)

- Add prompt: "Hello, how are you?"
- Click **Execute** button
- See response from local model

**Done!** 🎉 No API keys, no manual credential creation, no external API calls.

---

## 📋 Available Models

Check deployed models:

```bash
kubectl get models -n kubeai-system
```

**Recommended**:

- `qwen2-5-7b` (default, balanced)
- `qwen2-5-coder-7b` (coding tasks)
- `qwen3-axera-1-7b` (`$env.KUBEAI_AXERA_MODEL`, Axera NPU)
- `qwen3-axera-0-6b` (legacy Axera tier)

---

## 🔧 Troubleshooting

**Credentials not appearing?**

```bash
kubectl rollout restart deployment/n8n -n kubeai-system
```

**Model dropdown empty?**

Normal! Manually type model name (KubeAI doesn't implement `/v1/models` endpoint).

**404 Error?**

Check model exists: `kubectl get models -n kubeai-system`

---

## 📚 Full Documentation

See [n8n Add Local Models to UI Guide](./n8n_Add_Local_Models_UI_Guide.md) for complete setup, troubleshooting, and alternative methods.
