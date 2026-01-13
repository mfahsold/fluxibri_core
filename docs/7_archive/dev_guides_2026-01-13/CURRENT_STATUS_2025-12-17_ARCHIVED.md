---
title: "Current Migration Status - 2025-12-17"
updated: 2026-01-09
summary: Snapshot of Exo migration progress and cluster state
date: 2025-12-17
---

# Current Status: Exo Migration (2025-12-17 14:50 CET)

## Executive Summary

**Phase**: Building Exo container image
**Status**: 🟡 In Progress
**Next**: Deploy DaemonSet, test cluster discovery

## Completed Today ✅

### 1. LanceDB Retrieval Backend (DONE)
```
pkg/retriever/lancedb/retriever.go    - Full adapter implementation
pkg/retriever/service.go:577-579       - Integration point (CTX_STORE=lancedb)
```

**Status**: Compiles successfully, interfaces complete
**Note**: Vector search stubbed pending lancedb-go SDK maturity

### 2. Shared Storage Infrastructure (DONE)
```bash
kubectl get pvc -n kubeai-system shared-models-cache
# NAME                  STATUS   VOLUME         CAPACITY
# shared-models-cache   Bound    pvc-f34af...  100Gi
```

**Structure**:
```
/models/
├── exo/              # Exo model shards
├── huggingface/      # HF cache
├── comfyui/          # ComfyUI models
└── axera/            # Axera NPU models (separate PVC)
```

### 3. Deprecation Notices (DONE)
```
deploy/k3s/kubeai/DEPRECATED.md       - KubeAI marked as legacy
pkg/warpstore/DEPRECATED.md           - Warp-Core migration plan
```

### 4. Documentation Updates (DONE)
```
docs/5_development/exo_migration_status.md      - Migration tracker
docs/5_development/cluster_cleanup_plan.md      - DRY principles
```

### 5. Exo Deployment Manifests (DONE)
```
deploy/k3s/exo/exo.yaml               - Updated with:
  - hostNetwork for UDP discovery
  - Local registry image (192.168.1.12:5000/exo:latest)
  - Resource limits (4Gi memory)
  - Node info env vars
```

## In Progress 🟡

### Exo Docker Build
```bash
# Started: 14:44 CET
# Location: /tmp/exo-build/
# Target: 192.168.1.12:5000/exo:latest
# Progress: Installing OpenCV dependencies (~60%)
```

**Build Details**:
- Base: python:3.12-slim
- Multi-arch: ARM64 + AMD64
- Inference engine: Tinygrad (universal, no GPU deps)
- Size: ~2GB estimated

**Log**: `/tmp/exo-build.log`

## Pending ⏳

### Immediate Next Steps

1. **Complete Docker build** (ETA: 5-10 min)
2. **Push to local registry**
   ```bash
   docker push 192.168.1.12:5000/exo:latest
   ```
3. **Deploy Exo DaemonSet**
   ```bash
   kubectl apply -f deploy/k3s/exo/exo.yaml
   kubectl rollout status daemonset/exo-node -n kubeai-system
   ```
4. **Verify cluster formation**
   ```bash
   # Check logs for P2P discovery
   kubectl logs -n kubeai-system -l app=exo --all-containers --tail=100

   # Should see:
   # - UDP discovery messages
   # - Node connection logs
   # - Model partitioning info
   ```
5. **Test API**
   ```bash
   kubectl run -it --rm curl --image=curlimages/curl --restart=Never -- \
     curl http://exo-api.kubeai-system.svc.cluster.local/v1/models
   ```

### Follow-up Tasks

6. **Update Open WebUI** to point to Exo
7. **End-to-end test** (chat completion)
8. **Monitor performance** vs KubeAI baseline
9. **Prepare KubeAI scale-down** (keep Axera active)

## Cluster State (DRY Principles)

### ✅ Clean State Maintained

**Single Source of Truth**:
- ✅ One model cache: `shared-models-cache`
- ✅ One inference engine: Exo (KubeAI legacy, scaled to 0)
- ✅ One retrieval backend: Warp-Core (LanceDB ready as fallback)
- ✅ One monitoring stack: Prometheus + Grafana

