# Next Steps - Model Storage Investigation & Fix

## 🔴 URGENT: Fix Jetson Node Connectivity

The Jetson node (codeaijetson-desktop) is in NotReady state, preventing debugging.

### Commands to run on Jetson (192.168.1.15):

```bash
# SSH to Jetson
ssh 192.168.1.15

# Check k3s-agent status
sudo systemctl status k3s-agent

# View recent logs
sudo journalctl -u k3s-agent -n 100 --no-pager

# Restart if needed
sudo systemctl restart k3s-agent

# Verify node comes back
kubectl get nodes -w
```

**Expected**: Node should transition from NotReady → Ready within 1-2 minutes

---

## ✅ Verify Model Storage (After Node is Healthy)

### 1. Test Write Permissions on NFS Mount
```bash
kubectl exec -n kubeai-system deployment/comfyui -- \
  touch /app/models/checkpoints/test_write.txt

kubectl exec -n kubeai-system deployment/comfyui -- \
  ls -la /app/models/checkpoints/test_write.txt

kubectl exec -n kubeai-system deployment/comfyui -- \
  rm /app/models/checkpoints/test_write.txt
```

**Expected**: File creates successfully (no permission errors)

### 2. Verify ComfyUI Model Paths
```bash
kubectl exec -n kubeai-system deployment/comfyui -- \
  python3 -c "import folder_paths; import pprint; pprint.pprint(folder_paths.folder_names_and_paths)"
```

**Expected**: All paths should show `/app/models/*` (which is the NFS mount)

### 3. Check Current Models
```bash
kubectl exec -n kubeai-system deployment/comfyui -- \
  ls -lh /app/models/checkpoints/

kubectl exec -n kubeai-system deployment/comfyui -- \
  ls -lh /app/models/loras/
```

**Expected**: Should show any models currently in NFS storage

---

## 🧪 Test Webhook Auto-Download Flow

### 1. Monitor Webhook Logs
In one terminal:
```bash
kubectl logs -f -n kubeai-system deployment/comfyui-webhook
```

### 2. Submit Test Workflow via ComfyUI UI
1. Open https://comfyui.fluxibri.lan
2. Load any workflow (or create simple one)
3. Click "Queue Prompt"

### 3. Expected Webhook Log Output
```
INFO: Workflow requires X models
INFO: Model missing: checkpoints/some_model.safetensors (if missing)
WARNING: Model download placeholder called for some_model.safetensors
INFO: Forwarding workflow to ComfyUI
```

**Current Status**: Webhook will detect missing models but won't download them (placeholder implementation)

---

## 🔧 Verify Model Storage from NFS Server

### Commands to run on NFS server (192.168.1.16):

```bash
# SSH to NFS server
ssh 192.168.1.16

# Check storage usage
df -h /mnt/nfs-models

# List ComfyUI models
ls -lh /mnt/nfs-models/comfyui/checkpoints/
ls -lh /mnt/nfs-models/comfyui/loras/

# Watch for new files (run before downloading model)
watch -n 1 'ls -lht /mnt/nfs-models/comfyui/checkpoints/ | head -10'
```

Then try downloading a model via ComfyUI UI and watch if files appear on NFS.

---

## 🎯 Diagnose User's Concern

User reported: *"ComfyUI appears to be saving models locally instead of to model cache"*

### To Investigate:

#### A. Check if ComfyUI Has Additional Model Paths
```bash
kubectl exec -n kubeai-system deployment/comfyui -- \
  cat /app/extra_model_paths.yaml 2>/dev/null || echo "No extra_model_paths.yaml"

kubectl exec -n kubeai-system deployment/comfyui -- \
  env | grep -i model
```

#### B. Check ComfyUI Logs During Model Download
```bash
# In terminal 1 - watch logs
kubectl logs -f -n kubeai-system deployment/comfyui

# In terminal 2 - trigger model download via ComfyUI UI
# Model Manager → Download Model
```

Look for paths in logs showing where ComfyUI is saving files.

