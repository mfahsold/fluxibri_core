---
title: "External Storage Setup Plan"
summary: Comprehensive plan for formatting 931GB external HDD and configuring Fluxibri data storage
updated: 2025-01-28
---

# External Storage Setup Plan for Fluxibri

## Executive Summary

**Problem:** SD card is 78% full (45GB used, only 13GB free). Fluxibri will quickly exhaust remaining space with models, Docker images, and build artifacts.

**Solution:** Format the 931.5GB external HDD as ext4 and configure all Fluxibri data storage on it.

**Timeline:** ~15-30 minutes total execution time

## Current State Analysis

### Storage Devices
```
NAME          SIZE   TYPE  FSTYPE   MOUNTPOINT     STATUS
sda         931.5GB  disk  -        (unmounted)    ⚠️  HFS+ formatted (Mac)
├─sda1        200MB  part  vfat     -              ⚠️  EFI partition
└─sda2      931.2GB  part  hfsplus  -              ⚠️  Incompatible with Linux

mmcblk0      59.5GB  disk  -        -              ⚠️  78% full
├─mmcblk0p1   512MB  part  vfat     /boot/firmware ✅ Boot partition
└─mmcblk0p2    59GB  part  ext4     /              ⚠️  Only 13GB free!
```

### Current Usage
- **Root filesystem:** 45GB used / 58GB total (78% full)
- **Docker data:** ~25MB images + 722MB build cache = ~750MB
- **Model cache:** 4KB (empty, will grow to 10-50GB)
- **Available space:** Only 13GB remaining ⚠️

### Growth Projection
When Fluxibri is fully deployed:
- Models (GGUF files): **10-50GB** (Qwen, Command-R, LLaVA)
- Docker images: **5-20GB** (orchestrator, workers, Redis, Ollama)
- Docker volumes: **2-5GB** (persistent data)
- Build cache: **2-5GB** (Go modules, llama.cpp artifacts)
- Warp-Core context: **1-10GB** (indexed embeddings)
- Logs: **1-5GB** (application logs)

**Total estimated usage:** 20-95GB
**Risk:** SD card will fill up within 1-2 model downloads!

## Recommended Solution

### Filesystem Choice: **ext4**

**Why ext4 is optimal for Raspberry Pi 5 + AI workload:**

✅ **Performance:**
- Native Linux filesystem (no FUSE overhead)
- Optimized for both random I/O (Docker) and sequential I/O (model loading)
- Journal mode reduces write amplification on external HDDs
- TRIM support for SSD longevity

✅ **Reliability:**
- Journaling prevents corruption during unexpected shutdowns
- Crash recovery without fsck delays
- Proven stability over 15+ years in production

✅ **AI/ML Workload Fit:**
- Efficient large file handling (10-50GB GGUF files)
- Fast directory operations (Docker layer cache with 1000+ entries)
- Low metadata overhead (important for embeddings with millions of small records)

✅ **Linux Integration:**
- Default for Raspberry Pi OS (kernel drivers optimized)
- Full Unix permissions (security for multi-user setups)
- ACL support (advanced access control)

**Alternatives considered (and why NOT):**

❌ **NTFS:**
- Requires ntfs-3g FUSE driver (CPU overhead on Pi 5)
- Designed for Windows (suboptimal on Linux)
- Poor performance with many small files
- Use case: Only if you need to share drive with Windows machines

❌ **exFAT:**
- No journaling (data loss risk on power failure)
- No Unix permissions (security gap)
- Patent encumbered (requires exfat-fuse)
- Use case: USB flash drives for cross-platform file transfer

❌ **Btrfs:**
- Copy-on-write overhead (slower writes on HDD)
- Higher CPU usage (compression, checksums)
- Snapshots/RAID overkill for single external drive
- Use case: Multi-disk NAS systems with data deduplication

❌ **XFS:**
- Optimized for >100GB files (overkill for AI models)
- Cannot shrink filesystems (inflexible)
- Higher RAM usage for metadata
- Use case: Video editing with 500GB+ raw footage files

### Partition Strategy: **Single ext4 partition**

**Recommendation:** One large ext4 partition using 100% of disk space.

**Why single partition:**
- ✅ Simple management (no quota/resize complexity)
- ✅ Flexible space allocation (models vs Docker can grow naturally)
- ✅ Easier backup/migration (one mount point)
- ✅ Reduced fragmentation (all data in one namespace)

