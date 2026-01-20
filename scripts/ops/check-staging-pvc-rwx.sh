#!/usr/bin/env bash
# Check that PVCs in staging (montage-ai) are RWX and not node‑affined (i.e. not local-path PVs)
set -euo pipefail
NAMESPACE=${1:-montage-ai}
FAILED=0
echo "[check] validating PVCs in namespace=$NAMESPACE"
for pvc in $(kubectl -n "$NAMESPACE" get pvc -o jsonpath='{range .items[*]}{.metadata.name} {end}'); do
  echo "- PVC: $pvc"
  modes=$(kubectl -n "$NAMESPACE" get pvc "$pvc" -o jsonpath='{.spec.accessModes[*]}')
  sc=$(kubectl -n "$NAMESPACE" get pvc "$pvc" -o jsonpath='{.spec.storageClassName}' || true)
  echo "  accessModes: $modes"
  echo "  storageClassName: ${sc:-'<none>'}"
  if ! echo "$modes" | grep -q "ReadWriteMany"; then
    echo "  ✗ PVC $pvc is not RWX"
    FAILED=1
  fi
  pv=$(kubectl -n "$NAMESPACE" get pvc "$pvc" -o jsonpath='{.spec.volumeName}' 2>/dev/null || true)
  if [ -n "$pv" ]; then
    echo "  bound PV: $pv"
    if kubectl get pv "$pv" -o yaml | grep -q "local:"; then
      echo "  ✗ PV $pv is local (node‑affined)"
      FAILED=1
    else
      echo "  ✓ PV $pv is not local"
    fi
  else
    echo "  (not bound yet)"
  fi
done
if [ "$FAILED" -ne 0 ]; then
  echo "[check] FAILED: one or more PVCs are not suitable for multi-node autoscaling" >&2
  exit 2
else
  echo "[check] OK: PVCs look RWX and not node‑affined (suitable for staging autoscale)"
fi
