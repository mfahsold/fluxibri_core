#!/usr/bin/env bash
set -euo pipefail

# Apply all SOPS-encrypted Kubernetes secrets under deploy/k3s/secrets/*.enc.yaml
# Usage: scripts/secrets/apply_sops.sh [file1.enc.yaml ...]

# Default key location
: "${SOPS_AGE_KEY_FILE:=$HOME/.age/key.txt}"

if [[ ! -f "$SOPS_AGE_KEY_FILE" ]]; then
  echo "[ERROR] SOPS_AGE_KEY_FILE not found: $SOPS_AGE_KEY_FILE" >&2
  exit 1
fi

if ! command -v sops >/dev/null 2>&1; then
  echo "[ERROR] sops not found in PATH" >&2
  exit 1
fi

mapfile -t FILES < <(
  if [[ $# -gt 0 ]]; then
    printf '%s\n' "$@"
  else
    find deploy/k3s/secrets -maxdepth 1 -name '*.enc.yaml' | sort
  fi
)

if [[ ${#FILES[@]} -eq 0 ]]; then
  echo "[WARN] No .enc.yaml files found"
  exit 0
fi

for f in "${FILES[@]}"; do
  echo "[INFO] Applying $f"
  sops -d "$f" | kubectl apply -f -
done

echo "[INFO] Done."
