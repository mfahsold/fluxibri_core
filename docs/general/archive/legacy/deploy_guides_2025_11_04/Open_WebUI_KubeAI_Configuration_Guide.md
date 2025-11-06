---
title: "Open WebUI + KubeAI Configuration Guide"
summary: Complete configuration guide for Open WebUI with KubeAI backend integration
updated: 2025-11-04
---

# Open WebUI + KubeAI Configuration Guide

Complete setup guide for integrating Open WebUI with KubeAI on Kubernetes (K3s).

## Architecture Overview

```
User Browser (http://192.168.1.13:3000)
         ↓
Open WebUI (K8s pod, port 8080 → 3000)
         ↓
KubeAI Service (http://kubeai/openai/v1)
         ↓
Model Pods (qwen2.5:0.5b, tinyllama:1.1b)
```

## Critical Configuration Requirements

### 1. Enable OpenAI API (MANDATORY)

Open WebUI **requires** `ENABLE_OPENAI_API=true` to load external OpenAI-compatible APIs like KubeAI.

**Why this is critical:**
- Without it, Open WebUI **only** shows Ollama models
- `ENABLE_OPENAI_API` is a `PersistentConfig` variable - it's stored in the database after first launch
- Changing `.env` after initial startup has **NO EFFECT** (values are persisted)

**Solution:**
```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_OPENAI_API","value":"true"}}
]'
```

**Helm Chart Configuration** (recommended for fresh installs):
```yaml
# values.yaml
open-webui:
  enableOpenaiApi: true  # This sets ENABLE_OPENAI_API env var
  openaiBaseApiUrl: http://kubeai/openai/v1
  enableOllamaApi: false  # Disable Ollama if only using KubeAI
```

### 2. OpenAI API Base URL

Point Open WebUI to KubeAI's OpenAI-compatible endpoint:

```yaml
OPENAI_API_BASE_URL: http://kubeai/openai/v1
```

**IMPORTANT:** Use the **Kubernetes service name** (`kubeai`), NOT external IPs or localhost.

### 3. Disable Ollama (Optional but Recommended)

If you're only using KubeAI, disable Ollama to avoid confusion:

```yaml
ENABLE_OLLAMA_API: False
OLLAMA_BASE_URL: /ollama  # Keep this to avoid errors
```

## Complete Environment Variables Reference

### Required Configuration

```bash
# OpenAI API Integration (KubeAI)
ENABLE_OPENAI_API=true                    # CRITICAL: Must be true
OPENAI_API_BASE_URL=http://kubeai/openai/v1
OPENAI_API_KEYS=not-used                  # Dummy value (KubeAI doesn't require keys)

# Disable Ollama (if using KubeAI only)
ENABLE_OLLAMA_API=false

# Authentication
WEBUI_AUTH=false                          # Optional: Disable auth for testing
```

### Recommended UX Improvements

```bash
# Model Loading Performance
MODELS_CACHE_TTL=300                      # Cache model list for 5 minutes (default: 1)
AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST=30      # Increase timeout for slow networks (default: 10)
ENABLE_BASE_MODELS_CACHE=true             # Cache base model list at startup

# Default Model Selection
DEFAULT_MODELS=qwen2-5-0-5b-ollama        # Set default model for new chats

# UI/UX Enhancements
SHOW_ADMIN_DETAILS=false                  # Hide admin email in UI
ENABLE_SIGNUP=false                       # Disable user signup (single-user setup)
DEFAULT_USER_ROLE=user                    # Auto-activate users (if signup enabled)

# Chat Experience
ENABLE_TITLE_GENERATION=true              # Auto-generate chat titles
TASK_MODEL=qwen2-5-0-5b-ollama            # Model for title generation
CHAT_RESPONSE_STREAM_DELTA_CHUNK_SIZE=5   # Larger chunks for faster streaming

# Performance Tuning
THREAD_POOL_SIZE=10                       # Increase for high concurrency (default: 40)
AIOHTTP_CLIENT_TIMEOUT=600                # 10 min timeout for long responses (default: 300)
```

### Optional Features

```bash
# Web Search (if enabled)
ENABLE_WEB_SEARCH=false                   # Disable to simplify UI
WEB_SEARCH_ENGINE=searxng

# Image Generation (if enabled)
ENABLE_IMAGE_GENERATION=false             # Disable if not needed

# Code Execution
ENABLE_CODE_EXECUTION=false               # Disable for security

# RAG / Document Upload
CHUNK_SIZE=1000                           # Default chunk size for RAG
CHUNK_OVERLAP=100                         # Overlap for better context
```

