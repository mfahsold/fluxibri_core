# Model Storage Investigation - Summary Report

**Date**: 2025-11-24 20:05 CET
**Status**: Investigation paused due to Jetson node connectivity issue

---

## 🎯 User's Original Concern

> "soweit ich das sehen kann versucht nun comfyui die modelle lokal zu speichern statt direkt in den model cache zu speichern."

**Translation**: User observed that ComfyUI appears to be saving models locally instead of to the shared NFS model cache.

---

## 🔍 Investigation Findings

### ✅ What's Working

1. **All Services Accessible**
   - ComfyUI: https://comfyui.fluxibri.lan ✅ HTTP 200
   - Model Manager: https://models.fluxibri.lan ✅ Healthy
   - Webhook: Proxying requests ✅ Active

2. **Infrastructure Deployed**
   - NFS storage: 192.168.1.16:/mnt/nfs-models (500Gi)
   - PersistentVolume: Bound and mounted
   - Directory structure: Initialized
   - All pods: Running (despite node issue)

3. **Request Flow Configured**
   ```
   User → Ingress → Webhook → ComfyUI
   ```
   - Webhook intercepting requests ✅
   - Proxying to ComfyUI backend ✅
   - Health checks passing ✅

4. **Webhook Activity** (from logs)
   - Health checks: Working
   - API proxying: GET /api/prompt, /api/history, /api/queue
   - Backend connection: http://comfyui.kubeai-system.svc.cluster.local:80 ✅

### ⚠️ Issues Found

1. **Jetson Node NotReady** (CRITICAL)
   - Node: codeaijetson-desktop (192.168.1.15)
   - Status: NotReady (kubelet stopped posting status)
   - Impact: Cannot exec into pods for debugging
   - **Fix**: Restart k3s-agent on Jetson

2. **WebSocket Connections Failing**
   - Webhook logs show: `GET /ws?clientId=... HTTP/1.1 400`
   - Cause: Flask doesn't support WebSocket proxying by default
   - Impact: ComfyUI real-time updates may not work
   - **Fix**: Add WebSocket support to webhook proxy

3. **No Workflow Submissions Logged**
   - No POST /prompt requests in webhook logs
   - Auto-download logic hasn't been tested yet
   - Cannot verify if model detection is working

4. **Auto-Download is Placeholder**
   - Webhook detects missing models ✅
   - But download logic is placeholder only
   - Returns fake URL: `https://placeholder.com/{model_name}`
   - **Fix**: Implement Civitai/HuggingFace API integration

### ❓ Unverified (Due to Node Issue)

- Model write permissions on NFS
- ComfyUI Python folder_paths configuration
- Actual model download behavior
- Whether models are being saved to NFS or elsewhere

---

## 🚨 Blocking Issues

### 1. Jetson Node Health
**Priority**: URGENT
**Impact**: Blocks all debugging efforts

**Fix Commands**:
```bash
ssh 192.168.1.15
sudo systemctl restart k3s-agent
kubectl get nodes -w  # Wait for Ready
```

### 2. WebSocket Proxy Support
**Priority**: HIGH
**Impact**: ComfyUI real-time features broken

The current webhook uses Flask's `requests` library which doesn't support WebSocket upgrades.

**Fix**: Update webhook to handle WebSocket connections

---

## 📋 Next Steps (Priority Order)

### 1. Fix Jetson Node (URGENT)
```bash
# SSH to Jetson
ssh 192.168.1.15

# Check status
sudo systemctl status k3s-agent
sudo journalctl -u k3s-agent -n 50

# Restart
sudo systemctl restart k3s-agent

# Verify
kubectl get nodes -w
```

### 2. Verify Model Storage
Once node is healthy:
```bash
# Test write
kubectl exec -n kubeai-system deployment/comfyui -- \
  touch /app/models/checkpoints/test.txt

# Check paths
kubectl exec -n kubeai-system deployment/comfyui -- \
  python3 -c "import folder_paths; print(folder_paths.folder_names_and_paths)"

# List models
kubectl exec -n kubeai-system deployment/comfyui -- \
  ls -lh /app/models/checkpoints/
```

### 3. Fix WebSocket Proxying
Options:
- A) Use nginx/traefik instead of Flask webhook
- B) Add WebSocket support to Flask using `flask-socketio`
- C) Configure webhook to only intercept POST /prompt, let WebSocket through

**Recommended**: Option C (simplest)
- Route WebSocket directly to ComfyUI service
- Keep webhook only for POST /prompt

### 4. Test Workflow Submission
```bash
# Terminal 1: Watch webhook logs
kubectl logs -f -n kubeai-system deployment/comfyui-webhook

# Terminal 2: Submit workflow via ComfyUI UI
# Go to https://comfyui.fluxibri.lan
# Load template
# Click "Queue Prompt"

# Expected in logs:
# INFO: Workflow requires X models
# INFO: Model missing: ... (if any)
```

### 5. Verify on NFS Server
```bash
ssh 192.168.1.16
ls -lh /mnt/nfs-models/comfyui/checkpoints/
df -h /mnt/nfs-models
```

### 6. Implement Real Auto-Download (Optional)
Replace placeholder with actual Civitai/HuggingFace integration.

---

## 🤔 Hypothesis: User's Observation

### What User Might Have Seen

**Scenario A**: ComfyUI UI shows relative paths
- ComfyUI shows: `./models/checkpoints/model.safetensors`
- User interprets as "local storage"
- Reality: `/app/models` IS the NFS mount

**Scenario B**: ComfyUI downloads to temp first
- Downloads to `/tmp/` first
- Then moves to `/app/models/`
- User saw temp path in progress UI

