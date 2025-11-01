#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# setup_external_drive.sh - Format and mount external drive for Fluxibri data
# Usage: sudo ./scripts/setup_external_drive.sh [--device /dev/sda] [--mount-point /mnt/fluxibri]

set -euo pipefail

# Default values
DEVICE="/dev/sda"
MOUNT_POINT="/mnt/fluxibri"
LABEL="fluxibri_data"
DRY_RUN=false

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Parse arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --device)
            DEVICE="$2"
            shift 2
            ;;
        --mount-point)
            MOUNT_POINT="$2"
            shift 2
            ;;
        --label)
            LABEL="$2"
            shift 2
            ;;
        --dry-run)
            DRY_RUN=true
            shift
            ;;
        -h|--help)
            echo "Usage: $0 [OPTIONS]"
            echo ""
            echo "Format and mount external drive for Fluxibri data storage."
            echo ""
            echo "Options:"
            echo "  --device DEVICE       Block device to format (default: /dev/sda)"
            echo "  --mount-point PATH    Where to mount (default: /mnt/fluxibri)"
            echo "  --label LABEL         Filesystem label (default: fluxibri_data)"
            echo "  --dry-run             Show what would be done without doing it"
            echo "  -h, --help            Show this help message"
            echo ""
            echo "CRITICAL: This will ERASE ALL DATA on the specified device!"
            exit 0
            ;;
        *)
            echo "Unknown option: $1"
            echo "Use --help for usage information"
            exit 1
            ;;
    esac
done

# Safety checks
if [[ $EUID -ne 0 ]]; then
    echo -e "${RED}⚠️  This script must be run as root (use sudo)${NC}"
    exit 1
fi

if [[ ! -b "$DEVICE" ]]; then
    echo -e "${RED}❌ Device $DEVICE does not exist or is not a block device${NC}"
    echo "Available devices:"
    lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINT,MODEL
    exit 1
fi

echo -e "${YELLOW}═══════════════════════════════════════════════════════════${NC}"
echo -e "${YELLOW}Fluxibri External Drive Setup${NC}"
echo -e "${YELLOW}═══════════════════════════════════════════════════════════${NC}"
echo ""
echo "Target device:    $DEVICE"
echo "Mount point:      $MOUNT_POINT"
echo "Filesystem label: $LABEL"
echo ""

# Show current device info
echo "Current device information:"
lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINT,MODEL "$DEVICE" || true
echo ""

# Show what will be stored
echo -e "${GREEN}What will be stored on this drive:${NC}"
echo "  • AI Models (GGUF files)        ~10-50 GB"
echo "  • Docker images & volumes       ~5-20 GB"
echo "  • Docker build cache            ~1-5 GB"
echo "  • Warp-Core context data        ~1-10 GB"
echo "  • Logs and temporary files      ~1-5 GB"
echo "  Total estimated usage:          ~20-90 GB"
echo "  Available after format:         ~900+ GB"
echo ""

# Final confirmation
if [[ "$DRY_RUN" == "false" ]]; then
    echo -e "${RED}⚠️  WARNING: This will ERASE ALL DATA on $DEVICE ⚠️${NC}"
    echo ""
    read -p "Type 'ERASE AND FORMAT' to proceed: " confirmation
    if [[ "$confirmation" != "ERASE AND FORMAT" ]]; then
        echo "Aborted."
        exit 1
    fi
fi

echo ""
echo -e "${GREEN}[1/7] Unmounting any existing partitions...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would unmount ${DEVICE}*"
else
    umount "${DEVICE}"* 2>/dev/null || true
    echo "✅ Unmounted"
fi

echo ""
echo -e "${GREEN}[2/7] Wiping partition table...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would wipe $DEVICE with dd"
else
    dd if=/dev/zero of="$DEVICE" bs=512 count=1 conv=notrunc status=none
    echo "✅ Partition table wiped"
fi

echo ""
echo -e "${GREEN}[3/7] Creating new GPT partition table...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would create GPT on $DEVICE"
else
    parted "$DEVICE" --script mklabel gpt
    echo "✅ GPT partition table created"
fi

echo ""
echo -e "${GREEN}[4/7] Creating primary partition...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would create partition using 100% of $DEVICE"
else
    parted "$DEVICE" --script mkpart primary ext4 0% 100%
    sleep 2  # Wait for kernel to recognize the new partition
    echo "✅ Partition created"
fi

# Determine partition device name
if [[ "$DEVICE" =~ nvme|mmcblk ]]; then
    PARTITION="${DEVICE}p1"
else
    PARTITION="${DEVICE}1"
fi

echo ""
echo -e "${GREEN}[5/7] Formatting as ext4...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would format $PARTITION as ext4 with label $LABEL"
else
    mkfs.ext4 -L "$LABEL" -m 1 "$PARTITION"
    echo "✅ Formatted as ext4"
fi

echo ""
echo -e "${GREEN}[6/7] Creating mount point...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would create $MOUNT_POINT"
else
    mkdir -p "$MOUNT_POINT"
    echo "✅ Mount point created at $MOUNT_POINT"
fi

echo ""
echo -e "${GREEN}[7/7] Mounting filesystem...${NC}"
if [[ "$DRY_RUN" == "true" ]]; then
    echo "DRY RUN: Would mount $PARTITION at $MOUNT_POINT"
else
    mount "$PARTITION" "$MOUNT_POINT"
    echo "✅ Mounted successfully"
fi

echo ""
echo -e "${GREEN}═══════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}✅ Drive setup complete!${NC}"
echo -e "${GREEN}═══════════════════════════════════════════════════════════${NC}"
echo ""

if [[ "$DRY_RUN" == "false" ]]; then
    # Show final state
    echo "Final device state:"
    lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINT,LABEL "$DEVICE"
    echo ""
    df -h "$MOUNT_POINT"
    echo ""
    
    # Get UUID for fstab
    UUID=$(blkid -s UUID -o value "$PARTITION")
    
    echo -e "${YELLOW}Next steps:${NC}"
    echo ""
    echo "1. Add to /etc/fstab for automatic mounting:"
    echo "   echo 'UUID=$UUID $MOUNT_POINT ext4 defaults,nofail 0 2' | sudo tee -a /etc/fstab"
    echo ""
    echo "2. Configure Fluxibri to use the drive:"
    echo "   ./scripts/configure_storage.sh --data-dir $MOUNT_POINT/fluxibri"
    echo ""
    echo "3. Move existing data (if any):"
    echo "   sudo rsync -av --progress /home/codeai/fluxibri-models/ $MOUNT_POINT/fluxibri/models/"
    echo "   sudo rsync -av --progress /var/lib/docker/ $MOUNT_POINT/fluxibri/docker/"
    echo ""
    echo "Run './scripts/configure_storage.sh --help' for more options."
fi