**No Duplicate Configs**:
- ✅ DEPRECATED.md files prevent confusion
- ✅ Old manifests preserved for rollback only
- ✅ Clear migration path documented

### Current Active Services

| Service | Purpose | Status | Migration |
|---------|---------|--------|-----------|
| **Exo** | Distributed inference | 🔄 Deploying | New v2 stack |
| **KubeAI** | Legacy inference | ✅ Scaled to 0 | Deprecated |
| **Warp-Core** | Vector retrieval | ✅ Active | LanceDB ready |
| **Open WebUI** | Chat interface | ✅ Running | Pending repoint |
| **n8n** | Automation | ⚠️ CrashLoop | Needs debug |
| **ComfyUI** | Image gen | ⏸️ Pending | Waiting for GPU |
| **SearXNG** | Search | ✅ Running | Keep as-is |
| **Prometheus** | Monitoring | ✅ Running | Keep as-is |

## Known Issues

### 1. Axera NPU Device Mounting (BLOCKED)
**Issue**: KubeAI v0.23.1 doesn't apply ResourceProfile volumes to Model pods

**Impact**: `/dev/axcl_host` missing in Axera worker container

**Workaround**: Keep KubeAI installed for Axera CRD, fix device mounting separately

**Priority**: Medium (Axera on separate track)

### 2. n8n CrashLoopBackOff
**Status**: Needs investigation

**Next**: Check postgres connection and env vars

**Priority**: Low (not blocking Exo migration)

### 3. LanceDB Vector Search
**Status**: Stub implementation (interface complete)

**Blocker**: lancedb-go SDK not yet stable

**Timeline**: Monitor SDK releases, implement when ready

## Rollback Plan

If Exo has critical issues:

```bash
# 1. Scale up KubeAI models (5 minutes)
kubectl scale model qwen2-5-3b-instruct -n kubeai-system --replicas=1

# 2. Revert Open WebUI config (2 minutes)
helm upgrade open-webui ./chart -n kubeai-system -f values-kubeai-backup.yaml

# 3. Stop Exo DaemonSet (instant)
kubectl scale daemonset exo-node -n kubeai-system --replicas=0

# 4. Verify KubeAI functional
curl http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
```

## Success Metrics

Migration complete when:
- [ ] Exo API responds to /v1/models
- [ ] Chat completion works (streaming + non-streaming)
- [ ] Multi-node distribution verified (check logs)
- [ ] Latency acceptable (<2x KubeAI baseline)
- [ ] Open WebUI fully functional on Exo
- [ ] No duplicate/conflicting configs
- [ ] Documentation updated

## Timeline Estimate

| Task | Duration | Completed By |
|------|----------|--------------|
| Docker build | 10 min | 14:55 CET |
| Push to registry | 2 min | 14:57 CET |
| Deploy DaemonSet | 5 min | 15:02 CET |
| Verify cluster | 10 min | 15:12 CET |
| Update Open WebUI | 5 min | 15:17 CET |
| End-to-end test | 15 min | 15:32 CET |
| **TOTAL** | **~45 min** | **15:30 CET** |

## Resource Usage

**Current**:
- KubeAI models: 0 replicas (no resources used)
- Exo DaemonSet: Not yet deployed
- Shared storage: 100Gi PVC (local-path)

**After Migration**:
- Exo DaemonSet: 6 pods × 1Gi RAM = 6Gi total
- CPU: 6 pods × 500m = 3 cores reserved
- Storage: Shared cache, no duplication

**Savings**:
- Removed KubeAI operator overhead
- No per-model pods (distributed inference)
- Simpler deployment (no Helm, no CRDs for Exo)

## Next Review

**When**: After Exo deployment complete
**Check**: Cluster formation, API responses, performance
**Document**: `exo_migration_status.md` (update status section)

---

**Status**: 🟡 IN PROGRESS
**Owner**: Infrastructure Team
**Contact**: See `CLUSTER_STATE.md`