**Scenario C**: Actual issue
- ComfyUI has additional config pointing to local storage
- Need to check `extra_model_paths.yaml`

### To Confirm

1. **Check ComfyUI config**:
   ```bash
   kubectl exec deployment/comfyui -- cat /app/extra_model_paths.yaml
   kubectl exec deployment/comfyui -- env | grep MODEL
   ```

2. **Monitor actual download**:
   - Download model via ComfyUI UI
   - Watch logs: `kubectl logs -f deployment/comfyui`
   - Check NFS: `ssh 192.168.1.16 "ls -lht /mnt/nfs-models/comfyui/checkpoints/"`

3. **Ask user for screenshot**:
   - What screen showed "local storage"?
   - Model Manager? Settings? Logs?

---

## 📊 System Architecture Recap

### Current Setup
```
┌─────────────────────────────────────────────────┐
│ User Browser                                    │
└────────────────┬────────────────────────────────┘
                 ↓ HTTPS
┌─────────────────────────────────────────────────┐
│ Traefik Ingress (comfyui.fluxibri.lan)         │
└────────────────┬────────────────────────────────┘
                 ↓ HTTP
┌─────────────────────────────────────────────────┐
│ ComfyUI Webhook (Flask)                         │
│ - Intercepts POST /prompt                       │
│ - Extracts model references                     │
│ - Checks Model Manager                          │
│ - Downloads missing models (PLACEHOLDER)        │
│ - Proxies all requests to ComfyUI               │
│ ⚠️  WebSocket proxy broken (400 errors)         │
└────────────────┬────────────────────────────────┘
                 ↓ HTTP
┌─────────────────────────────────────────────────┐
│ ComfyUI Service (port 80)                       │
└────────────────┬────────────────────────────────┘
                 ↓
┌─────────────────────────────────────────────────┐
│ ComfyUI Pod (codeaijetson-desktop)              │
│ - GPU: NVIDIA Jetson Orin (7.6GB VRAM)          │
│ - Container port: 8188                          │
│ - Mount: /app/models → NFS                      │
└────────────────┬────────────────────────────────┘
                 ↓
┌─────────────────────────────────────────────────┐
│ NFS Storage (192.168.1.16:/mnt/nfs-models)      │
│ - Size: 500Gi (1.8TB available)                 │
│ - Structure: comfyui/checkpoints/, loras/, ...  │
└─────────────────────────────────────────────────┘
```

### Model Manager (Parallel Service)
```
┌─────────────────────────────────────────────────┐
│ Model Manager API (models.fluxibri.lan)         │
│ - GET /api/models (list all)                    │
│ - POST /api/models/check (check existence)      │
│ - POST /api/download/civitai (download)         │
│ - POST /api/download/url (download from URL)    │
│ - Mount: /models → NFS (same as ComfyUI)        │
└─────────────────────────────────────────────────┘
```

---

## 📈 Progress Summary

### Phase 1: Infrastructure ✅ COMPLETE
- [x] NFS storage setup
- [x] PersistentVolume/Claim
- [x] Directory structure
- [x] Model Manager deployment
- [x] Smart Router deployment

### Phase 2: Integration ✅ MOSTLY COMPLETE
- [x] Webhook middleware deployment
- [x] Ingress routing through webhook
- [x] Backend connectivity
- [x] Model extraction logic
- [x] Model Manager integration
- [ ] WebSocket proxying (BROKEN)

### Phase 3: Auto-Download ⏸️ PLACEHOLDER
- [x] Workflow analysis ✅
- [x] Model detection ✅
- [ ] Model URL resolution ⏸️ (placeholder)
- [ ] Actual downloading ⏸️ (placeholder)
- [ ] Progress tracking ❌ (not implemented)

### Phase 4: Verification ❌ BLOCKED
- [ ] Model storage behavior (blocked by node issue)
- [ ] Write permissions (blocked by node issue)
- [ ] End-to-end flow (not tested)
- [ ] User acceptance (pending)

---

## 🎯 Definition of Done

### Minimum Viable Product (MVP)
- [x] ComfyUI accessible with GPU
- [x] Centralized model storage
- [x] Model Manager API
- [ ] ✅ Model storage verified (blocked)
- [ ] WebSocket connections working
- [ ] One successful workflow execution

### Full Feature Set
- [ ] Auto-download from Civitai
- [ ] Auto-download from HuggingFace
- [ ] Model metadata database
- [ ] Download progress UI
- [ ] Multi-backend routing (Jetson/AMD)

---

## 🔑 Key Takeaways

1. **Infrastructure is solid**: All services deployed and running
2. **Node health is critical**: Jetson node needs immediate attention
3. **WebSocket proxy broken**: Needs fixing for full ComfyUI functionality
4. **Auto-download is placeholder**: Works for detection, not for downloading
5. **Storage unverified**: Cannot confirm model storage behavior yet

---

## 📞 Action Required from User

1. **Fix Jetson node** (run commands in NEXT_STEPS.md)
2. **Clarify observation**: What indicated "local storage"?
3. **Test workflow**: Submit a workflow to trigger auto-download logic
4. **Check NFS server**: Verify if models exist on NFS

---

**Documents Created**:
- ✅ CURRENT_STATUS_INVESTIGATION.md (full investigation details)
- ✅ NEXT_STEPS.md (action plan with commands)
- ✅ QUICK_REFERENCE.md (quick status check)
- ✅ INVESTIGATION_SUMMARY.md (this document)

**Status**: Ready to resume once Jetson node is healthy
**Blocker**: Node connectivity preventing verification
**Next**: Fix node → Verify storage → Test workflow → Fix WebSocket
