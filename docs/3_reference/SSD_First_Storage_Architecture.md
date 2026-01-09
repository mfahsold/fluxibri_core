---
title: "SSD-First Storage Architecture"
summary: "Architectural decision: Use SSDs/NVMe for all data, SD cards only for OS"
updated: 2026-01-09
---

# SSD-First Storage Architecture

**Decision:** All Fluxibri nodes use **SSDs/NVMe storage for data**, SD cards **only for operating system**.

---

## Rationale

### Problem: SD Card Limitations

**Case Study:** raspillm8850 control-plane
- 58GB SD card at 94% capacity
- `/var/lib/containerd`: 17GB (constantly growing)
- `/var/lib/buildkit`: 5.4GB (cache builds)
- Cleanup attempts freed 29GB → still 94% (structural issue)

**SD Card Weaknesses:**
1. **Limited Capacity:** 64GB typical, 128GB expensive (~$30)
2. **Write Endurance:** Not designed for heavy writes (containerd, logs, databases)
3. **Slow I/O:** ~90 MB/s sequential, ~5-10 MB/s random (vs SSD: 3500 MB/s, 500k IOPS)
4. **Difficult Scaling:** Physical SD swap requires re-imaging
5. **Reliability:** SD cards degrade quickly under K3s workloads (frequent writes)

### Solution: SSD-First Architecture

**Principle:**
> **SD Card = Boot + OS**  
> **SSD = Everything else (/var/lib, /var/log, PVs, databases)**

**Benefits:**
- ✅ **Performance:** 10-100x faster I/O (critical for container pulls, logs, databases)
- ✅ **Reliability:** SSDs designed for heavy write workloads
- ✅ **Scalability:** Easy to add larger SSDs without re-imaging
- ✅ **Cost-Effective:** $40-60 for 512GB NVMe USB (vs $30 for 128GB SD)
- ✅ **Industry Standard:** Production K3s/K8s clusters always use separate storage

---

## Implementation Guidelines

### Pattern 1: Single SSD Mount at /var/lib ⭐⭐⭐⭐⭐ (RECOMMENDED)

**When:** All nodes except Jetson (has eMMC)

**Setup:**
```bash
# 1. Format USB SSD
sudo mkfs.ext4 -L k3s-data /dev/sda1

# 2. Mount at /var/lib
sudo mount /dev/sda1 /var/lib

# 3. Make persistent
echo "LABEL=k3s-data /var/lib ext4 defaults,noatime 0 2" | sudo tee -a /etc/fstab

# 4. Verify
df -h /var/lib
```

**Directory Layout:**
```
SD Card (/)          # 16-64GB is sufficient
├── /boot/           # Kernel, bootloader
├── /etc/            # Configuration files
├── /usr/            # System binaries
└── /home/           # User profiles (small)

SSD (/var/lib)       # 256GB-1TB recommended
├── /var/lib/containerd/   # Container images, snapshots (largest)
├── /var/lib/buildkit/     # Build cache
├── /var/lib/rancher/      # K3s data, etcd
├── /var/lib/docker/       # Docker daemon data
└── /var/log/ → symlink    # Optional: move logs to SSD
```

**Hardware Recommendations:**
- **Control-Plane:** 512GB NVMe USB ($50-60)
- **Workers:** 256GB SSD USB ($30-40)
- **USB 3.0+:** Required (USB 2.0 too slow)
- **Brands:** Samsung T7, Crucial X6, SanDisk Extreme

---

### Pattern 2: Multiple Mounts (Advanced)

**When:** Large-scale deployments, dedicated storage needs

```bash
# Separate mounts for different workloads
/var/lib/containerd → SSD 1 (fast, 512GB)
/var/lib/rancher    → SSD 1 (fast, same disk)
/mnt/pv-storage     → SSD 2 (large, 1TB)
/mnt/nfs-models     → NFS server (network storage)
```

**Pros:**
- Independent scaling per workload
- Failure isolation (one SSD fails → others OK)

**Cons:**
- More complex management
- More hardware cost

---

### Pattern 3: NFS-Backed PersistentVolumes

**When:** Shared data across nodes (models, datasets)

```bash
# Example: Shared model cache
/mnt/nfs-models → NFS server (192.168.1.16:/mnt/nfs-models)
```

**Deployment:**
```yaml
apiVersion: v1
kind: PersistentVolume
metadata:
  name: shared-models-cache
spec:
  capacity:
    storage: 500Gi
  accessModes:
    - ReadWriteMany
  nfs:
    server: 192.168.1.16
    path: /mnt/nfs-models
```

**Pros:**
- Central storage (easy backup)
- Shared across nodes (no duplication)

**Cons:**
- Network latency (slower than local SSD)
- Single point of failure (NFS server down = all nodes affected)