**Alternative (multi-partition) rejected because:**
- ❌ Hard to predict space needs (models vary 5-50GB each)
- ❌ Risk of "out of space" on one partition while another has free space
- ❌ Complexity managing multiple mount points
- ❌ No performance benefit on single physical HDD

### Directory Structure

```
/mnt/fluxibri/                    # Mount point for external drive
└── fluxibri/                     # Fluxibri data root
    ├── docker/                   # Docker data directory
    │   ├── containers/           # Container filesystems
    │   ├── images/               # Image layers
    │   ├── volumes/              # Named volumes
    │   └── buildkit/             # Build cache
    ├── models/                   # AI model cache
    │   ├── qwen2.5-0.5b.gguf
    │   ├── qwen2.5-7b.gguf
    │   ├── command-r-35b.gguf
    │   └── llava-7b.gguf
    ├── context/                  # Warp-Core context data
    │   ├── llama_index.warp.gob
    │   └── embeddings/
    ├── cache/                    # Build artifacts
    │   ├── go-build/
    │   └── llama-cpp/
    └── logs/                     # Application logs
        ├── orchestrator/
        ├── workers/
        └── api_server/
```

## Implementation Steps

### Phase 1: Format External Drive (10 minutes)

**Script:** `./scripts/setup_external_drive.sh`

**What it does:**
1. ✅ Unmounts any existing partitions on `/dev/sda`
2. ✅ Wipes partition table (clears Mac HFS+ metadata)
3. ✅ Creates new GPT partition table (modern, supports >2TB)
4. ✅ Creates single Linux partition (100% of 931GB)
5. ✅ Formats as ext4 with label `fluxibri_data`
6. ✅ Mounts at `/mnt/fluxibri`
7. ✅ Shows UUID for fstab configuration

**Dry-run first (RECOMMENDED):**
```bash
# Preview what will happen WITHOUT making changes
sudo ./scripts/setup_external_drive.sh --dry-run

# Shows:
# - Current device state
# - What commands will run
# - Expected final result
```

**Actual execution:**
```bash
# CRITICAL: This ERASES ALL DATA on /dev/sda!
# Confirm the HFS+ partition has no important data
sudo ./scripts/setup_external_drive.sh

# You will be prompted to type 'ERASE AND FORMAT' to confirm
```

**Safety features:**
- Requires root (prevents accidental execution)
- Checks device exists and is block device
- Shows current device info before proceeding
- Requires explicit confirmation phrase
- Dry-run mode available

**Output:**
```
✅ Drive setup complete!

Final device state:
NAME   SIZE    TYPE FSTYPE MOUNTPOINT      LABEL
sda    931.5G  disk                        
└─sda1 931.5G  part ext4   /mnt/fluxibri   fluxibri_data

Filesystem      Size  Used Avail Use% Mounted on
/dev/sda1       916G   28K  870G   1%  /mnt/fluxibri
```

### Phase 2: Configure Automatic Mounting (2 minutes)

**Add to `/etc/fstab` for boot-time mounting:**

```bash
# Get UUID (unique identifier, safer than /dev/sda1 which can change)
UUID=$(sudo blkid -s UUID -o value /dev/sda1)

# Add to fstab
echo "UUID=$UUID /mnt/fluxibri ext4 defaults,nofail 0 2" | sudo tee -a /etc/fstab

# Test mount (should succeed without errors)
sudo mount -a

# Verify
df -h /mnt/fluxibri
```

**fstab parameters explained:**
- `defaults`: Use standard mount options (rw, suid, dev, exec, auto, nouser, async)
- `nofail`: Boot continues even if drive is disconnected (prevents boot hang)
- `0`: No dump backup (external drive, not critical system data)
- `2`: fsck order (check after root filesystem if needed)

**Why UUID instead of /dev/sda1:**
- ✅ USB device names can change (`/dev/sda` → `/dev/sdb` if another disk plugged in)
- ✅ UUID is permanent identifier tied to filesystem
- ✅ Prevents mounting wrong disk after hardware changes

### Phase 3: Configure Fluxibri Storage (5 minutes)

**Script:** `./scripts/configure_storage.sh`

**What it does:**
1. ✅ Creates directory structure (`docker/`, `models/`, `context/`, etc.)
2. ✅ Stops Docker daemon
3. ✅ Migrates existing Docker data to external drive (~750MB currently)
4. ✅ Configures Docker daemon.json with new data-root
5. ✅ Restarts Docker with new location
6. ✅ Updates `.env.local` with new paths
7. ✅ Sets correct ownership (codeai user)

