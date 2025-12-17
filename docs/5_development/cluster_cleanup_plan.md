---
title: "Cluster Cleanup Plan - DRY Principles"
summary: Systematic plan to maintain a clean, DRY cluster state during v2 migration
updated: 2025-12-17
---

# Cluster Cleanup Plan

## Objective

Maintain a **clean, DRY (Don't Repeat Yourself)** cluster state during the migration to the v2 stack (Exo, LanceDB, Netbird, Kepler).

## Current State Analysis

### Active Components (2025-12-17)

| Component | Purpose | Status | Action |
|-----------|---------|--------|--------|
| KubeAI Operator | Model serving (Ollama/vLLM) | ✅ Active | ♻️ Migrate to Exo |
| Axera NPU Worker | NPU inference (Pi 5) | ⚠️ Blocked | 🔧 Fix device mount |
| Warp-Core | Vector retrieval | ✅ Active | ♻️ Migrate to LanceDB |
| Memvid | Video-based retrieval | ✅ Fallback | 🗑️ Archive (optional) |
| RediSearch | Legacy retrieval | ✅ Fallback | 🗑️ Archive (optional) |
| Open WebUI | Chat interface | ✅ Active | ♻️ Repoint to Exo |
| n8n | Workflow automation | ✅ Active | ♻️ Repoint to Exo |
| ComfyUI | Image generation | ✅ Active | ✅ Keep as-is |
| Prometheus | Metrics | ✅ Active | ✅ Keep |
| Shared Storage | Model cache | ✅ Active | ✅ Keep |

## Cleanup Phases

### Phase 1: Pre-Migration Audit (NOW)

**Goal**: Identify what to keep, migrate, or remove

#### 1.1 Inventory Resources
```bash
# List all deployments
kubectl get deploy -n kubeai-system

# List all statefulsets
kubectl get statefulset -n kubeai-system

# List all services
kubectl get svc -n kubeai-system

# List all PVCs
kubectl get pvc -n kubeai-system

# List all ConfigMaps
kubectl get cm -n kubeai-system

# List all Models (KubeAI CRD)
kubectl get model -n kubeai-system
```

#### 1.2 Document Dependencies
```bash
# For each Model, check which apps depend on it
kubectl get model -n kubeai-system -o yaml | grep -A 5 "name:"

# Check Open WebUI backend config
helm get values open-webui -n kubeai-system | grep -i api
```

#### 1.3 Identify Orphaned Resources
- Unused PVCs (no bound pods)
- Stale ConfigMaps (no references)
- Old Model definitions (never scaled)

### Phase 2: Parallel Deployment (IN PROGRESS)

**Goal**: Run old and new stacks side-by-side

#### 2.1 Deploy Exo Stack
```bash
# Deploy Exo DaemonSet
kubectl apply -f deploy/k3s/exo/exo.yaml

# Verify cluster formation
kubectl logs -n kubeai-system -l app=exo --tail=100

# Test API
curl http://exo-api.kubeai-system.svc.cluster.local/v1/models
```

#### 2.2 Keep KubeAI Running
- Don't delete KubeAI resources yet
- Allows rollback if Exo has issues
- Both stacks share `shared-models-cache`

### Phase 3: Cutover Testing (NEXT)

**Goal**: Validate Exo works before removing KubeAI

#### 3.1 Update Open WebUI (Test Mode)
```yaml
# In values file, change:
openaiBaseApiUrl: http://exo-api.kubeai-system.svc.cluster.local:80/v1

# Deploy to test namespace first
helm upgrade open-webui-test ./chart \
  -n kubeai-system-test \
  --create-namespace \
  -f values-exo.yaml
```

#### 3.2 Validation Checklist
- [ ] Exo API responds to /v1/models
- [ ] Chat completion works
- [ ] Streaming responses work
- [ ] Model loading is automatic
- [ ] Multi-node distribution verified
- [ ] Latency acceptable (<2x KubeAI)
- [ ] Error handling robust

#### 3.3 Rollback Plan
If Exo fails:
```bash
# Revert Open WebUI to KubeAI
helm upgrade open-webui ./chart \
  -n kubeai-system \
  -f values-kubeai.yaml

# Scale down Exo
kubectl scale daemonset exo-node -n kubeai-system --replicas=0
```

### Phase 4: Production Cutover (AFTER TESTING)

**Goal**: Switch all apps to Exo

#### 4.1 Update All Clients
```bash
# Open WebUI
helm upgrade open-webui ./chart \
  -n kubeai-system \
  -f values-exo.yaml

# n8n (manual config in UI)
# URL: http://exo-api.kubeai-system.svc.cluster.local/v1

# Any custom scripts
sed -i 's|kubeai.kubeai-system.svc.cluster.local|exo-api.kubeai-system.svc.cluster.local|g' scripts/*.sh
```

#### 4.2 Monitor for 48 Hours
- Check logs for errors
- Monitor latency metrics
- Watch resource usage
- Gather user feedback

### Phase 5: KubeAI Deprecation (FINAL)

**Goal**: Remove KubeAI safely

#### 5.1 Mark as Deprecated
```bash
# Create deprecation notice
cat > deploy/k3s/kubeai/DEPRECATED.md << EOF
# DEPRECATED

KubeAI is now a legacy stack. Fluxibri's primary inference engine is **Exo**
per the PRD and v2 migration plan.

Use:
- deploy/k3s/exo/exo.yaml
- deploy/k3s/exo/README.md
- docs/2_how-to/deploy/Exo_Quick_Reference.md

Legacy KubeAI manifests remain for rollback or historical reference only.

EXCEPTION: Axera NPU integration still uses KubeAI Model CRD until
device mounting is resolved.
EOF
```

#### 5.2 Scale Down KubeAI (Keep Installed)
```bash
# Scale down all KubeAI models (except Axera)
kubectl scale model --all -n kubeai-system --replicas=0

# Exception: Keep Axera if needed
kubectl scale model qwen3-axera-4b -n kubeai-system --replicas=1
```

#### 5.3 Archive Old Manifests
```bash
mkdir -p archive/kubeai-v1/
mv deploy/k3s/kubeai/kubeai-models.yaml archive/kubeai-v1/
mv deploy/k3s/kubeai/kubeai-cpu-models.yaml archive/kubeai-v1/
# Keep Axera manifests active
```

#### 5.4 Cleanup Unused Resources
```bash
# Remove stale ConfigMaps (check references first!)
kubectl delete cm old-config-name -n kubeai-system

# Remove orphaned PVCs (verify no data needed!)
kubectl delete pvc unused-pvc -n kubeai-system

# Remove old deployments
kubectl delete deploy old-deployment -n kubeai-system
```

### Phase 6: Warp-Core to LanceDB (FUTURE)

**Goal**: Migrate retrieval backend

**Prerequisites**:
- lancedb-go SDK stable
- LanceDB adapter tested
- Data migration script ready

**Process**:
1. Run LanceDB in parallel with Warp-Core
2. Migrate data (or re-index from source)
3. Switch `CTX_STORE=lancedb`
4. Validate retrieval quality
5. Archive Warp-Core

## DRY Principles Checklist

### ✅ Single Source of Truth

- [x] One model cache: `shared-models-cache`
- [x] One inference engine: Exo (replacing KubeAI)
- [x] One retrieval backend: LanceDB (replacing Warp-Core)
- [x] One monitoring stack: Prometheus + Kepler
- [x] One networking setup: Ingress + Services

### ✅ No Duplicate Configs

Before cleanup:
```bash
# Check for duplicate env vars
grep -r "OPENAI_API_BASE_URL" deploy/k3s/apps/

# Check for duplicate volume mounts
grep -r "shared-models-cache" deploy/k3s/
```

Remove:
- Duplicate API endpoint configs
- Redundant volume mounts
- Copy-pasted YAML blocks

### ✅ Clear Deprecation Path

Every deprecated component has:
1. DEPRECATED.md file explaining why
2. Pointer to replacement
3. Removal timeline
4. Rollback instructions

## Resource Deletion Safety Checklist

Before deleting ANY resource:

- [ ] Check if other resources reference it
  ```bash
  kubectl get all -n kubeai-system -o yaml | grep <resource-name>
  ```
- [ ] Verify no active pods use it
  ```bash
  kubectl get pods -n kubeai-system -o yaml | grep <resource-name>
  ```
- [ ] Backup if it contains data
  ```bash
  kubectl get <resource-type> <resource-name> -n kubeai-system -o yaml > backup.yaml
  ```
- [ ] Document why it's being removed
  ```bash
  git commit -m "Remove <resource-name>: <reason>"
  ```

## Emergency Rollback Procedures

### If Exo Fails in Production

1. **Immediate**:
   ```bash
   # Revert Open WebUI
   helm upgrade open-webui ./chart -n kubeai-system -f values-kubeai-backup.yaml

   # Scale up KubeAI models
   kubectl scale model qwen2-5-3b-instruct -n kubeai-system --replicas=1
   ```

2. **Within 5 minutes**:
   ```bash
   # Stop Exo DaemonSet
   kubectl scale daemonset exo-node -n kubeai-system --replicas=0

   # Verify KubeAI functional
   curl http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
   ```

3. **Within 1 hour**:
   - Investigate Exo failure
   - Document issues
   - Plan fix or retry

### If Data Loss Suspected

1. **Stop all writes immediately**
2. **Restore from backup**:
   ```bash
   kubectl apply -f backups/pvc-snapshot-YYYY-MM-DD.yaml
   ```
3. **Verify data integrity**
4. **Resume operations**

## Success Metrics

Migration is complete when:

- [ ] Exo handles 100% of inference requests
- [ ] No KubeAI models scaled up (except Axera)
- [ ] LanceDB handles 100% of retrieval (future)
- [ ] No duplicate configs in cluster
- [ ] Documentation updated
- [ ] Monitoring shows stable metrics
- [ ] User feedback positive

## Timeline

| Phase | Duration | Target Date |
|-------|----------|-------------|
| Phase 1: Audit | 1 day | 2025-12-17 |
| Phase 2: Parallel | 2-3 days | 2025-12-20 |
| Phase 3: Testing | 2-3 days | 2025-12-23 |
| Phase 4: Cutover | 1 day | 2025-12-24 |
| Phase 5: Deprecation | 1 week | 2025-12-31 |
| Phase 6: LanceDB | TBD | 2026-Q1 |

---

**Last Updated**: 2025-12-17
**Owner**: Infrastructure Team
