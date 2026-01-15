---
title: "ComfyUI Model Management - Quick Reference"
updated: 2026-01-09
---

# ComfyUI Model Management - Quick Reference

## 🚨 Current Issue

**Jetson Node NotReady**: Cannot debug model storage behavior

### Fix Now:
```bash
ssh <CLUSTER_NODE_IP>
sudo systemctl restart k3s-agent
kubectl get nodes -w  # Wait for Ready
```

---

## 📍 Service Status

| Service | URL | Status |
|---------|-----|--------|
| ComfyUI | https://comfyui.fluxibri.lan | ✅ Accessible |
| Model Manager | https://models.fluxibri.lan | ✅ Healthy |
| Webhook | (Internal) | ✅ Running |

**All services operational** despite node issue!

---

## 🗂️ Storage Architecture

```
NFS Server: <NFS_SERVER_IP>:/mnt/nfs-models (500Gi)
    ↓ (mounted in all pods)
/app/models/
├── checkpoints/    # Stable Diffusion models
├── loras/          # LoRA models
├── vae/            # VAE models
├── controlnet/     # ControlNet models
└── ...
```

---

## 🔄 Request Flow

```
User → comfyui.fluxibri.lan
  ↓
Webhook (intercepts POST /prompt)
  ↓ (analyzes workflow)
  ↓ (checks for missing models)
  ↓ (downloads models - PLACEHOLDER)
  ↓
ComfyUI (validates & executes)
```

---

## 🛠️ Common Commands

### Check Service Health
```bash
kubectl get pods -n kubeai-system | grep -E "comfyui|model"
curl -k https://comfyui.fluxibri.lan
curl -k https://models.fluxibri.lan/health
```

### View Logs
```bash
kubectl logs -f -n kubeai-system deployment/comfyui
kubectl logs -f -n kubeai-system deployment/comfyui-webhook
kubectl logs -f -n kubeai-system deployment/model-manager
```

### Check Model Storage (when node is healthy)
```bash
kubectl exec -n kubeai-system deployment/comfyui -- \
  ls -lh /app/models/checkpoints/
```

### Test Model Manager API
```bash
# List models
curl -k https://models.fluxibri.lan/api/models

# Check if model exists
curl -X POST -k https://models.fluxibri.lan/api/models/check \
  -H "Content-Type: application/json" \
  -d '{"model_name": "sd_xl_base_1.0.safetensors"}'
```

---

## ⚠️ Known Status

### ✅ Working:
- ComfyUI GPU access (Jetson Orin, 7.6GB VRAM)
- Centralized NFS storage (500Gi)
- Model Manager REST API
- Webhook request interception
- Smart Router

### ⏸️ Placeholder:
- Auto-download model URL resolution
- Actual model downloading
- Download progress tracking

### ❓ Unknown (Node Issue):
- Model write permissions
- ComfyUI model paths
- Actual download behavior

---

## 📚 Documentation

- **CURRENT_STATUS_INVESTIGATION.md** - Full investigation details
- **NEXT_STEPS.md** - Action plan and commands
- **FINAL_STATUS.md** - System overview
- **AUTO_DOWNLOAD_GUIDE.md** - Implementation guide
- **COMFYUI_WORKFLOW_ANALYSIS.md** - Technical analysis

---

## 🎯 Immediate TODO

1. ✅ Services are running
2. ⏳ Fix Jetson node (restart k3s-agent)
3. ⏳ Verify model storage
4. ⏳ Test webhook flow
5. ⏳ Implement real auto-download (optional)

---

**Last Updated**: 2025-11-24 20:05 CET
**Blocker**: Jetson node connectivity
**Action Required**: Restart k3s-agent on <CLUSTER_NODE_IP>
