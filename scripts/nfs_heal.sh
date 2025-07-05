#!/usr/bin/env bash
# ------------------------------------------------------------------------------
#  nfs_heal.sh - detect stale NFS mounts and remount automatically
# ------------------------------------------------------------------------------
# Scans active NFS mount points for errors. When a "Stale file handle" is
# detected the script lazily unmounts the path and calls `mount -a` to
# restore connectivity.

set -euo pipefail

LOG_FILE=${LOG_FILE:-logs/nfs_heal.log}
mkdir -p "$(dirname "$LOG_FILE")"

needs_remount=0

while read -r mp; do
    if df "$mp" >/dev/null 2>&1; then
        continue
    else
        printf '%s|stale handle on %s\n' "$(date '+%F %T')" "$mp" | tee -a "$LOG_FILE"
        umount -lf "$mp" || true
        needs_remount=1
    fi
done < <(awk '$3 ~ /^nfs/ {print $2}' /proc/mounts)

if [[ $needs_remount -eq 1 ]]; then
    mount -a >>"$LOG_FILE" 2>&1 && \
    printf '%s|remounted NFS shares\n' "$(date '+%F %T')" | tee -a "$LOG_FILE"
fi
