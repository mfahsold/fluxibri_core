---
title: "n8n: Add Local Models to UI (Infrastructure-as-Code)"
summary: "How to use pre-configured KubeAI local models in n8n workflows via ConfigMap"
updated: 2025-11-13
---

# n8n: Add Local Models to UI (Infrastructure-as-Code)

## ✅ Recommended Approach: ConfigMap Pre-Configuration

**Credentials are pre-configured via ConfigMap** - no manual UI credential creation needed!

### How It Works

1. **ConfigMap Setup** (already deployed): `deploy/k3s/n8n-config.yaml` contains:

   ```yaml
   data:
     # Pre-configured Credentials (Infrastructure-as-Code)
     CREDENTIALS_OVERWRITE_DATA: |
       {
         "openAi": {
           "kubeai-local-models": {
             "__name": "KubeAI Local Models",
             "__description": "OpenAI-compatible endpoint for KubeAI local models (auto-configured via ConfigMap)",
             "apiKey": "not-needed-kubeai-does-not-validate",
             "baseURL": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
           }
         }
       }
   ```

2. **Update ConfigMap** (idempotent):

   ```bash
   cd deploy/k3s
   kubectl apply -f n8n-config.yaml
   kubectl rollout restart deployment/n8n -n kubeai-system
   ```

