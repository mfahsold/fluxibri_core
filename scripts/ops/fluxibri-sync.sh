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
    echo "  --delete            Mirror local state (rsync --delete)"
    echo "  --no-compress       Disable compression (recommended for media files)"
    echo "  --bwlimit=RATE      Bandwidth limit in KB/s (e.g., --bwlimit=10000)"
    echo ""
    echo "Examples:"
    echo "  # Basic push with compression"
    echo "  $0 push ./media-assets my-pvc-nfs -n montage-ai --dest-path /input"
    echo ""
    echo "  # Large media files without compression (faster for video/images)"
    echo "  $0 push ./videos my-pvc-nfs -n montage-ai --no-compress"
    echo ""
    echo "  # Resume interrupted transfer with bandwidth limit"
    echo "  $0 push ./large-dataset my-pvc-nfs --bwlimit=50000"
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
USE_COMPRESSION=true
BW_LIMIT=""
# Base rsync options:
# -a: archive mode (preserves permissions, timestamps, etc.)
# -v: verbose
# -P: combines --progress and --partial (resume support)
# --inplace: update files in-place (better for large files, enables resume)
RSYNC_OPTS="-avP --inplace"

while [[ "$#" -gt 0 ]]; do
    case $1 in
        -n|--namespace) NAMESPACE="$2"; shift ;;
        -d|--dest-path) DEST_PATH="$2"; shift ;;
        --keep) KEEP_POD=true ;;
        --delete) RSYNC_OPTS="$RSYNC_OPTS --delete" ;;
        --no-compress) USE_COMPRESSION=false ;;
        --bwlimit=*) BW_LIMIT="${1#*=}" ;;
        --bwlimit) BW_LIMIT="$2"; shift ;;
        *) echo "Unknown option: $1"; usage ;;
    esac
    shift
done

# Apply compression flag based on option
if [ "$USE_COMPRESSION" = true ]; then
    RSYNC_OPTS="$RSYNC_OPTS -z"
fi

# Apply bandwidth limit if specified
if [ -n "$BW_LIMIT" ]; then
    RSYNC_OPTS="$RSYNC_OPTS --bwlimit=$BW_LIMIT"
fi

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
echo "       Options: $RSYNC_OPTS"

# Create temporary wrapper script to properly inject '--' separator for kubectl exec
# This prevents kubectl from trying to parse rsync's remote flags (--server, --partial, etc.)
WRAPPER_SCRIPT=$(mktemp)
trap 'rm -f "$WRAPPER_SCRIPT"' EXIT

cat > "$WRAPPER_SCRIPT" << 'EOF'
#!/bin/sh
# Kubectl exec wrapper for rsync
# Injects '--' separator to prevent kubectl from parsing rsync flags
POD="$1"
NAMESPACE="$2"
shift 2
kubectl exec -i -n "$NAMESPACE" "$POD" -- "$@"
EOF
chmod +x "$WRAPPER_SCRIPT"

if [ "$ACTION" == "PUSH" ]; then
    # Ensure remote directory exists
    kubectl exec -n "$NAMESPACE" "$BRIDGE_POD" -- mkdir -p "/data$DEST_PATH"
    
    # Use wrapper script that properly handles '--' separator
    rsync $RSYNC_OPTS \
        -e "$WRAPPER_SCRIPT $BRIDGE_POD $NAMESPACE" \
        "$LOCAL_PATH/" ":/data$DEST_PATH/"

elif [ "$ACTION" == "PULL" ]; then
    rsync $RSYNC_OPTS \
        -e "$WRAPPER_SCRIPT $BRIDGE_POD $NAMESPACE" \
        ":/data$DEST_PATH/" "$LOCAL_PATH/"
fi

# 4. Cleanup
if [ "$KEEP_POD" = false ]; then
    echo "[INFO] Removing bridge pod (use --keep to prevent this)..."
    kubectl delete pod "$BRIDGE_POD" -n "$NAMESPACE" --wait=false
else
    echo "[INFO] Bridge pod kept as requested."
fi

echo "[SUCCESS] Data sync operation completed."