---

## Migration Procedure (Per Node)

### Pre-Migration

```bash
# 1. Check current usage
df -h /
du -sh /var/lib/*

# 2. Verify SSD detected
lsblk -o NAME,SIZE,TYPE,MOUNTPOINT

# 3. Backup critical data
sudo rsync -av /var/lib/ /mnt/backup-var-lib-$(hostname)-$(date +%Y%m%d)/
```

### Migration (30 minutes downtime)

```bash
# 1. Stop K3s
sudo systemctl stop k3s        # Control-plane
sudo systemctl stop k3s-agent  # Workers

# 2. Format SSD
sudo mkfs.ext4 -L k3s-data /dev/sda1

# 3. Mount temporarily
sudo mount /dev/sda1 /mnt/temp-ssd

# 4. Copy data
sudo rsync -av --info=progress2 /var/lib/ /mnt/temp-ssd/

# 5. Unmount and remount at /var/lib
sudo umount /mnt/temp-ssd
sudo mount /dev/sda1 /var/lib

# 6. Make persistent
echo "LABEL=k3s-data /var/lib ext4 defaults,noatime 0 2" | sudo tee -a /etc/fstab

# 7. Start K3s
sudo systemctl start k3s        # Control-plane
sudo systemctl start k3s-agent  # Workers

# 8. Verify
kubectl get nodes  # Should show Ready
df -h /var/lib
```

### Post-Migration

```bash
# Verify cluster health
kubectl get pods -A
kubectl get nodes -o wide

# Check disk usage
df -h /var/lib
du -sh /var/lib/*

# Monitor for 24 hours
watch -n 60 'df -h /var/lib'
```

---

## Cluster-Wide Rollout Strategy

### Phase 1: Control-Plane (Priority)
**Node:** raspillm8850 (192.168.1.12)  
**Why:** Critical 94% disk, blocks cluster growth  
**Timeline:** Week 1  
**Downtime:** 30 minutes (maintenance window)

### Phase 2: GPU Workers (High I/O)
**Nodes:** 
- codeai-esprimo-q958 (192.168.1.157, AMD GPU)
- codeaijetson-desktop (192.168.1.15, NVIDIA Jetson - eMMC already fast)
- codeai-thinkpad-t14s-gen-6 (192.168.1.240, Qualcomm Adreno)

**Why:** GPU workloads have heavy container pulls, model caching  
**Timeline:** Week 2  
**Downtime:** 15 minutes per node (rolling update)

### Phase 3: CPU Workers (Standard)
**Nodes:**
- codeai-worker-amd64 (192.168.1.16)
- codeai-fluxibriserver (192.168.1.37)
- pi-worker-1 (192.168.1.17)

**Why:** Lower priority, lower I/O, but still benefits from SSD  
**Timeline:** Week 3-4  
**Downtime:** 15 minutes per node (rolling update)

---

## Cost Analysis

| Component | Quantity | Unit Cost | Total |
|-----------|----------|-----------|-------|
| 512GB NVMe USB (Control-Plane) | 1 | $50-60 | $60 |
| 256GB SSD USB (6 Workers) | 6 | $30-40 | $210 |
| USB 3.0 Hubs (if needed) | 2 | $20 | $40 |
| **Total Hardware** | | | **$310** |
| Labor (Migration) | 7 nodes × 1h | $0 (self) | $0 |
| **Grand Total** | | | **$310** |

**ROI:**
- Avoid SD card replacements (~$100/year from wear-out)
- 10x faster I/O → faster builds, pulls, inference
- Scalable: Add larger SSDs anytime (no re-imaging)

**Payback Period:** ~3 months (avoided SD card wear + performance gains)

---

## Monitoring & Alerting

### Disk Space Alerts (Prometheus)

```yaml
# Critical: <10% free
- alert: DiskSpaceCritical
  expr: node_filesystem_avail_bytes{mountpoint="/var/lib"} / node_filesystem_size_bytes < 0.10
  for: 5m
  labels:
    severity: critical
  annotations:
    summary: "Critical disk space on {{ $labels.instance }}"
    description: "{{ $labels.mountpoint }} has only {{ $value | humanizePercentage }} free"

# Warning: <20% free
- alert: DiskSpaceWarning
  expr: node_filesystem_avail_bytes{mountpoint="/var/lib"} / node_filesystem_size_bytes < 0.20
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: "Low disk space on {{ $labels.instance }}"
```

### Weekly Cleanup CronJob

```bash
# Add to crontab on all nodes
0 2 * * 0 docker builder prune -af --filter "until=168h"
0 3 * * 0 crictl rmi --prune
0 4 * * 0 journalctl --vacuum-size=500M
```

### Dashboard Metrics

