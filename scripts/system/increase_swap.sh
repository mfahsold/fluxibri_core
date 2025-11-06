#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Increase swap space for Kubernetes cluster stability
# Usage: sudo bash scripts/increase_swap.sh [SIZE_IN_GB]
# Default: 16GB (1× RAM for 16GB system)

set -euo pipefail

SWAP_SIZE_GB="${1:-16}"  # Default 16GB
SWAP_FILE="/swap.img"
NEW_SWAP_FILE="/swapfile"  # Use standard location

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $*"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $*"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $*"
}

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    log_error "This script must be run as root (use sudo)"
    exit 1
fi

# Check available disk space
AVAILABLE_GB=$(df / --output=avail -BG | tail -1 | tr -d 'G ')
REQUIRED_GB=$((SWAP_SIZE_GB + 5))  # Extra 5GB buffer

if [ "$AVAILABLE_GB" -lt "$REQUIRED_GB" ]; then
    log_error "Not enough disk space. Available: ${AVAILABLE_GB}GB, Required: ${REQUIRED_GB}GB"
    exit 1
fi

log_info "Current memory status:"
free -h

log_info "Current swap devices:"
swapon --show || log_warn "No swap currently active"

# Turn off existing swap
log_warn "Turning off existing swap..."
if swapoff -a 2>/dev/null; then
    log_info "Existing swap turned off"
else
    log_warn "No active swap to turn off (this is fine)"
fi

# Remove old swap file if it exists
if [ -f "$SWAP_FILE" ]; then
    log_warn "Removing old swap file: $SWAP_FILE"
    rm -f "$SWAP_FILE"
fi

if [ -f "$NEW_SWAP_FILE" ]; then
    log_warn "Removing existing swap file: $NEW_SWAP_FILE"
    rm -f "$NEW_SWAP_FILE"
fi

# Create new swap file (faster with fallocate)
log_info "Creating ${SWAP_SIZE_GB}GB swap file at $NEW_SWAP_FILE..."

# Use dd for compatibility (fallocate doesn't work on all filesystems)
dd if=/dev/zero of="$NEW_SWAP_FILE" bs=1G count="$SWAP_SIZE_GB" status=progress

# Set correct permissions (critical for security)
log_info "Setting permissions (root-only access)..."
chmod 600 "$NEW_SWAP_FILE"

# Make swap
log_info "Formatting swap file..."
mkswap "$NEW_SWAP_FILE"

# Enable swap
log_info "Enabling swap..."
swapon "$NEW_SWAP_FILE"

# Update /etc/fstab for persistence across reboots
log_info "Updating /etc/fstab for persistence..."

# Remove old swap entries
sed -i '/\/swap.img/d' /etc/fstab
sed -i '/\/swapfile/d' /etc/fstab

# Add new swap entry
echo "$NEW_SWAP_FILE none swap sw 0 0" >> /etc/fstab

# Verify swap is active
log_info "New swap status:"
swapon --show
free -h

# Tune swappiness for better performance (default 60 is too aggressive)
log_info "Tuning swappiness to 10 (prefer RAM over swap)..."
sysctl vm.swappiness=10

# Make swappiness persistent
if ! grep -q "^vm.swappiness" /etc/sysctl.conf; then
    echo "vm.swappiness=10" >> /etc/sysctl.conf
else
    sed -i 's/^vm.swappiness=.*/vm.swappiness=10/' /etc/sysctl.conf
fi

log_info "${GREEN}✅ Swap increased to ${SWAP_SIZE_GB}GB successfully!${NC}"
log_info "System is now ready for Kubernetes cluster deployment."
log_warn "Recommendation: Restart Docker daemon to clear memory: sudo systemctl restart docker"
