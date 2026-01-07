#!/bin/bash
# Persist SSD mounts in fstab (survives reboot)
# Run AFTER mounts are working

set -euo pipefail

echo "=== Persist SSD Mounts in fstab ===" && \
echo "" && \
echo "Jetson:" && \
ssh codeaijetson@codeaijetson-desktop "
  # Add to fstab if not already present
  if ! grep -q '/dev/nvme0n1p1' /etc/fstab; then
    echo '/dev/nvme0n1p1 /mnt/ssd ext4 defaults,nofail 0 2' | sudo tee -a /etc/fstab
    echo '✅ Added to fstab'
  else
    echo '✅ Already in fstab'
  fi
  
  # Verify mount persists
  findmnt /mnt/ssd
" && \
echo "" && \
echo "Raspillm:" && \
ssh codeai@raspillm8850 "
  if ! grep -q '/dev/sda1' /etc/fstab; then
    echo '/dev/sda1 /mnt/ssd ext4 defaults,nofail 0 2' | sudo tee -a /etc/fstab
    echo '✅ Added to fstab'
  else
    echo '✅ Already in fstab'
  fi
  
  findmnt /mnt/ssd
"