## Kubernetes Deployment Patterns

### Pattern 1: Helm Values (Clean, Recommended)

**File:** `kubeai-values-open-webui.yaml`

```yaml
open-webui:
  enabled: true
  replicaCount: 1
  
  # OpenAI API Configuration (KubeAI)
  enableOpenaiApi: true
  openaiBaseApiUrl: http://kubeai/openai/v1
  openaiBaseApiUrls: []
  
  # Disable Ollama
  enableOllamaApi: false
  ollamaUrls: []
  
  # UX Improvements
  commonEnvVars:
    - name: MODELS_CACHE_TTL
      value: "300"
    - name: ENABLE_BASE_MODELS_CACHE
      value: "true"
    - name: DEFAULT_MODELS
      value: "qwen2-5-0-5b-ollama"
    - name: WEBUI_AUTH
      value: "false"
    - name: SHOW_ADMIN_DETAILS
      value: "false"
    - name: ENABLE_SIGNUP
      value: "false"
    - name: AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST
      value: "30"
  
  # Persistence
  persistence:
    enabled: true
    size: 2Gi
  
  # Service
  service:
    type: ClusterIP
    port: 8080
```

**Deploy:**
```bash
helm upgrade --install kubeai kubeai/kubeai \
  -n kubeai-system \
  -f kubeai-values-open-webui.yaml
```

### Pattern 2: Manual StatefulSet Patch (Quick Fix)

For existing deployments, patch the StatefulSet:

```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_OPENAI_API","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"300"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_BASE_MODELS_CACHE","value":"true"}}
]'
```

## Verification Steps

### 1. Check Environment Variables

```bash
kubectl exec -n kubeai-system open-webui-0 -- env | grep -E "ENABLE_OPENAI_API|OPENAI_API_BASE_URL|ENABLE_OLLAMA_API"
```

**Expected output:**
```
ENABLE_OPENAI_API=true
OPENAI_API_BASE_URL=http://kubeai/openai/v1
ENABLE_OLLAMA_API=false
```

### 2. Test Internal API

```bash
kubectl run curl-test --rm -i --tty --image=curlimages/curl -- \
  curl -s http://open-webui:8080/api/v1/models | jq '.data[].id'
```

**Expected output:**
```json
"qwen2-5-0-5b-ollama"
"tinyllama-1-1b-ollama"
```

### 3. Test from Browser

1. Open http://192.168.1.13:3000
2. Check model dropdown (top-left)
3. Models should appear: `qwen2-5-0-5b-ollama`, `tinyllama-1-1b-ollama`

## Troubleshooting

### Issue: Models Not Appearing in UI

**Symptoms:**
- Open WebUI UI loads
- Model dropdown is empty
- Backend API works (`curl` returns models)

**Root Cause:** `ENABLE_OPENAI_API` not set or set to `false`

**Solution:**
```bash
# Check current value
kubectl exec -n kubeai-system open-webui-0 -- env | grep ENABLE_OPENAI_API

# If missing or false, patch StatefulSet
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_OPENAI_API","value":"true"}}
]'

# Wait for rollout
kubectl rollout status statefulset/open-webui -n kubeai-system
```

### Issue: Slow Model Loading

**Symptoms:**
- Model dropdown takes 10+ seconds to populate
- Timeout errors in logs

**Solution:**
```bash
kubectl patch statefulset open-webui -n kubeai-system --type='json' -p='[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"MODELS_CACHE_TTL","value":"300"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"ENABLE_BASE_MODELS_CACHE","value":"true"}},
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST","value":"30"}}
]'
```

### Issue: PersistentConfig Variables Not Updating

**Symptoms:**
- Changed `.env` or Helm values, but Open WebUI still uses old values
- Restarting pod doesn't help

**Root Cause:** `PersistentConfig` variables are stored in SQLite database after first launch

**Solution Option 1 - Reset Database:**
```bash
kubectl delete pvc -n kubeai-system data-open-webui-0
kubectl delete pod -n kubeai-system open-webui-0
# Wait for pod to recreate with fresh database
```

**Solution Option 2 - Use Admin Panel:**
1. Access Open WebUI UI
2. Go to Settings → Admin Settings → Connections
3. Update values directly in UI
4. Changes persist to database

### Issue: Connection Refused to KubeAI

**Symptoms:**
- Logs show `connection refused` or `dial tcp: lookup kubeai`
- Models never load

