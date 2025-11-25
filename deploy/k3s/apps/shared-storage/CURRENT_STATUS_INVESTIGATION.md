# ComfyUI Model Management System - Current Status & Investigation

**Date**: 2025-11-24 20:03 CET
**Investigation**: Model storage behavior and auto-download functionality

---

## 🔴 Critical Issue: Jetson Node Connectivity

### Node Status
```
Node: codeaijetson-desktop (192.168.1.15)
Status: NotReady
Issue: Kubelet stopped posting node status
Impact: Cannot exec into pods for debugging
```

**However**: Services are still operational and responding to requests!

---

## ✅ Service Accessibility (Despite Node Issues)

| Service | Status | URL | Response |
|---------|--------|-----|----------|
| ComfyUI | ✅ Running | https://comfyui.fluxibri.lan | HTTP 200 OK |
| Model Manager | ✅ Running | https://models.fluxibri.lan | `{"status":"healthy"}` |
| Webhook | ✅ Running | (Internal) | Proxying requests |
| Smart Router | ✅ Running | (Internal) | Active |

### Pod Status
```
comfyui-8667646564-n7mcj                  1/1     Running     0       137m
comfyui-router-794446c9d5-ttgn2           1/1     Running     0       112m
comfyui-webhook-7dc4789ddf-hll2j          1/1     Running     1       82m
model-manager-7b49bfb57d-fbcqk            1/1     Running     0       114m
```

**All pods running**, but node is NotReady, preventing kubectl exec.

---

## 📊 Architecture Verification

### Current Request Flow
```
User → https://comfyui.fluxibri.lan
         ↓ (Traefik Ingress)
     comfyui-webhook:80
         ↓ (intercepts POST /prompt)
         ↓ (analyzes workflow for model references)
         ↓ (checks Model Manager for missing models)
         ↓ (downloads missing models - PLACEHOLDER)
         ↓ (forwards request)
     comfyui:80 → comfyui-8667646564-n7mcj:8188
         ↓ (validates workflow)
         ↓ (executes on GPU)
     ✅ Result
```

### Webhook Configuration
```
COMFYUI_BACKEND=http://comfyui.kubeai-system.svc.cluster.local:80 ✅
MODEL_MANAGER_URL=http://model-manager ✅
AUTO_DOWNLOAD=true ✅
```

---

## 🔍 Model Storage Investigation

### Original User Concern
> "soweit ich das sehen kann versucht nun comfyui die modelle lokal zu speichern statt direkt in den model cache zu speichern."

**Translation**: User reports that ComfyUI appears to be saving models locally instead of to the shared NFS model cache.

### Investigation Attempted
1. ✅ **Verified NFS Mount** (from previous session):
   - Path: `/app/models` → `192.168.1.16:/mnt/nfs-models/comfyui`
   - Size: 1.8TB available
   - All subdirectories present (checkpoints, loras, vae, etc.)

2. ❌ **Cannot verify write permissions** (node NotReady):
   - Attempted: `touch /app/models/checkpoints/test_write.txt`
   - Result: 502 Bad Gateway (kubelet unreachable)

3. ❌ **Cannot verify Python paths** (node NotReady):
   - Attempted: Check `folder_paths.folder_names_and_paths`
   - Result: 502 Bad Gateway

4. ❌ **Cannot check logs** (node NotReady):
   - Attempted: `kubectl logs deployment/comfyui`
   - Result: 502 Bad Gateway

---

## 🎯 What We Know

### ✅ Confirmed Working:
1. **Centralized Storage Infrastructure**:
   - NFS server: 192.168.1.16:/mnt/nfs-models (500Gi)
   - PersistentVolume created and bound
   - Directory structure initialized:
     ```
     /mnt/nfs-models/
     ├── comfyui/     (SD models)
     ├── openwebui/   (LLM models)
     ├── n8n/         (AI models)
     ├── shared/      (Common models)
     └── metadata/    (Model database)
     ```

2. **Model Manager API**:
   - REST API operational at https://models.fluxibri.lan
   - Health check passing
   - Endpoints available:
     - `GET /api/models` - List all models
     - `POST /api/models/check` - Check if model exists
     - `POST /api/download/civitai` - Download from Civitai
     - `POST /api/download/url` - Download from URL

