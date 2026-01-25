#!/bin/bash
# =============================================================================
# Fluxibri Service Undeployment Script
# =============================================================================
# Removes a service from the cluster using its kustomization manifests.
# =============================================================================

set -e

SERVICE=$1

if [ -z "$SERVICE" ]; then
    echo "Usage: $0 <service-name>"
    exit 1
fi

# Search for the service in possible locations
SEARCH_DRYS=(
    "deploy/k3s/${SERVICE}"
    "deploy/k3s/apps/${SERVICE}"
    "deploy/k3s/llama-box" # Special case if service is part of llama-box
)

DEPLOY_DIR=""
for dir in "${SEARCH_DRYS[@]}"; do
    if [ -d "$dir" ] && [ -f "$dir/kustomization.yaml" ]; then
        DEPLOY_DIR="$dir"
        break
    fi
done

if [ -z "$DEPLOY_DIR" ]; then
    echo "Error: Could not find deployment manifests for service '${SERVICE}'"
    echo "Looked in: ${SEARCH_DRYS[*]}"
    exit 1
fi

echo "🗑️ Undeploying ${SERVICE} from ${DEPLOY_DIR}..."
kubectl delete -k "${DEPLOY_DIR}" --ignore-not-found=true

# Optional: Cleanup namespace if it matches service name and is empty
if kubectl get namespace "${SERVICE}" >/dev/null 2>&1; then
    echo "❓ Namespace '${SERVICE}' still exists. Should I delete it? (y/N)"
    # In non-interactive mode or automated scripts, we might skip this or use a flag
    # For now, just print a hint.
    echo "Hint: Run 'kubectl delete namespace ${SERVICE}' if you want a fully clean state."
fi

echo "✅ Undeploy complete."
