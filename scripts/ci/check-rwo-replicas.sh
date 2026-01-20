#!/usr/bin/env bash
# Fail if any YAML in the repo introduces a local-path (node-affined) PVC attached to a controller with replicas > 1
# Heuristic: look for storageClassName: local-path (or volumeClaimTemplates using local-path)
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

echo "check-rwo-replicas: scanning manifests for local-path (RWO) used with multi-replica controllers..."
FOUND=0
# Search for PVC templates that use local-path
git grep -n "storageClassName:.*local-path\|local-path-provisioner" -- '*.yaml' || true

# Heuristic: find Deployments/StatefulSets/DaemonSets that reference a PVC that uses local-path
while IFS= read -r pvcfile; do
  file=$(echo "$pvcfile" | cut -d: -f1)
  # look for controllers in the same directory or nearby that reference the claim name
  grep -E "ReplicaSet|Deployment|StatefulSet|replicas:" -n "$file" >/dev/null 2>&1 || true
  # crude check: if the same file contains 'replicas:' >1 and 'storageClassName: local-path' warn
  if grep -q "storageClassName:.*local-path" "$file"; then
    if grep -q "replicas:[[:space:]]*[2-9]" "$file"; then
      echo "ERROR: $file declares local-path + replicas>1 (anti-pattern)." >&2
      FOUND=1
    fi
  fi
done < <(git grep -n "storageClassName:.*local-path" -- '*.yaml' || true)

# Additional heuristic: search for volumeClaimTemplates using local-path in StatefulSet templates
if git grep -n "volumeClaimTemplates:|storageClassName:.*local-path" -- '*.yaml' | grep -q "local-path"; then
  echo "Warning: volumeClaimTemplates referencing local-path found; ensure node-affinity is acceptable for replicas>1" >&2
fi

if [ "$FOUND" -eq 1 ]; then
  echo "check-rwo-replicas: FAILED - found RWO + multi-replica anti-pattern(s)." >&2
  exit 4
fi

echo "check-rwo-replicas: OK"
exit 0