**Diagnosis:**
```bash
# Test connectivity from Open WebUI pod
kubectl exec -n kubeai-system open-webui-0 -- \
  wget -qO- http://kubeai/openai/v1/models
```

**Solution:**
```bash
# Check KubeAI service exists
kubectl get svc -n kubeai-system kubeai

# If missing, check KubeAI deployment
kubectl get deployment -n kubeai-system kubeai
```

## Best Practices

### 1. Use Helm Values for Configuration

**Why:** Declarative, version-controlled, easy to audit

```yaml
# kubeai-values.yaml
open-webui:
  enableOpenaiApi: true
  openaiBaseApiUrl: http://kubeai/openai/v1
  commonEnvVars:
    - name: MODELS_CACHE_TTL
      value: "300"
```

### 2. Cache Models Aggressively

**Why:** Reduces API calls to KubeAI, improves UX

```bash
MODELS_CACHE_TTL=300                 # 5 minutes
ENABLE_BASE_MODELS_CACHE=true
```

### 3. Disable Unused Features

**Why:** Simplifies UI, reduces confusion

```bash
ENABLE_OLLAMA_API=false              # If only using KubeAI
ENABLE_WEB_SEARCH=false              # If not needed
ENABLE_IMAGE_GENERATION=false        # If not needed
ENABLE_CODE_EXECUTION=false          # Security
```

### 4. Set Sensible Defaults

**Why:** Better user experience for new chats

```bash
DEFAULT_MODELS=qwen2-5-0-5b-ollama   # Auto-select this model
TASK_MODEL=qwen2-5-0-5b-ollama       # Use for title generation
```

### 5. Monitor Performance

```bash
# Check pod resource usage
kubectl top pod -n kubeai-system open-webui-0

# Check logs for errors
kubectl logs -n kubeai-system open-webui-0 --tail=100 | grep -i error
```

## Complete Configuration Example

**Helm values for production-ready Open WebUI + KubeAI:**

```yaml
# kubeai-values-production.yaml
open-webui:
  enabled: true
  replicaCount: 1
  
  # Core Configuration
  enableOpenaiApi: true
  openaiBaseApiUrl: http://kubeai/openai/v1
  enableOllamaApi: false
  
  # UX Optimizations
  commonEnvVars:
    # Performance
    - name: MODELS_CACHE_TTL
      value: "300"  # 5 min cache
    - name: ENABLE_BASE_MODELS_CACHE
      value: "true"
    - name: AIOHTTP_CLIENT_TIMEOUT_MODEL_LIST
      value: "30"
    - name: AIOHTTP_CLIENT_TIMEOUT
      value: "600"  # 10 min for long responses
    
    # Defaults
    - name: DEFAULT_MODELS
      value: "qwen2-5-0-5b-ollama"
    - name: TASK_MODEL
      value: "qwen2-5-0-5b-ollama"
    
    # Authentication
    - name: WEBUI_AUTH
      value: "false"  # Or true for multi-user
    - name: ENABLE_SIGNUP
      value: "false"
    - name: DEFAULT_USER_ROLE
      value: "user"
    
    # UI
    - name: SHOW_ADMIN_DETAILS
      value: "false"
    - name: ENABLE_TITLE_GENERATION
      value: "true"
    - name: CHAT_RESPONSE_STREAM_DELTA_CHUNK_SIZE
      value: "5"
    
    # Disable Unused Features
    - name: ENABLE_WEB_SEARCH
      value: "false"
    - name: ENABLE_IMAGE_GENERATION
      value: "false"
    - name: ENABLE_CODE_EXECUTION
      value: "false"
  
  # Resources
  resources:
    requests:
      cpu: 500m
      memory: 1Gi
    limits:
      cpu: 2000m
      memory: 2Gi
  
  # Persistence
  persistence:
    enabled: true
    size: 5Gi
    storageClass: local-path  # K3s default
  
  # Service
  service:
    type: ClusterIP
    port: 8080
```

**Deploy:**
```bash
helm upgrade --install kubeai kubeai/kubeai \
  -n kubeai-system \
  -f kubeai-values-production.yaml
```

## References

- [Open WebUI Documentation](https://docs.openwebui.com/)
- [Open WebUI Environment Variables](https://docs.openwebui.com/getting-started/env-configuration)
- [KubeAI Documentation](https://www.kubeai.org/)
- [KubeAI GitHub](https://github.com/substratusai/kubeai)

## Changelog

- **2025-11-04**: Initial guide created
  - Documented ENABLE_OPENAI_API requirement
  - Added UX optimization recommendations
  - Provided Helm values examples
  - Added troubleshooting section
