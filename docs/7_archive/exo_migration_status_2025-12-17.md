---
title: "Exo Migration Status"
summary: Current status of migration from KubeAI to Exo distributed inference
updated: 2025-12-17
status: IN_PROGRESS
---

# Exo Migration Status

## Overview

Migration from KubeAI to Exo distributed inference engine as part of the v2 stack modernization.

## Current Status: Building Exo Container Image

### ✅ Completed

1. **LanceDB Retrieval Backend**
   - ✅ Adapter implemented in `pkg/retriever/lancedb/retriever.go`
   - ✅ Backend interface complete (Name, Search, Embed, HealthCheck)
   - ✅ Integration into retriever service (`CTX_STORE=lancedb`)
   - ⚠️  Vector search stubbed (pending lancedb-go SDK maturity)
   - 📁 Files:
     - `pkg/retriever/lancedb/retriever.go`
     - `pkg/retriever/service.go:577-579` (lancedb case)

2. **Shared Storage Setup**
   - ✅ `shared-models-cache` PVC created (100Gi, local-path)
   - ✅ Model storage initialization job deployed
   - 📁 Files:
     - `/tmp/shared-models-cache-pvc.yaml`
     - `deploy/k3s/apps/shared-storage/model-storage-setup.yaml`

3. **Exo Source Analysis**
   - ✅ Repository cloned to `/tmp/exo-build/`
   - ✅ Dependencies analyzed (`setup.py`)
   - ✅ Dockerfile created with multi-arch support
   - 📁 Files:
     - `/tmp/exo-build/Dockerfile`

### 🚧 In Progress

1. **Exo Docker Image Build**
   - 🔄 Building multi-arch image (ARM64 + AMD64)
   - 🔄 Base: Python 3.12-slim
   - 🔄 Inference engine: Tinygrad (universal)
   - 📦 Target: `192.168.1.12:5000/exo:latest`

### ⏳ Pending

1. **Exo Deployment**
   - Deploy DaemonSet to all nodes
   - Configure UDP discovery
   - Expose ChatGPT-compatible API

2. **Integration Testing**
   - Test cluster discovery
   - Verify model distribution
   - Test OpenAI API compatibility

3. **Open WebUI Migration**
   - Switch from KubeAI to Exo backend
   - Update API endpoints
   - Test chat functionality

## Architecture

### Before (KubeAI)
```
Open WebUI → KubeAI Operator → Model Pods (Ollama/vLLM)
                                 ↓
                           Single-node inference
```

### After (Exo)
```
Open WebUI → Exo API (port 80) → Exo DaemonSet (all nodes)
                                   ↓
                            Distributed P2P inference
                            (automatic partitioning)
```

## Key Benefits of Exo

1. **No Master-Worker Architecture**: P2P mesh network
2. **Automatic Model Partitioning**: Splits models across available memory
3. **Dynamic Topology**: Auto-discovery via UDP broadcast
4. **Heterogeneous Hardware**: Mix CPUs, GPUs, NPUs
5. **OpenAI API Compatible**: Drop-in replacement

## Technical Details

### Exo Container Specifications

**Image**: `192.168.1.12:5000/exo:latest`

**Ports**:
- `52415/tcp`: ChatGPT-compatible API
- `5678/udp`: Discovery/P2P communication

**Environment**:
- `EXO_HOME=/models/exo`
- `HF_HOME=/models/huggingface`
- Inference engine: `tinygrad` (universal, no GPU deps)

**Storage**:
- Shared PVC: `shared-models-cache` (RWX preferred, RWO fallback)
- Model cache: `/models/exo`
- HuggingFace cache: `/models/huggingface`

### Deployment Strategy

1. **DaemonSet**: One Exo pod per node
2. **Discovery**: UDP broadcast on port 5678
3. **Service**: ClusterIP exposing port 80 → 52415
4. **Scaling**: Automatic based on cluster size

## Migration Plan

### Phase 1: Parallel Run (Current)
- ✅ LanceDB backend ready (stub)
- ✅ Shared storage prepared
- 🔄 Exo image building
- KubeAI remains operational

### Phase 2: Exo Deployment (Next)
1. Deploy Exo DaemonSet
2. Verify cluster formation
3. Test model loading
4. Validate API responses

### Phase 3: Cutover (After Testing)
1. Update Open WebUI to point to Exo
2. Test end-to-end workflow
3. Monitor for issues
4. Keep KubeAI as fallback

### Phase 4: Cleanup (Final)
1. Mark KubeAI as deprecated
2. Archive old manifests
3. Update documentation
4. Remove unused resources

## Known Issues & Blockers

### 1. Axera NPU Integration (Separate Track)
**Status**: Blocked - Device mounting issue

**Issue**: KubeAI v0.23.1 doesn't apply ResourceProfile `volumes` to Model pods
- ✅ Helm values configured correctly
- ❌ Volumes not present in pod spec
- ❌ `/dev/axcl_host` missing in container

**Options**:
- A) Upgrade KubeAI (check v0.24+)
- B) Mutation webhook to inject volumes
- C) Direct pod deployment (bypass Model CRD)

**Decision**: Deferred until Exo is operational

### 2. LanceDB Vector Search
**Status**: Stub implementation

**Reason**: `lancedb-go` SDK not yet stable
- Interface complete
- Search returns empty results
- Fallback to Warp-Core/Memvid works

**Timeline**: Monitor lancedb-go releases

## DRY Cluster Principles

To maintain a clean, DRY cluster state:

### ✅ Keep
- Shared storage infrastructure (`shared-models-cache`)
- Monitoring (Prometheus, Kepler)
- Networking (Ingress, Services)
- Authentication/TLS

### ♻️ Migrate
- Model serving: KubeAI → Exo
- Retrieval: Warp-Core → LanceDB (when ready)
- Energy monitoring: Honey Badger → Kepler

### 🗑️ Remove After Migration
- KubeAI operator and CRDs (except for Axera)
- Old model manifests
- Deprecated ConfigMaps
- Unused PVCs

## Next Steps

1. ✅ **Complete Exo image build**
2. **Push to local registry**
3. **Deploy Exo DaemonSet**
4. **Test cluster discovery**
5. **Integrate with Open WebUI**
6. **Document findings**

## References

- Exo repo: `/tmp/exo-build/`
- Migration plan: `docs/5_development/migration_to_v2_stack.md`
- Exo deployment: `deploy/k3s/exo/exo.yaml`
- Open WebUI config: `deploy/k3s/apps/open-webui/kubeai-values-open-webui-enhanced.yaml`

---

**Last Updated**: 2025-12-17
**Next Review**: After Exo deployment