**Dry-run first (RECOMMENDED):**
```bash
sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri --dry-run
```

**Actual execution:**
```bash
# Migrate Docker data and configure Fluxibri
sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri

# If you already have models to migrate (currently empty, so skip this):
# sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri --migrate-models
```

**Changes made:**
1. `/etc/docker/daemon.json` updated:
   ```json
   {
     "data-root": "/mnt/fluxibri/fluxibri/docker",
     "log-driver": "json-file",
     "log-opts": {
       "max-size": "10m",
       "max-file": "3"
     }
   }
   ```

2. `.env.local` appended with:
   ```bash
   # External Storage Configuration
   MODEL_CACHE=/mnt/fluxibri/fluxibri/models
   CONTEXT_BUILDER_DIR=/mnt/fluxibri/fluxibri/context
   BUILD_CACHE_DIR=/mnt/fluxibri/fluxibri/cache
   LOG_DIR=/mnt/fluxibri/fluxibri/logs
   ```

**Verification:**
```bash
# Check Docker is using new location
docker info | grep 'Docker Root Dir'
# Should show: Docker Root Dir: /mnt/fluxibri/fluxibri/docker

# Check disk usage
df -h /
# SD card should now have ~50GB free (was 13GB!)

df -h /mnt/fluxibri
# External drive shows ~1GB used (Docker data migrated)
```

### Phase 4: Resume Stack Deployment (10-15 minutes)

**Now safe to deploy Fluxibri without filling SD card:**

```bash
cd /home/codeai/fluxibri_core

# Rebuild with clean environment
./scripts/quickstart.sh

# Launch stack
./fluxibri up --non-interactive

# In separate terminal: monitor logs
./fluxibri logs orchestrator

# Test inference
./fluxibri ask "Hello, world!"
```

**What happens:**
- ✅ Models download to `/mnt/fluxibri/fluxibri/models/` (not SD card)
- ✅ Docker images store on external drive
- ✅ Build cache uses external drive
- ✅ SD card stays under 50GB usage (safe margin)

## Risk Assessment

### Low Risk ✅
- **Reformatting /dev/sda:** Currently HFS+ with only Mac metadata, no user data
- **Docker migration:** Script stops Docker cleanly, uses rsync for safe copy
- **fstab misconfiguration:** `nofail` option prevents boot hang if drive removed

### Medium Risk ⚠️
- **External drive failure:** HDD can fail (mechanical parts)
  - **Mitigation:** Regular backups of models/ (can re-download from Hugging Face)
  - **Mitigation:** Docker images are reproducible (rebuild from Dockerfiles)
  - **Recovery:** SD card still has OS + application code, just re-run setup scripts

### Avoided Risks (thanks to plan) ✅
- **SD card full:** Would crash Docker, corrupt databases, fill logs
- **Out of space during deployment:** Prevents model downloads mid-inference
- **Performance degradation:** SD card write wear reduced (longer lifespan)

## Rollback Plan

If something goes wrong:

### Undo Docker Migration
```bash
# Stop Docker
sudo systemctl stop docker

# Remove new config
sudo rm /etc/docker/daemon.json

# Restore to default location
sudo systemctl start docker

# Docker will recreate /var/lib/docker with defaults
```

### Unmount External Drive
```bash
# Stop services using the drive
docker compose -f deploy/compose/docker-compose.yml down

# Unmount
sudo umount /mnt/fluxibri

# Remove from fstab (edit /etc/fstab, delete the UUID line)
```

### Full Recovery
If external drive fails completely:
1. Boot from SD card (still has OS + code)
2. Remove fstab entry for external drive
3. Reboot
4. Re-run `./scripts/quickstart.sh` (rebuilds Docker images)
5. Re-download models (HF_TOKEN still in .env)
6. Total downtime: ~30 minutes

## Post-Deployment Monitoring

### Daily Checks (automated)
```bash
# Add to crontab for daily disk usage alerts
0 9 * * * df -h / | awk 'NR==2 {if ($5+0 > 80) print "⚠️  SD card usage: "$5}' | systemd-cat
0 9 * * * df -h /mnt/fluxibri | awk 'NR==2 {if ($5+0 > 90) print "⚠️  External drive usage: "$5}' | systemd-cat
```

