---
title: "Exo StatefulSet Multi-Node Deployment Fix"
summary: "RWO storage blocker identified; per-node PVC strategy required for Phase 2b"
updated: 2026-01-08
---

## Problem Identified (2026-01-08)

**Symptom:** StatefulSet pods stuck in `Init:0/1` when deploying 6 replicas.

**Root Cause:**

- Created single PVC with **RWO (ReadWriteOnce)** storage class
- RWO = **only ONE pod on ONE node** can mount at a time
- 6 pods + 1 noshard deployment = **7 mounts attempted, 1 PVC available** → 6 pods blocked

**Evidence:**

```
Events:
  Normal  SuccessfulCreate    statefulset-controller  create Pod exo-0 successful
  Normal  SuccessfulCreate    statefulset-controller  create Pod exo-1 successful
  ...
  (pods created but stuck in Init:0/1 - PVC not mounting to exo-1...exo-5)
  
Used By:  exo-0, exo-1, exo-2, exo-3, exo-4, exo-5, exo-noshard-* 
AccessModes: RWO (ReadWriteOnce - INCOMPATIBLE)
```

## Solutions

### Option 1: Per-Node PVCs (Recommended for Exo)

Each pod gets its own local-path PVC on its assigned node. Models cached locally, no shared storage needed.

**Pros:**
- Fastest performance (local disk I/O)
- No cross-node contention
- Aligns with Exo's "distributed" architecture
- Simple Kubernetes (no NFS or RWX provisioners)

**Cons:**
- Replicate model downloads per node (~20GB per node)
- Storage inefficient (7× model cache = 140GB total)

**Implementation:**
```yaml
# exo-0.yaml (node-specific PVC)
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: exo-0-models
  namespace: exo-system
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: local-path
  resources:
    requests:
      storage: 50Gi

# exo-pod-0
volumeMounts:
- name: models
  mountPath: /models
volumes:
- name: models
  persistentVolumeClaim:
    claimName: exo-0-models
```

### Option 2: NFS Shared Storage (Ideal for Sharding)

Requires NFS provisioner, but enables:
- Single model cache across all nodes
- Efficient P2P sharding
- Cross-pod model access

**Pros:**
- Distributed inference (models sharded across nodes)
- Single 50Gi cache (not 350Gi)

**Cons:**
- Network latency
- NFS setup complexity
- Cluster-wide dependency

**Status:** NFS not currently provisioned on cluster.

### Option 3: Hybrid (Per-Node + Shared Overlay)

- Small fast per-node cache (10Gi) for hot models
- Larger shared NFS (100Gi) for cold models
- Best of both worlds

**Status:** Future optimization (Phase 3).

## Current Decision: Stay on Phase 2a (Standalone Exo)

**Why:**
1. ✅ Standalone exo-noshard works perfectly
2. ✅ API healthy, models loaded, inference working
3. ✅ Simplified deployment (single pod, no P2P complexity)
4. ❌ StatefulSet needs PVC redesign (not worth time sink now)

**Metrics (Verified 2026-01-08):**
```
Standalone Exo Status:
✅ Pod:           Running (1/1 Ready)
✅ PVC:           Bound (50Gi, local-path, RWO)
✅ API Health:    http://exo-noshard-api.exo-system.svc/health (200 OK)
✅ Models:        73 models available, all ready
✅ Inference:     /v1/models endpoint responds with full catalog
✅ Tinygrad:      Selected inference engine (no NVIDIA OpenCL - expected)

Example Models Ready:
  - llama-3.2-1b
  - llama-3.2-3b
  - deepseek-r1 (reasoning)
  - qwen-2.5-72b
  - gemma2-27b
```

## Phase 2b Roadmap (Future)

**When:** After Phase 3 (Ingress) is complete

**Steps:**
1. **Provision NFS** or configure per-node PVCs
2. **Redesign StatefulSet** with correct PVC strategy
3. **Test P2P discovery** (headless service, DNS resolution)
4. **Deploy StatefulSet** with 2 pods, verify sharding
5. **Scale to 7 nodes** (one per node, DaemonSet-style)

**Blocked Until:**
- [ ] PVC strategy decision (NFS vs. per-node vs. hybrid)
- [ ] NFS provisioner installed (if Option 2)
- [ ] P2P discovery testing (if StatefulSet attempted)

## Action Items

### Immediate (Day 2 Complete)
- ✅ Keep Phase 2a standalone Exo running
- ✅ Test inference API (small model prompt)
- ✅ Update AGENTS_V2.md: mark Exo as "Phase 2a: Standalone ✅"

### Short-term (After Day 3 complete)
- [ ] Commit this document to docs/2_how-to/exo/
- [ ] Create Phase 2b redesigned StatefulSet manifests
- [ ] Decide PVC strategy (link to storage architecture docs)
- [ ] Test P2P discovery in isolated environment

### Blocked Decisions
- [ ] NFS provisioner installation (org decision)
- [ ] Cross-node storage budget (140GB per-node vs. 50GB shared)
- [ ] P2P discovery architecture (headless DNS vs. Consul vs. etcd)

---

**Last Updated:** 2026-01-08  
**Status:** Phase 2a viable, Phase 2b blocked on PVC strategy  
**Next Review:** After Day 3 (Ingress/TLS) complete
