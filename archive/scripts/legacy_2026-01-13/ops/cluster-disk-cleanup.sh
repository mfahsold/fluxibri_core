#!/usr/bin/env bash
# Cluster-wide disk cleanup helper (container caches, journals, optional backups)
# Requirements:
# - SSH access to each host
# - passwordless sudo on targets (or adjust sudo policy)
# - k3s/crictl on k3s nodes; docker/buildctl optional
#
# Usage:
#   ./scripts/ops/cluster-disk-cleanup.sh [--finalize-backups] [--hosts "user@ip user@ip ..."]
#
set -euo pipefail

HOSTS_DEFAULT=(
  codeai@192.168.1.12
  codeai@192.168.1.16
  codeai@192.168.1.17
  codeai@192.168.1.37
  codeai@192.168.1.157
  codeai@192.168.1.237
  codeaijetson@192.168.1.15
  codeai@192.168.1.240
)

FINALIZE_BACKUPS=0
HOSTS=("${HOSTS_DEFAULT[@]}")

while [[ $# -gt 0 ]]; do
  case "$1" in
    --finalize-backups)
      FINALIZE_BACKUPS=1
      shift
      ;;
    --hosts)
      shift
      IFS=' ' read -r -a HOSTS <<< "${1:-}"
      shift
      ;;
    *)
      echo "Unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

remote_script_cleanup='bash -s <<"REMOTE"
set -euo pipefail

printf "[INFO] Host: %s\n" "$(hostname)"
echo "[INFO] Disk before:" && df -h /

# containerd/k3s crictl prune (ignore errors per image)
if command -v k3s >/dev/null 2>&1; then
  echo "[INFO] k3s crictl image prune"
  sudo k3s crictl rmi --prune || true
elif command -v crictl >/dev/null 2>&1; then
  echo "[INFO] crictl image prune"
  sudo crictl rmi --prune || true
fi

# docker caches (if present)
if command -v docker >/dev/null 2>&1; then
  echo "[INFO] docker builder prune (until=7d)"
  docker builder prune -af --filter "until=168h" || true
  echo "[INFO] docker system prune -af --volumes"
  docker system prune -af --volumes || true
fi

# buildkit cache (if present)
if command -v buildctl >/dev/null 2>&1; then
  echo "[INFO] buildctl prune --all"
  sudo buildctl prune --all || true
fi

# journal vacuum
echo "[INFO] journalctl vacuum to 500M"
sudo journalctl --vacuum-size=500M || true

echo "[INFO] Disk after:" && df -h /
REMOTE'

remote_script_finalize='bash -s <<"REMOTE"
set -euo pipefail

BACKUPS=(/var/lib.sdcard-backup* /var/lib.backup* /var/lib_SD_backup*)
FOUND=0
for b in "${BACKUPS[@]}"; do
  if ls "$b" >/dev/null 2>&1; then
    FOUND=1
    echo "[INFO] Found backup: $b"
    # Lazy-unmount any nested mountpoints
    mount | awk -v p="$b" "$3 ~ p {print $3}" 2>/dev/null | while read -r mp; do
      [ -n "$mp" ] && echo "[INFO] umount -l $mp" && sudo umount -l "$mp" || true
    done
    echo "[INFO] Removing backup directory (one filesystem)"
    sudo rm -rf --one-file-system --preserve-root "$b"
  fi
done

if [ "$FOUND" -eq 0 ]; then
  echo "[INFO] No backup directories found."
fi
REMOTE'

for host in "${HOSTS[@]}"; do
  echo "===== Cleaning ${host} ====="
  if ! ssh -o BatchMode=yes -o ConnectTimeout=10 "$host" $remote_script_cleanup; then
    echo "[WARN] Cleanup failed or sudo required on ${host}"
  fi
  if [[ "$FINALIZE_BACKUPS" -eq 1 ]]; then
    echo "===== Finalizing backups on ${host} ====="
    if ! ssh -o BatchMode=yes -o ConnectTimeout=10 "$host" $remote_script_finalize; then
      echo "[WARN] Finalize backups failed or sudo required on ${host}"
    fi
  fi
  echo
done

echo "[DONE] Cluster cleanup complete."