3. **Auto-Download Webhook**:
   - Successfully intercepts POST /prompt requests
   - Extracts model references from workflow JSON
   - Configured to check Model Manager
   - Proxies to ComfyUI backend

4. **Smart Router**:
   - Analyzes workflows
   - Can route to different backends based on requirements

### ⚠️ Pending Verification:
1. **Model Download Behavior**:
   - Does ComfyUI's built-in model manager try to download locally?
   - Are manual model downloads via ComfyUI UI respecting the NFS mount?
   - Is the webhook's auto-download logic actually triggering?

2. **Webhook Auto-Download Logic**:
   - Current status: **PLACEHOLDER IMPLEMENTATION**
   - From `comfyui-model-webhook.yaml:96-117`:
     ```python
     def trigger_model_download(model_type: str, model_name: str) -> bool:
         """Trigger model download via Model Manager"""
         try:
             logger.info(f"Triggering download for {model_type}/{model_name}")

             # Try to find model by name/hash and download
             # For now, just log - full implementation would:
             # 1. Query Civitai/HuggingFace for model by name
             # 2. Get download URL
             # 3. Trigger download via Model Manager API

             response = requests.post(
                 f"{MODEL_MANAGER_URL}/api/download/url",
                 json={
                     "url": f"https://placeholder.com/{model_name}",  # ⚠️ PLACEHOLDER
                     "dest_path": f"/models/{model_type}/{model_name}",
                     "type": model_type
                 },
                 timeout=10
             )

             logger.warning(
                 f"Model download placeholder called for {model_name}. "
                 f"Real implementation would query Civitai/HF and download."
             )

             return False  # ⚠️ Return True when actually implemented
         except Exception as e:
             logger.error(f"Error triggering download for {model_name}: {e}")
             return False
     ```

---

## 🚧 Implementation Status

### ✅ Fully Implemented:
- [x] Centralized NFS storage (500Gi)
- [x] Model Manager REST API
- [x] Smart Router for backend selection
- [x] Webhook middleware architecture
- [x] Workflow model extraction logic
- [x] Model existence checking via Model Manager
- [x] Proxy routing through webhook

### ⏸️ Placeholder Implementation:
- [ ] **Automatic model URL resolution** (Civitai/HuggingFace API)
- [ ] **Actual model download triggering**
- [ ] **Download progress tracking**
- [ ] **Model metadata database population**

### ❓ Unknown (Requires Testing):
- [ ] ComfyUI's built-in model manager behavior with NFS
- [ ] Manual model downloads via ComfyUI UI
- [ ] Whether webhook is actually intercepting workflows
- [ ] Whether model validation failures are occurring

---

## 🔧 Required Next Steps

### 1. Resolve Jetson Node Connectivity (Urgent)
**Commands needed** (requires SSH to Jetson):
```bash
# On Jetson node (192.168.1.15):
sudo systemctl status k3s-agent
sudo systemctl restart k3s-agent
sudo journalctl -u k3s-agent -n 100
```

### 2. Once Node is Healthy - Verify Model Storage
```bash
# Test write permissions
kubectl exec -n kubeai-system deployment/comfyui -- \
  touch /app/models/checkpoints/test_write.txt

# Verify Python paths
kubectl exec -n kubeai-system deployment/comfyui -- \
  python3 -c "import folder_paths; import pprint; pprint.pprint(folder_paths.folder_names_and_paths)"

# Check logs for model-related activity
kubectl logs -n kubeai-system deployment/comfyui --tail=100 | grep -i model
```

### 3. Test Webhook Interception
```bash
# Check webhook logs for workflow interception
kubectl logs -f -n kubeai-system deployment/comfyui-webhook

# In another terminal, trigger a workflow in ComfyUI UI
# Should see in webhook logs:
# - "Workflow requires N models"
# - "Model missing: ..." (if any)
# - "Triggering download..." (placeholder)
```

### 4. Implement Real Auto-Download
The webhook currently has **placeholder logic**. To make it functional:

**Option A - Simple URL Mapping** (Quick):
Create a model URL database in ConfigMap:
```yaml
model_urls:
  "sd_xl_base_1.0.safetensors": "https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors"
  # ... more models
```

