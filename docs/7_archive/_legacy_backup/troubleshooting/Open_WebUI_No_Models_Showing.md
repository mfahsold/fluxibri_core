---
title: "Open WebUI No Models Showing - Troubleshooting Guide"
summary: Fix for empty model dropdown in Open WebUI with KubeAI
updated: 2025-11-04
urgent: true
---

# Open WebUI: No Models Showing - Troubleshooting Guide

**Symptom:** Open WebUI UI loads, but model dropdown is empty
**Status:** 🔴 CRITICAL - Prevents usage
**Affected:** Kubernetes (KubeAI) deployments with existing database

---

## Problem Diagnosis

### ✅ What's Working:
```bash
# API connectivity is OK
kubectl exec -n kubeai-system open-webui-0 -- curl -s http://kubeai/openai/v1/models | jq
# Returns: qwen2-5-0-5b-ollama, tinyllama-1-1b-ollama

# Environment variables are set correctly
kubectl exec -n kubeai-system open-webui-0 -- env | grep ENABLE_OPENAI_API
# Returns: ENABLE_OPENAI_API=true ✅

# KubeAI models exist
kubectl get models -n kubeai-system
# Returns: qwen2-5-0-5b-ollama, tinyllama-1-1b-ollama ✅
```

### ❌ What's NOT Working:
```
# Open WebUI UI shows empty model dropdown
# Browser console: No errors
# Open WebUI logs: get_all_models() called but returns empty
```

---

## Root Cause

**PersistentConfig Issue:**

Open WebUI stores certain configuration values in SQLite database on first launch. These include:
- `ENABLE_OPENAI_API`
- `ENABLE_OLLAMA_API`
- `OPENAI_API_BASE_URL`

**Timeline of events:**
1. Open WebUI started **BEFORE** `ENABLE_OPENAI_API=true` was set
2. Database created with `ENABLE_OPENAI_API=false` (default)
3. Config value persisted to database
4. Helm upgrade adds `ENABLE_OPENAI_API=true` to env vars
5. **Environment variable is IGNORED** because database value takes precedence
6. Result: Open WebUI only looks for Ollama models, ignores OpenAI API

**Verification:**
```bash
# Database exists (created on first launch)
kubectl exec -n kubeai-system open-webui-0 -- ls -la /app/backend/data/webui.db
# Returns: -rw-r--r-- 1 root root 270336 Nov  4 15:53 webui.db

# Size: 270KB (not empty, contains old config)
```

---

## Solution Options

### Option 1: Reset Database (RECOMMENDED, ⚠️ DATA LOSS)

**When to use:** Fresh installation, no important data

**Steps:**
```bash
# 1. Delete PVC (LOSES ALL DATA: users, chats, settings)
kubectl delete pvc data-open-webui-0 -n kubeai-system

# 2. Delete pod (triggers recreate with fresh database)
kubectl delete pod open-webui-0 -n kubeai-system

# 3. Wait for pod to become ready
kubectl wait --for=condition=Ready pod/open-webui-0 -n kubeai-system --timeout=120s

# 4. Verify environment variables loaded correctly
kubectl exec -n kubeai-system open-webui-0 -- env | grep -E "ENABLE_OPENAI_API|OPENAI_API_BASE_URL"

# Expected output:
# ENABLE_OPENAI_API=true
# OPENAI_API_BASE_URL=http://kubeai/openai/v1

# 5. Access UI
kubectl port-forward -n kubeai-system svc/open-webui 3000:8080
# Open: http://localhost:3000
# Create first admin account (auto-admin on first signup)
# Check model dropdown - should show: qwen2-5-0-5b-ollama, tinyllama-1-1b-ollama
```

**Result:**
- ✅ Fresh database with correct config
- ✅ Models appear in UI
- ❌ All users/chats/settings LOST

---

### Option 2: Update via Admin Panel (NO DATA LOSS)

**When to use:** Existing installation with important data

**Steps:**
```bash
# 1. Access Open WebUI
kubectl port-forward -n kubeai-system svc/open-webui 3000:8080

# 2. Login as admin
# Open: http://localhost:3000

# 3. Navigate to Admin Panel
# Click: User icon (top-right) → Admin Panel

# 4. Go to Connections settings
# Navigate: Settings → Connections

# 5. Enable OpenAI API
# Toggle ON: "Enable OpenAI API"

# 6. Set OpenAI API Base URL
# Field: "OpenAI API Base URL"
# Value: http://kubeai/openai/v1

# 7. Test Connection
# Click: "Test Connection"
# Should show: ✅ "Connection successful"

# 8. Save Settings
# Click: "Save" (bottom of page)

# 9. Refresh page
# Model dropdown should now show models
```

**Result:**
- ✅ No data loss
- ✅ Models appear in UI
- ✅ Preserves users/chats/settings

---

### Option 3: Force ENV Reload (TEMPORARY FIX)

**When to use:** Testing, development

**Steps:**
```bash
# 1. Add to Helm values
# File: deploy/k3s/kubeai-values-open-webui-enhanced.yaml

commonEnvVars:
  - name: ENABLE_PERSISTENT_CONFIG
    value: "false"  # Disables database config persistence

  # All other vars...

# 2. Apply Helm upgrade
helm upgrade kubeai kubeai/kubeai \
  -n kubeai-system \
  -f deploy/k3s/kubeai-values-open-webui-enhanced.yaml

# 3. Restart pod
kubectl delete pod open-webui-0 -n kubeai-system

# 4. Verify
kubectl exec -n kubeai-system open-webui-0 -- env | grep ENABLE_PERSISTENT_CONFIG
# Returns: ENABLE_PERSISTENT_CONFIG=false
```