**Grafana Dashboard:**
- Disk usage per node (stacked bar)
- `/var/lib/containerd` size trend
- `/var/lib/buildkit` cache usage
- I/O throughput (read/write MB/s)
- IOPS (read/write operations/s)

---

## Comparison: SD Card vs SSD

| Metric | SD Card (Class 10) | USB 3.0 SSD | NVMe USB SSD |
|--------|-------------------|-------------|--------------|
| **Sequential Read** | 90 MB/s | 500 MB/s | 1000 MB/s |
| **Sequential Write** | 60 MB/s | 450 MB/s | 900 MB/s |
| **Random Read IOPS** | 100 | 20,000 | 80,000 |
| **Random Write IOPS** | 50 | 15,000 | 60,000 |
| **Capacity** | 64-128 GB | 256-1TB | 512-2TB |
| **Cost (512GB)** | N/A | $35 | $50 |
| **Endurance (TBW)** | 10-20 TB | 150-300 TB | 600-1200 TB |
| **Latency** | 10-20ms | 0.1-1ms | 0.05-0.5ms |

**Winner:** NVMe USB SSD (best performance/cost ratio)

---

## Troubleshooting

### Issue: USB SSD Disconnects

**Symptoms:** Node becomes NotReady, kernel logs show USB disconnect

**Solutions:**
1. Use high-quality USB 3.0 cable (not flimsy adapters)
2. Power through powered USB hub (not direct to RPi)
3. Enable USB quirks in `/boot/firmware/cmdline.txt`:
   ```bash
   usb-storage.quirks=VENDORID:PRODUCTID:u
   ```
4. Disable USB autosuspend:
   ```bash
   echo -1 > /sys/module/usbcore/parameters/autosuspend
   ```

### Issue: SSD Not Detected After Reboot

**Symptoms:** `/var/lib` not mounted, K3s fails to start

**Solutions:**
1. Check `/etc/fstab` entry:
   ```bash
   cat /etc/fstab | grep k3s-data
   ```
2. Manual mount:
   ```bash
   sudo mount /dev/sda1 /var/lib
   sudo systemctl start k3s
   ```
3. Use UUID instead of LABEL (more reliable):
   ```bash
   sudo blkid /dev/sda1  # Get UUID
   sudo vi /etc/fstab
   # Change: LABEL=k3s-data → UUID=<uuid>
   ```

### Issue: Permission Errors After Migration

**Symptoms:** Pods fail with "permission denied" on `/var/lib`

**Solutions:**
1. Fix ownership:
   ```bash
   sudo chown -R root:root /var/lib/containerd
   sudo chown -R root:root /var/lib/rancher
   ```
2. Fix SELinux contexts (if enabled):
   ```bash
   sudo restorecon -Rv /var/lib
   ```

---

## Best Practices

### ✅ DO:
- Use USB 3.0+ SSDs (NVMe preferred)
- Mount SSD at `/var/lib` (simplest, most compatible)
- Add to `/etc/fstab` with `noatime` flag (reduce writes)
- Backup before migration (rsync to NFS)
- Test on one node before cluster-wide rollout
- Monitor disk health (SMART data):
  ```bash
  sudo smartctl -a /dev/sda
  ```

### ❌ DON'T:
- Use USB 2.0 (too slow, bottleneck)
- Use cheap/flimsy USB adapters (disconnect risk)
- Skip `/etc/fstab` entry (won't survive reboot)
- Use symlinks for `/var/lib` (K3s may not follow correctly)
- Forget to test cluster health after migration
- Use SD card for data in production (slow, unreliable)

---

## Related Documentation

- **Migration Example:** [Issue #3275 - raspillm8850 Migration](https://github.com/mfahsold/fluxibri_core/issues/3275)
- **Cluster Audit:** [CLUSTER_AUDIT_RESULTS_2026-01-09.md](../../CLUSTER_AUDIT_RESULTS_2026-01-09.md)
- **Bare Metal Optimization:** [Bare_Metal_Optimization_Guide.md](Bare_Metal_Optimization_Guide.md)

---

## Conclusion

**SSD-First Storage is a fundamental architectural decision for Fluxibri.**

- **SD cards = Boot partition only** (16-64GB sufficient)
- **SSDs = All data** (/var/lib, PVs, databases)
- **Cost:** ~$40-60 per node (512GB NVMe USB)
- **Performance:** 10-100x faster I/O vs SD card
- **Reliability:** SSDs designed for K3s workloads

**Next Action:** Migrate raspillm8850 control-plane (Priority 1)

---

**Last Updated:** 2026-01-09  
**Status:** Architectural Decision Record  
**Author:** @mfahsold  
**Applies To:** All Fluxibri nodes (7 active + future expansion)