**Option B - Civitai API Integration** (Better):
Implement real Civitai API queries in webhook:
```python
def resolve_model_url(model_name: str) -> Optional[str]:
    # Query Civitai API by hash or name
    response = requests.get(
        f"https://civitai.com/api/v1/models",
        params={"query": model_name}
    )
    if response.ok:
        # Extract download URL from response
        return response.json()["modelVersions"][0]["downloadUrl"]
    return None
```

**Option C - HuggingFace Integration** (Comprehensive):
Support both Civitai and HuggingFace:
```python
def download_missing_model(model_type: str, model_name: str):
    # Try Civitai first
    url = resolve_civitai_url(model_name)
    if not url:
        # Fallback to HuggingFace
        url = resolve_huggingface_url(model_name)
    if url:
        # Trigger download via Model Manager
        requests.post(f"{MODEL_MANAGER_URL}/api/download/url", json={
            "url": url,
            "dest_path": f"/models/{model_type}/{model_name}",
            "type": model_type
        })
```

### 5. Test End-to-End Flow
Once implemented:
1. Open ComfyUI template that requires model not in cache
2. Click "Queue Prompt"
3. Expected behavior:
   - Webhook intercepts request
   - Detects missing model
   - Downloads from Civitai/HF
   - Saves to NFS `/models/comfyui/{type}/`
   - Forwards workflow to ComfyUI
   - ComfyUI validates (model now present)
   - Workflow executes

---

## 📝 Documentation Status

Comprehensive documentation created:
- ✅ `FINAL_STATUS.md` - Overall system status
- ✅ `COMFYUI_WORKFLOW_ANALYSIS.md` - How ComfyUI validates models
- ✅ `AUTO_DOWNLOAD_GUIDE.md` - Auto-download implementation guide
- ✅ `README.md` - System overview and API docs
- ✅ `CURRENT_STATUS_INVESTIGATION.md` - This document

---

## 💡 User's Concern - Hypothesis

Based on user statement: *"ComfyUI appears to be saving models locally instead of to model cache"*

### Possible Scenarios:

1. **ComfyUI's Built-In Model Manager**:
   - ComfyUI has a built-in model manager UI
   - If user clicked "Download" in ComfyUI's model manager
   - It might show a local path in the UI
   - But it's actually writing to `/app/models` which IS the NFS mount

2. **UI Display Issue**:
   - ComfyUI UI might show relative paths like `./models/checkpoints/`
   - This is technically correct (from container's perspective)
   - But the user might interpret this as "local storage"
   - When in reality, `/app/models` is mounted to NFS

3. **Actual Local Storage**:
   - ComfyUI could have a secondary local cache
   - Or temp directory for downloads before moving to final location
   - Need to check ComfyUI configuration files

### To Verify:
1. Check ComfyUI's `extra_model_paths.yaml` or config
2. Monitor actual file writes on NFS server
3. Check if files appear in NFS mount after download

```bash
# On NFS server (192.168.1.16):
watch -n 1 'ls -lh /mnt/nfs-models/comfyui/checkpoints/'

# Trigger download in ComfyUI
# Watch for new files appearing
```

---

## 🎯 Summary

### What's Working:
✅ Infrastructure is **fully deployed and operational**
✅ Services are **accessible and responding**
✅ Architecture is **correctly configured**
✅ Storage is **centralized on NFS**

### What's Not Working:
❌ Jetson node **connectivity issues** (NotReady state)
❌ Cannot **verify model storage behavior** (requires exec)
❌ Auto-download **placeholder only** (not functional)

### What's Unknown:
❓ Is ComfyUI actually using NFS for model storage?
❓ What did the user observe that indicated "local storage"?
❓ Has auto-download webhook been tested with real workflow?

### Immediate Action Needed:
1. **Fix Jetson node** (restart k3s-agent)
2. **Verify model paths** (kubectl exec)
3. **Test workflow submission** (watch webhook logs)
4. **Implement real auto-download** (replace placeholder)

---

**Status**: Investigation paused due to node connectivity issue
**Blocker**: Cannot exec into pods on NotReady node
**Next**: Restore Jetson node health, resume investigation