3. **Verify Credentials Appear in n8n UI**:
   - Open n8n UI (https://n8n.fluxibri.lan)
   - Navigate to **Credentials** menu (top right)
   - You should see **"KubeAI Local Models"** (OpenAI API type)
   - Click to view - Base URL should be `http://kubeai.kubeai-system.svc.cluster.local/openai/v1`

### Using Pre-Configured Credentials in Workflows

1. **Add OpenAI Chat Model Node**:
   - Open n8n UI → Create/Edit Workflow
   - Click **+** → Search **"OpenAI Chat Model"**
   - Add node to canvas

2. **Select Pre-Configured Credential**:
   - Open node settings
   - **Credential to Connect With** dropdown → Select **"KubeAI Local Models"**
   - The credential loads automatically with correct Base URL

3. **Specify Model Name**:
   - **Model** field: **Manually type** model name (e.g., `qwen2-5-7b`)
   - **Why manual?**: n8n queries OpenAI API `/v1/models` for dropdown list, but KubeAI doesn't implement this endpoint
   - **Available models**: `qwen2-5-7b`, `qwen2-5-coder-7b`, `qwen3-axera-1-7b` (default), `qwen3-axera-0-6b` (legacy)

4. **Configure Prompt**:
   - Add your prompt/message content
   - Save workflow
   - Execute to test

---

## 📋 Available Models

Check which models are deployed in your KubeAI cluster:

```bash
kubectl get models -n kubeai-system
```

**Recommended Models** (pre-configured in `deploy/k3s/kubeai-ollama-models.yaml`):

- **`qwen2-5-7b`**: Default model, balanced performance (7B parameters)
- **`qwen2-5-coder-7b`**: Specialized for coding tasks (7B parameters)
- **`qwen3-axera-1-7b`**: Axera NPU-accelerated 1.7B model (ConfigMap default via `$KUBEAI_AXERA_MODEL`)
- **`qwen3-axera-0-6b`**: Legacy 0.6B Axera tier (set `$KUBEAI_AXERA_MODEL` if you need the smaller footprint)

**Model Name Format**: Use exact names from `kubectl get models` output (column `NAME`).

---

## 🔧 Adding Additional Credentials (Manual UI Creation)

If you need to create additional credentials manually (e.g., for testing different endpoints), follow these steps:

### Method 1: OpenAI Chat Model Node (Recommended)

**Step 1: Create OpenAI Credentials**

1. Open n8n UI → **Credentials** menu (top right)
2. Click **+ Add Credential**
3. Search for **"OpenAI API"**
4. Click **Create New**

**Configure**:

```yaml
Credential Name:  My Custom Endpoint
API Key:          any-text-works  # KubeAI doesn't validate this
```

5. Click **Options** (gear icon) to show advanced settings
6. Set **Base URL**:

   ```text
   http://kubeai.kubeai-system.svc.cluster.local/openai/v1
   ```

7. **CRITICAL**: Test connection might fail (that's OK - KubeAI doesn't validate API keys)
8. Click **Save** anyway

**Step 2: Use in Workflow**

1. Add **OpenAI Chat Model** node to workflow
2. Select your custom credential from dropdown
3. Manually type model name (e.g., `qwen2-5-7b`)

---

### Method 2: Ollama Chat Model Node (Alternative)

**When to Use**: If you prefer Ollama-style configuration (less common for KubeAI).

**Step 1: Create Ollama Credentials**

1. n8n UI → **Credentials** → **+ Add Credential**
2. Search **"Ollama API"**
3. Configure:
   - **Name**: `KubeAI via Ollama`
   - **Base URL**: `http://kubeai.kubeai-system.svc.cluster.local` (no `/openai/v1` suffix)

**Step 2: Add Ollama Chat Model Node**

1. Add node to workflow
2. Select credential
3. Set **Model Name**: `qwen2-5-7b`

**Note**: This method may have compatibility issues since KubeAI uses OpenAI API format, not Ollama format.

---

### Method 3: HTTP Request Node (Advanced)

**When to Use**: For raw API calls or custom integrations not supported by OpenAI/Ollama nodes.

**Configuration**:

```json
{
  "url": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions",
  "method": "POST",
  "headers": {
    "Content-Type": "application/json",
    "Authorization": "Bearer not-needed"
  },
  "body": {
    "model": "qwen2-5-7b",
    "messages": [
      {
        "role": "user",
        "content": "Hello, how are you?"
      }
    ]
  }
}
```

**Response Format**: OpenAI-compatible JSON with `choices[0].message.content`.

---

## 🐛 Troubleshooting

### Credentials Not Appearing in n8n UI

**Symptom**: After deploying ConfigMap, credentials don't show up in n8n Credentials menu.

**Solution**:

1. **Restart n8n deployment**:

   ```bash
   kubectl rollout restart deployment/n8n -n kubeai-system
   ```

2. **Check ConfigMap applied**:

   ```bash
   kubectl get configmap n8n-config -n kubeai-system -o yaml | grep CREDENTIALS_OVERWRITE_DATA
   ```

3. **Check n8n logs for errors**:

   ```bash
   kubectl logs -f deployment/n8n -n kubeai-system | grep -i credential
   ```

### "Model not found in dropdown"

**Symptom**: n8n OpenAI Chat Model node shows empty model dropdown or error.

**Root Cause**: KubeAI doesn't implement OpenAI's `/v1/models` endpoint (used by n8n to populate dropdown).

**Solution**: **Manually type model name** in the Model field instead of selecting from dropdown.

### "Connection Failed" When Testing Credential

**Symptom**: n8n shows "Connection Failed" when clicking "Test" button in credential setup.

**Root Cause**: n8n tries to validate credential against OpenAI API, but KubeAI endpoint structure differs.

**Solution**: **Ignore the error and click "Save" anyway**. The credential will work in workflows even if test fails.

### Model Returns 404 Error

**Symptom**: Workflow execution fails with "404 Model Not Found".

**Diagnostics**:

1. **Check model deployed in KubeAI**:

   ```bash
   kubectl get models -n kubeai-system
   ```

2. **Verify model name matches exactly** (case-sensitive):
   - n8n Model field: `qwen2-5-7b`
   - KubeAI Model NAME: `qwen2-5-7b`

3. **Check model status** (should be `Ready`):

   ```bash
   kubectl get models qwen2-5-7b -n kubeai-system
   ```

4. **Test KubeAI endpoint directly**:

   ```bash
   kubectl run -it --rm debug --image=curlimages/curl --restart=Never -- \
     curl http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions \
     -H "Content-Type: application/json" \
     -d '{
       "model": "qwen2-5-7b",
       "messages": [{"role": "user", "content": "Hello"}]
     }'
   ```

**Solution**: If model exists but returns 404, model name may be incorrect. Use exact name from `kubectl get models`.

---

## 🔄 Updating Credentials via ConfigMap

To update credentials (e.g., change Base URL or add new credentials):

1. **Edit ConfigMap**:

   ```bash
   vim deploy/k3s/n8n-config.yaml
   ```

2. **Update CREDENTIALS_OVERWRITE_DATA** section:

   ```yaml
   CREDENTIALS_OVERWRITE_DATA: |
     {
       "openAi": {
         "kubeai-local-models": {
           "__name": "KubeAI Local Models",
           "__description": "OpenAI-compatible endpoint for KubeAI local models (auto-configured via ConfigMap)",
           "apiKey": "not-needed-kubeai-does-not-validate",
           "baseURL": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
         },
         "kubeai-testing": {
           "__name": "KubeAI Testing Endpoint",
           "__description": "Test endpoint for development",
           "apiKey": "test-key",
           "baseURL": "http://kubeai-test.kubeai-system.svc.cluster.local/openai/v1"
         }
       }
     }
   ```

3. **Apply and restart**:

   ```bash
   kubectl apply -f n8n-config.yaml
   kubectl rollout restart deployment/n8n -n kubeai-system
   ```

4. **Verify in n8n UI**: New credentials should appear in Credentials menu.

---

## 📚 Related Documentation

- [n8n KubeAI Endpoint Configuration](./n8n_KubeAI_Endpoint_Configuration.md) - Complete n8n + KubeAI setup guide
- [n8n Quick Start](./n8n_Local_Models_Quick_Start.md) - 30-second setup for testing
- [KubeAI Quick Reference](../deploy/KubeAI_Quick_Reference.md) - KubeAI commands and troubleshooting
- [n8n Official Docs: Credentials Environment Variables](https://docs.n8n.io/hosting/configuration/environment-variables/credentials/) - Official documentation for `CREDENTIALS_OVERWRITE_DATA`

---

## ✅ Summary

**Recommended Workflow**:

1. ✅ Credentials pre-configured via ConfigMap (`CREDENTIALS_OVERWRITE_DATA`)
2. ✅ Deploy ConfigMap: `kubectl apply -f deploy/k3s/n8n-config.yaml`
3. ✅ Restart n8n: `kubectl rollout restart deployment/n8n -n kubeai-system`
4. ✅ Credentials auto-populate in n8n UI (no manual credential creation)
5. ✅ Use "KubeAI Local Models" credential in OpenAI Chat Model nodes
6. ✅ Manually type model names (dropdown won't work - expected)

**Why Infrastructure-as-Code Approach is Better**:

- ✅ **Version-controlled**: Credentials tracked in git (values can be masked if sensitive)
- ✅ **Repeatable**: Idempotent deployment (`kubectl apply` can run multiple times)
- ✅ **Team consistency**: All developers/deployments use same credentials
- ✅ **No manual UI clicking**: Faster onboarding for new team members
- ✅ **Easier rollback**: `git revert` + `kubectl apply` to restore previous config

**Manual UI Credential Creation**: Use only for testing/temporary credentials. Production credentials should always be in ConfigMap.