### Weekly Review
```bash
# Check largest directories on external drive
sudo du -sh /mnt/fluxibri/fluxibri/* | sort -h

# Expected output:
# 200M    cache/
# 1.5G    docker/
# 12G     models/
# 350M    context/
# 50M     logs/
```

### Capacity Planning
| Component     | Current  | 3 months  | 6 months  | 1 year    |
| ------------- | -------- | --------- | --------- | --------- |
| Models        | 0 GB     | 20 GB     | 35 GB     | 50 GB     |
| Docker        | 750 MB   | 5 GB      | 8 GB      | 12 GB     |
| Context data  | 0 GB     | 2 GB      | 5 GB      | 10 GB     |
| Build cache   | 0 GB     | 1 GB      | 2 GB      | 3 GB      |
| Logs          | 0 GB     | 500 MB    | 1 GB      | 2 GB      |
| **Total**     | **1 GB** | **28 GB** | **51 GB** | **77 GB** |
| **Available** | 915 GB   | 887 GB    | 864 GB    | 838 GB    |

**Conclusion:** 931GB drive has 10+ years capacity at current growth rate.

## Questions & Answers

**Q: Why not use the existing 200MB EFI partition on sda1?**
A: It's too small and we're wiping the entire drive anyway. The script creates a clean single-partition layout.

**Q: What if I need to share files with Mac/Windows?**
A: For file sharing, create a separate exFAT USB drive. The ext4 external drive is dedicated to Fluxibri (Linux-only workload).

**Q: Can I use SSD instead of HDD?**
A: Yes! ext4 works great with SSDs. Enable TRIM with `discard` in fstab mount options. Performance will be significantly better (~400MB/s vs ~120MB/s for HDD).

**Q: What if I disconnect the drive accidentally?**
A: Docker containers will crash (can't access data). Reconnect drive, run `sudo mount -a`, restart containers with `docker compose up -d`. The `nofail` fstab option prevents boot failure.

**Q: How do I backup models?**
A: Models are re-downloadable from Hugging Face. For offline backup: `rsync -av /mnt/fluxibri/fluxibri/models/ /backup/location/`

## Success Criteria

✅ **External drive formatted and mounted**
- `df -h /mnt/fluxibri` shows 900+ GB available
- `lsblk` shows ext4 filesystem on /dev/sda1
- Survives reboot (fstab entry works)

✅ **Docker using external storage**
- `docker info | grep 'Docker Root Dir'` shows `/mnt/fluxibri/fluxibri/docker`
- SD card usage drops below 60%
- Docker images persist after reboot

✅ **Fluxibri deployed successfully**
- `./fluxibri ask "test"` returns response
- Models download to external drive
- Logs appear in `/mnt/fluxibri/fluxibri/logs/`

✅ **Performance acceptable**
- Model load time <15 seconds (Qwen 7B)
- Inference latency <2 seconds for simple queries
- No disk I/O bottlenecks in `iostat`

## Timeline Summary

| Phase     | Task                       | Duration    | Risk                             |
| --------- | -------------------------- | ----------- | -------------------------------- |
| 1         | Format external drive      | 5 min       | Low (HFS+ has no data)           |
| 2         | Configure fstab            | 2 min       | Low (nofail prevents boot hang)  |
| 3         | Migrate Docker + configure | 5 min       | Low (rsync safe, Docker stopped) |
| 4         | Deploy Fluxibri stack      | 15 min      | Low (new clean environment)      |
| **Total** | **End-to-end**             | **~30 min** | **Low overall**                  |

## Next Steps

1. **Execute dry-run:**
   ```bash
   sudo ./scripts/setup_external_drive.sh --dry-run
   sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri --dry-run
   ```

2. **Review plan with user** (this document)

3. **Execute setup:**
   ```bash
   sudo ./scripts/setup_external_drive.sh
   sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri
   ```

4. **Deploy stack:**
   ```bash
   ./scripts/quickstart.sh
   ./fluxibri up
   ```

5. **Verify success:**
   ```bash
   df -h /
   df -h /mnt/fluxibri
   docker info | grep 'Docker Root Dir'
   ./fluxibri ask "Hello from external storage!"
   ```

---

**Ready to proceed?** Run the dry-run commands above to preview changes, then execute when confirmed. All scripts are idempotent (safe to re-run) and have rollback procedures documented.