#### C. Check for Temp/Cache Directories
```bash
kubectl exec -n kubeai-system deployment/comfyui -- \
  find /app -type d -name "*cache*" -o -name "*temp*" -o -name "*download*" 2>/dev/null

kubectl exec -n kubeai-system deployment/comfyui -- \
  df -h | grep -E "Mounted on|/app"
```

---

## 🚀 Implement Real Auto-Download (Optional)

The webhook currently has placeholder logic for downloading models. To make it functional:

### Option 1: Simple Model URL Database (Quick)

Edit `comfyui-model-webhook.yaml` ConfigMap:

```yaml
data:
  model_urls.json: |
    {
      "sd_xl_base_1.0.safetensors": {
        "url": "https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors",
        "size_gb": 6.94,
        "type": "checkpoint"
      },
      "sd_xl_refiner_1.0.safetensors": {
        "url": "https://huggingface.co/stabilityai/stable-diffusion-xl-refiner-1.0/resolve/main/sd_xl_refiner_1.0.safetensors",
        "size_gb": 6.08,
        "type": "checkpoint"
      }
    }
```

Update webhook code to load this database and use real URLs.

### Option 2: Civitai API Integration (Better)

Modify webhook's `trigger_model_download()` function:

```python
def resolve_civitai_url(model_name: str) -> Optional[str]:
    """Query Civitai API to find model download URL"""
    try:
        # Parse hash from filename if present
        hash_match = re.search(r'[A-Fa-f0-9]{10,}', model_name)

        if hash_match:
            # Query by hash
            response = requests.get(
                f"https://civitai.com/api/v1/model-versions/by-hash/{hash_match.group()}"
            )
        else:
            # Query by name
            response = requests.get(
                "https://civitai.com/api/v1/models",
                params={"query": model_name.replace('.safetensors', '')}
            )

        if response.ok:
            data = response.json()
            # Extract download URL from response
            return data.get("downloadUrl")
    except Exception as e:
        logger.error(f"Error querying Civitai for {model_name}: {e}")

    return None
```

Apply updated webhook:
```bash
kubectl apply -f comfyui-model-webhook.yaml
kubectl rollout restart deployment/comfyui-webhook -n kubeai-system
```

---

## 📊 Expected System Behavior

### Current State:
```
✅ Infrastructure deployed
✅ Services running and accessible
✅ NFS storage mounted
✅ Webhook intercepting requests
⚠️  Auto-download is placeholder only
❓ Model storage behavior unverified (node issue)
```

### After Fixes:
```
✅ Jetson node healthy
✅ Model paths verified
✅ Write permissions confirmed
✅ Webhook logging workflow analysis
🎯 Auto-download functional (if implemented)
```

---

## 🎬 Action Plan Summary

1. **Fix Jetson node** (URGENT - blocks all debugging)
   ```bash
   ssh 192.168.1.15
   sudo systemctl restart k3s-agent
   ```

2. **Verify model storage** (once node is healthy)
   ```bash
   kubectl exec ... touch /app/models/checkpoints/test.txt
   kubectl exec ... python3 -c "import folder_paths; ..."
   ```

3. **Test webhook interception**
   ```bash
   kubectl logs -f deployment/comfyui-webhook
   # Submit workflow in UI
   ```

4. **Verify NFS storage from server side**
   ```bash
   ssh 192.168.1.16
   ls -lh /mnt/nfs-models/comfyui/checkpoints/
   ```

5. **Implement real auto-download** (optional but recommended)
   - Edit webhook ConfigMap
   - Add Civitai/HuggingFace API integration
   - Apply and test

---

## 📝 Questions to Answer

1. ❓ **What did user see that indicated "local storage"?**
   - Screenshot would be helpful
   - Which UI screen showed this?
   - ComfyUI model manager? Workflow editor? Logs?

2. ❓ **Has any model been downloaded yet?**
   - Via ComfyUI UI?
   - Via webhook?
   - Manually uploaded?

3. ❓ **What is the actual end goal?**
   - Fully automatic downloads when opening templates?
   - Manual approval for downloads?
   - Pre-populate specific models?

---

**Status**: Ready to continue once Jetson node is healthy
**Blocker**: Node connectivity prevents debugging
**Next**: Restore node, verify storage, test webhook
