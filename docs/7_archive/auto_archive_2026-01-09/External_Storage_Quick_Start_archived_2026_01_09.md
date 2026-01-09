---
title: "External Storage Setup - Quick Start"
summary: TL;DR guide for formatting and configuring 931GB external drive for Fluxibri
updated: 2025-01-28
---

# External Storage Setup - Quick Start

## Problem
SD card is 78% full (only 13GB free). External 931GB HDD is formatted as HFS+ (Mac), incompatible with Linux.

## Solution
Format as **ext4**, configure Fluxibri to use external storage for Docker, models, cache.

## Execution (30 minutes total)

### Step 1: Preview (DRY RUN)
```bash
# Shows what will happen without making changes
sudo ./scripts/setup_external_drive.sh --dry-run
sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri --dry-run
```

### Step 2: Format External Drive (5 min)
```bash
# WARNING: This ERASES ALL DATA on /dev/sda!
sudo ./scripts/setup_external_drive.sh

# You will be prompted to type 'ERASE AND FORMAT'
# Creates single ext4 partition, mounts at /mnt/fluxibri
```

### Step 3: Configure Auto-Mount (2 min)
```bash
# Get UUID for fstab
UUID=$(sudo blkid -s UUID -o value /dev/sda1)

# Add to fstab (survives reboot)
echo "UUID=$UUID /mnt/fluxibri ext4 defaults,nofail 0 2" | sudo tee -a /etc/fstab

# Test
sudo mount -a
df -h /mnt/fluxibri
```

### Step 4: Migrate Docker & Configure (5 min)
```bash
# Moves Docker data to external drive, updates config
sudo ./scripts/configure_storage.sh --data-dir /mnt/fluxibri/fluxibri

# Verify Docker using new location
docker info | grep 'Docker Root Dir'
# Should show: /mnt/fluxibri/fluxibri/docker

# Check SD card freed up
df -h /
# Should show ~50GB free (was 13GB!)
```

### Step 5: Deploy Fluxibri (15 min)
```bash
cd /home/codeai/fluxibri_core

# Rebuild and deploy
./scripts/quickstart.sh
./fluxibri up --non-interactive

# Test
./fluxibri ask "Hello from external storage!"
```

## Verification
```bash
# SD card should have ~50GB free now
df -h /

# External drive shows Fluxibri data
df -h /mnt/fluxibri
du -sh /mnt/fluxibri/fluxibri/*

# Docker using external storage
docker info | grep 'Docker Root Dir'

# Models will download to external drive
ls -lh /mnt/fluxibri/fluxibri/models/
```

## Success Criteria
✅ SD card usage drops below 60%  
✅ External drive mounted at `/mnt/fluxibri`  
✅ Docker using `/mnt/fluxibri/fluxibri/docker`  
✅ Models download to external drive  
✅ Stack deploys successfully  

## Full Details
See `docs/7_archive/deprecated_plans/External_Storage_Setup_Plan.md` for:
- Complete rationale (why ext4, not NTFS/exFAT/Btrfs)
- Risk assessment and rollback procedures
- Capacity planning (10+ years at current growth)
- Troubleshooting guide

## Rollback (if needed)
```bash
# Undo Docker migration
sudo systemctl stop docker
sudo rm /etc/docker/daemon.json
sudo systemctl start docker

# Unmount external drive
sudo umount /mnt/fluxibri

# Remove from fstab (edit /etc/fstab, delete UUID line)
```

## Next Steps
1. **Run dry-run** (see Step 1 above) ← **START HERE**
2. Review output, confirm safe to proceed
3. Execute Steps 2-5
4. Verify success criteria met
5. Deploy Fluxibri stack
