#!/usr/bin/env bash
set -euo pipefail

# Copy a k8s Secret from one namespace to one or more target namespaces
# Usage: scripts/ops/copy-secret-to-namespaces.sh --secret NAME --from NAMESPACE --to ns1,ns2 [--dry-run]

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROG=$(basename "$0")

usage() {
  cat <<EOF
Usage: $PROG --secret NAME --from NAMESPACE --to ns1,ns2 [--dry-run]

Copies Secret NAME from namespace FROM to target namespaces.
Options:
  --secret NAME        Secret name to copy (required)
  --from NAMESPACE     Source namespace (required)
  --to NAMESPACES      Comma-separated list of target namespaces (required)
  --dry-run            Print the generated YAMLs (kubectl dry-run) instead of applying
  --help               Show this help
EOF
  exit 1
}

SECRET=""
FROM_NS=""
TO=""
DRY_RUN=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --secret) SECRET="$2"; shift 2 ;;
    --from) FROM_NS="$2"; shift 2 ;;
    --to) TO="$2"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --help) usage ;;
    *) echo "Unknown arg: $1"; usage ;;
  esac
done

if [[ -z "$SECRET" || -z "$FROM_NS" || -z "$TO" ]]; then
  usage
fi

IFS=',' read -r -a TARGETS <<< "$TO"

# Check kubectl
if ! command -v kubectl >/dev/null 2>&1; then
  echo "kubectl not found in PATH" >&2
  exit 1
fi

# Fetch secret YAML and sanitize it (remove metadata that would interfere)
TMP=$(mktemp)
trap 'rm -f "$TMP"' EXIT

kubectl -n "$FROM_NS" get secret "$SECRET" -o yaml > "$TMP"

# Sanitize: remove resourceVersion, uid, creationTimestamp, annotations.last-applied
# Use awk to drop lines matching those keys under metadata
SANITIZED=$(mktemp)
awk 'BEGIN{skip=0} 
  /^metadata:/{print; next} 
  /^[[:space:]]+resourceVersion:/{next} 
  /^[[:space:]]+uid:/{next} 
  /^[[:space:]]+creationTimestamp:/{next} 
  /^[[:space:]]+managedFields:/{skip=1; next} 
  /^$/ { if(skip==1) skip=0 } 
  { if(skip==0) print }' "$TMP" > "$SANITIZED"

for ns in "${TARGETS[@]}"; do
  echo "==> Target namespace: $ns"
  if [[ $DRY_RUN -eq 1 ]]; then
    echo "--- YAML for $SECRET -> $ns ---"
    sed -e "s/namespace: .*$/namespace: $ns/" "$SANITIZED" || true
    echo
  else
    # Ensure namespace exists
    if ! kubectl get ns "$ns" >/dev/null 2>&1; then
      echo "Creating namespace $ns"
      kubectl create ns "$ns"
    fi
    # Apply sanitized secret YAML, replacing namespace value
    kubectl -n "$ns" apply -f - <<YAML
$(sed -e "s/namespace: .*$/namespace: $ns/" "$SANITIZED")
YAML
    echo "Applied secret/$SECRET to namespace $ns"
  fi
done

rm -f "$SANITIZED"

exit 0
