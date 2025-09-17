#!/usr/bin/env bash
# Detect stale NFS mounts and remount automatically.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

log_file=${LOG_FILE:-logs/nfs_heal.log}
flux_ensure_dir "$(dirname "$log_file")"

needs_remount=0

while read -r mp; do
  if df "$mp" >/dev/null 2>&1; then
    continue
  fi
  printf '%s|stale handle on %s\n' "$(date '+%F %T')" "$mp" | tee -a "$log_file"
  umount -lf "$mp" || true
  needs_remount=1
done < <(awk '$3 ~ /^nfs/ {print $2}' /proc/mounts)

if (( needs_remount )); then
  if mount -a >>"$log_file" 2>&1; then
    printf '%s|remounted NFS shares\n' "$(date '+%F %T')" | tee -a "$log_file"
  else
    flux_die "Failed to remount NFS shares"
  fi
fi