**Result:**
- ✅ ENV vars take precedence
- ⚠️ Config changes via UI won't persist across restarts
- ⚠️ Not recommended for production

---

## Recommended Fix (Step-by-Step)

**For existing installations with data:**

1. **Try Option 2 first** (Admin Panel update)
2. If Option 2 doesn't work → **Backup data** → Use Option 1
3. If neither works → File GitHub issue with logs

**For fresh installations:**

1. **Use Option 1** (reset database)
2. Verify Helm values have `ENABLE_OPENAI_API=true` BEFORE first deploy
3. Create admin account
4. Test model dropdown immediately

---

## Verification Checklist

After applying fix, verify:

```bash
# 1. Environment variables correct
kubectl exec -n kubeai-system open-webui-0 -- env | grep -E "ENABLE_OPENAI_API|OPENAI_API_BASE_URL"
# Expected:
# ENABLE_OPENAI_API=true
# OPENAI_API_BASE_URL=http://kubeai/openai/v1

# 2. API connectivity works
kubectl exec -n kubeai-system open-webui-0 -- curl -s http://kubeai/openai/v1/models | jq '.data[].id'
# Expected:
# "qwen2-5-0-5b-ollama"
# "tinyllama-1-1b-ollama"

# 3. UI shows models
# Open: http://localhost:3000
# Check: Model dropdown (top-left)
# Expected: 2 models visible

# 4. Test chat
# Select: qwen2-5-0-5b-ollama
# Send: "Hello, test message"
# Expected: Response appears
```

---

## Prevention

### For New Deployments:

```yaml
# ALWAYS set these BEFORE first deploy:
commonEnvVars:
  - name: ENABLE_OPENAI_API
    value: "true"  # CRITICAL!
  - name: OPENAI_API_BASE_URL
    value: "http://kubeai/openai/v1"
  - name: ENABLE_OLLAMA_API
    value: "false"  # Disable if only using KubeAI
```

### Deployment Checklist:

- [ ] Set `ENABLE_OPENAI_API=true` in Helm values
- [ ] Set `OPENAI_API_BASE_URL=http://kubeai/openai/v1`
- [ ] Deploy Open WebUI
- [ ] Wait for pod ready
- [ ] **IMMEDIATELY** create first admin account
- [ ] **IMMEDIATELY** verify models appear
- [ ] If models don't appear → Follow troubleshooting BEFORE creating data

---

## KubeAI-Specific Notes

### Scale-to-Zero Behavior:

KubeAI models may show as "available" even when no pods are running:

```bash
# tinyllama: minReplicas=0 (scale-to-zero)
kubectl describe model tinyllama-1-1b-ollama -n kubeai-system
# Shows: Replicas: 0, Ready: 0

# qwen2-5: minReplicas=1 (always running)
kubectl describe model qwen2-5-0-5b-ollama -n kubeai-system
# Shows: Replicas: 1, Ready: 1
```

**Behavior:**
- Models appear in `/v1/models` API even if scaled to zero
- First request to scaled-to-zero model triggers pod startup (30-60s delay)
- Open WebUI shows "Model loading..." during first inference

**This is expected!** Models will start automatically on first use.

---

## Common Mistakes

### ❌ Mistake 1: Changing .env after first launch
```bash
# This does NOT work:
helm upgrade kubeai kubeai/kubeai -f new-values.yaml
kubectl restart statefulset/open-webui  # Config still in database!
```

**Fix:** Use Admin Panel or reset database.

---

### ❌ Mistake 2: Using localhost instead of service name
```yaml
# WRONG (doesn't work in Kubernetes)
OPENAI_API_BASE_URL: "http://localhost:80/openai/v1"

# CORRECT (use service name)
OPENAI_API_BASE_URL: "http://kubeai/openai/v1"
```

---

### ❌ Mistake 3: Not verifying immediately after deploy
```bash
# Deploy Open WebUI → Wait 1 hour → Models don't show → Now have data to lose
```

**Fix:** Test immediately after deploy, before creating data.

---

## Support & References

**Related Docs:**
- KubeAI Configuration: `docs/how-to/deploy/Open_WebUI_KubeAI_Configuration_Guide.md`
- Quick Wins Guide: `docs/how-to/deploy/Open_WebUI_Quick_Wins_Phase_1_5.md`

**GitHub Issues:**
- Open WebUI PersistentConfig: https://github.com/open-webui/open-webui/discussions/4573
- Environment variables not updating: https://github.com/open-webui/open-webui/discussions/9261

**Community Help:**
- Open WebUI Discord: https://discord.gg/5rJgQTnV4s

---

## Quick Fix Command (For Fresh Installs)

```bash
# Nuclear option: Reset everything
kubectl delete pvc data-open-webui-0 -n kubeai-system && \
kubectl delete pod open-webui-0 -n kubeai-system && \
kubectl wait --for=condition=Ready pod/open-webui-0 -n kubeai-system --timeout=120s && \
echo "✅ Open WebUI reset complete. Access at: http://localhost:3000 (after port-forward)"
```

---

**Status:** ✅ Solution documented
**Next:** Follow Option 1 or Option 2 above
**ETA:** 5 minutes (Option 1), 2 minutes (Option 2)
