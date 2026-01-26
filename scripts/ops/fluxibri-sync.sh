#!/bin/bash
# scripts/ops/fluxibri-sync.sh
# Fluxibri Canonical Data Sync Utility (SOTA 2026)
# Agnostic, robust, and performant way to sync large datasets with cluster PVCs.
# Supports rsync-over-kubectl for reliability and resume support.

set -e

# --- Default Config ---
DEFAULT_NAMESPACE="default"
BRIDGE_IMAGE="alpine:latest"
BRIDGE_LABEL="fluxibri.ai/purpose=data-transfer"

usage() {
    echo "Usage: $0 [PUSH|PULL] [LOCAL_PATH] [PVC_NAME] [options]"
    echo ""
    echo "Actions:"
    echo "  push        Sync local data TO the cluster PVC"
    echo "  pull        Sync data FROM the cluster PVC to local"
    echo ""
    echo "Options:"
    echo "  -n, --namespace     Target k8s namespace (default: $DEFAULT_NAMESPACE)"
    echo "  -d, --dest-path     Relative path within the PVC (default: /)"
    echo "  --keep              Don't delete the bridge pod after sync"
    echo "  --delete            Mirror state (rsync --delete)"
    echo "  --compress          Enable zlib compression (slower for media, good for text)"
    echo "  --inplace           Update files in-place (no temporary files, good for PVC space)"
    echo ""
    echo "Example:"
    echo "  $0 push ./media-assets my-pvc-nfs -n montage-ai --dest-path /input"
    exit 1
}

if [ "$#" -lt 3 ]; then usage; fi

ACTION=$(echo "$1" | tr '[:lower:]' '[:upper:]')
LOCAL_PATH="$2"
PVC_NAME="$3"
shift 3

# Parse remaining args
NAMESPACE=$DEFAULT_NAMESPACE
DEST_PATH="/"
KEEP_POD=false
RSYNC_OPTS="-avP" # SOTA: Disable compression by default for already-compressed media
EXTRA_RSYNC_OPTS=""

while [[ "$#" -gt 0 ]]; do
    case $1 in
        -n|--namespace) NAMESPACE="$2"; shift ;;
        -d|--dest-path) DEST_PATH="$2"; shift ;;
        --keep) KEEP_POD=true ;;
        --delete) EXTRA_RSYNC_OPTS="$EXTRA_RSYNC_OPTS --delete" ;;
        --compress) RSYNC_OPTS="${RSYNC_OPTS}z" ;;
        --inplace) EXTRA_RSYNC_OPTS="$EXTRA_RSYNC_OPTS --inplace" ;;
        *) echo "Unknown option: $1"; usage ;;
    esac
    shift
done

BRIDGE_POD="bridge-${PVC_NAME}"

# 1. Validation
if [ "$ACTION" == "PUSH" ] && [ ! -d "$LOCAL_PATH" ] && [ ! -f "$LOCAL_PATH" ]; then
    echo "ERROR: Local source $LOCAL_PATH not found."
    exit 1
fi

# 2. Check/Deploy Bridge Pod
if ! kubectl get pod "$BRIDGE_POD" -n "$NAMESPACE" &>/dev/null; then
    echo "[INFO] Creating Transfer Bridge for PVC '$PVC_NAME' in namespace '$NAMESPACE'..."
    
    # Generate temporary manifest from template
    TEMPLATE="deploy/k3s/core/data-transfer/bridge-pod.yaml.template"
    if [ ! -f "$TEMPLATE" ]; then
        echo "ERROR: Bridge template not found at $TEMPLATE"
        exit 1
    fi

    sed "s/data-transfer-bridge/$BRIDGE_POD/g; s/default/$NAMESPACE/g; s/PLACEHOLDER_PVC_NAME/$PVC_NAME/g" "$TEMPLATE" | kubectl apply -f -
fi

echo "[INFO] Waiting for Bridge Pod '$BRIDGE_POD' to be ready..."
kubectl wait --for=condition=Ready pod/"$BRIDGE_POD" -n "$NAMESPACE" --timeout=60s

# Ensure rsync is in pod
if ! kubectl exec -n "$NAMESPACE" "$BRIDGE_POD" -- command -v rsync &>/dev/null; then
    echo "[INFO] Installing rsync in bridge pod..."
    kubectl exec -n "$NAMESPACE" "$BRIDGE_POD" -- apk add --no-cache rsync bash &>/dev/null
fi

# 3. Execution
echo "[INFO] Commencing $ACTION sync..."
echo "       Local:  $LOCAL_PATH"
echo "       Remote: PVC:$PVC_NAME$DEST_PATH"

if [ "$ACTION" == "PUSH" ]; then
    # Ensure remote directory exists
    kubectl exec -n "$NAMESPACE" "$BRIDGE_POD" -- mkdir -p "/data$DEST_PATH"
    
    rsync $RSYNC_OPTS $EXTRA_RSYNC_OPTS \
        --rsync-path="-- rsync" \
        -e "kubectl exec -i -n $NAMESPACE" \
        "$LOCAL_PATH/" "$BRIDGE_POD:/data$DEST_PATH/"

elif [ "$ACTION" == "PULL" ]; then
    rsync $RSYNC_OPTS $EXTRA_RSYNC_OPTS \
        --rsync-path="-- rsync" \
        -e "kubectl exec -i -n $NAMESPACE" \
        "$BRIDGE_POD:/data$DEST_PATH/" "$LOCAL_PATH/"
fi

# 4. Cleanup
if [ "$KEEP_POD" = false ]; then
    echo "[INFO] Removing bridge pod (use --keep to prevent this)..."
    kubectl delete pod "$BRIDGE_POD" -n "$NAMESPACE" --wait=false
else
    echo "[INFO] Bridge pod kept as requested."
fi

echo "[SUCCESS] Data sync operation completed."
