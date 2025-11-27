# High Availability Fix Plan

**Problem:** Services went completely offline when FluxibriServer node failed.

**Root Causes:**
1. Single replicas (no redundancy)
2. Local-path storage (node-bound PVCs)
3. StatefulSet doesn't auto-reschedule on node failure

---

## Solution Options

### Option A: Quick Fix - Add Replica Redundancy (Easy, 30 min)

**Pro:** Simple, works immediately for stateless services
**Con:** Doesn't solve storage issue for OpenWebUI

**Implementation:**
```bash
# Scale deployments to 2 replicas
kubectl scale deployment comfyui -n kubeai-system --replicas=2
kubectl scale deployment n8n -n kubeai-system --replicas=2

# Add pod anti-affinity to spread across nodes
# (Forces replicas to run on different nodes)
```

**Limitation:** OpenWebUI (StatefulSet with PVC) still single point of failure.

---

### Option B: Distributed Storage (Proper HA, 2-4 hours)

**Pro:** Full HA for all services including stateful ones
**Con:** Requires installing distributed storage system

**Options:**
1. **NFS Server** - Simple, single NFS server for cluster
2. **Longhorn** - Cloud-native distributed storage (Rancher)
3. **Rook-Ceph** - Enterprise-grade distributed storage

**Implementation:**
```bash
# Install Longhorn (recommended for K3s)
kubectl apply -f https://raw.githubusercontent.com/longhorn/longhorn/v1.7.2/deploy/longhorn.yaml

# Wait for Longhorn to be ready
kubectl get pods -n longhorn-system --watch

# Create Longhorn StorageClass with RWX (ReadWriteMany)
kubectl apply -f - <<EOF
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: longhorn-rwx
provisioner: driver.longhorn.io
allowVolumeExpansion: true
parameters:
  numberOfReplicas: "2"
  staleReplicaTimeout: "2880"
  fromBackup: ""
  fsType: "ext4"
  dataLocality: "best-effort"
EOF

# Migrate OpenWebUI to Longhorn storage
# 1. Backup data
# 2. Delete old PVC
# 3. Create new PVC with longhorn-rwx
# 4. Restore data
# 5. Scale to 2 replicas
```

---

### Option C: Hybrid Approach (Recommended, 1 hour)

**Combination:**
- Use local-path for stateless services (ComfyUI, N8N) with 2 replicas
- Use NFS or Longhorn only for OpenWebUI (needs persistent chat history)
- Add pod disruption budgets and anti-affinity

**Benefits:**
- Quick to implement
- Cost-effective (don't need distributed storage everywhere)
- Good enough HA for most use cases

---

## Immediate Actions (Option C Implementation)

### Step 1: Scale Stateless Services (5 min)

```bash
# ComfyUI: 2 replicas across 2 nodes
kubectl scale deployment comfyui -n kubeai-system --replicas=2

# N8N: Keep 1 replica but change strategy to RollingUpdate
kubectl patch deployment n8n -n kubeai-system -p '{"spec":{"strategy":{"type":"RollingUpdate"}}}'
```

### Step 2: Add Anti-Affinity Rules (10 min)

Ensures replicas run on different nodes:

```yaml
# comfyui-ha.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: comfyui
  namespace: kubeai-system
spec:
  replicas: 2
  template:
    spec:
      affinity:
        podAntiAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            podAffinityTerm:
              labelSelector:
                matchLabels:
                  app: comfyui
              topologyKey: kubernetes.io/hostname
```

### Step 3: Simple NFS for OpenWebUI (30 min)

**On Master Node (192.168.1.13):**
```bash
# Install NFS server
sudo apt update
sudo apt install nfs-kernel-server -y

# Create NFS export directory
sudo mkdir -p /srv/nfs/openwebui
sudo chown -R nobody:nogroup /srv/nfs/openwebui
sudo chmod 777 /srv/nfs/openwebui

# Configure NFS exports
echo "/srv/nfs/openwebui 192.168.1.0/24(rw,sync,no_subtree_check,no_root_squash)" | sudo tee -a /etc/exports

# Apply exports
sudo exportfs -ra
sudo systemctl restart nfs-kernel-server
```

**On All Worker Nodes:**
```bash
# Install NFS client
sudo apt install nfs-common -y
```

**In K3s:**
```yaml
# nfs-pvc.yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: openwebui-nfs
spec:
  capacity:
    storage: 5Gi
  accessModes:
    - ReadWriteMany
  nfs:
    server: 192.168.1.13
    path: "/srv/nfs/openwebui"
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: openwebui-nfs
  namespace: kubeai-system
spec:
  accessModes:
    - ReadWriteMany
  storageClassName: ""
  resources:
    requests:
      storage: 5Gi
  volumeName: openwebui-nfs
```

### Step 4: Migrate OpenWebUI to NFS (20 min)

```bash
# 1. Backup current data
kubectl exec -n kubeai-system open-webui-0 -- tar czf /tmp/backup.tar.gz /app/backend/data

# 2. Copy backup out
kubectl cp kubeai-system/open-webui-0:/tmp/backup.tar.gz ./openwebui-backup.tar.gz

# 3. Scale down OpenWebUI
kubectl scale statefulset open-webui -n kubeai-system --replicas=0

# 4. Apply NFS PVC
kubectl apply -f nfs-pvc.yaml

# 5. Update StatefulSet to use NFS PVC
kubectl patch statefulset open-webui -n kubeai-system -p '
{
  "spec": {
    "volumeClaimTemplates": [],
    "template": {
      "spec": {
        "volumes": [{
          "name": "data",
          "persistentVolumeClaim": {
            "claimName": "openwebui-nfs"
          }
        }]
      }
    }
  }
}'

# 6. Scale up with 2 replicas
kubectl scale statefulset open-webui -n kubeai-system --replicas=2

# 7. Restore data
kubectl cp ./openwebui-backup.tar.gz kubeai-system/open-webui-0:/tmp/
kubectl exec -n kubeai-system open-webui-0 -- tar xzf /tmp/backup.tar.gz -C /
```

---

## Verification

After implementing fixes, test node failure:

```bash
# Simulate node failure
kubectl drain codeai-fluxibriserver --ignore-daemonsets --delete-emptydir-data

# Services should remain accessible on other nodes
curl -H "Host: openwebui.fluxibri.lan" http://192.168.1.220:30551

# Bring node back
kubectl uncordon codeai-fluxibriserver
```

---

## Recommended: Option C (Hybrid)

**Time:** 1 hour
**Cost:** Free (uses existing hardware)
**Result:**
- ✅ ComfyUI: 2 replicas, survives node failure
- ✅ N8N: 1 replica, quick restart on other node
- ✅ OpenWebUI: 2 replicas on NFS, full HA with chat history preserved

**Next Steps:** Implement Option C now?
