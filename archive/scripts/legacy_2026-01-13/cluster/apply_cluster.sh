#!/bin/bash
set -e

# Configuration
INVENTORY_FILE="$(dirname "$0")/inventory.csv"
K3S_VERSION="v1.33.5+k3s1"

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_err() { echo -e "${RED}[ERROR]${NC} $1"; }

# Check inventory
if [ ! -f "$INVENTORY_FILE" ]; then
    log_err "Inventory file not found at $INVENTORY_FILE"
    exit 1
fi

# Parse Master Node
MASTER_LINE=$(grep ",master," "$INVENTORY_FILE" | head -n 1)
if [ -z "$MASTER_LINE" ]; then
    log_err "No master node defined in inventory"
    exit 1
fi

IFS=',' read -r MASTER_IP MASTER_USER MASTER_ROLE MASTER_HOST MASTER_LABELS <<< "$MASTER_LINE"

log_info "Master node identified: $MASTER_USER@$MASTER_IP"

# Fetch Token from Master
log_info "Fetching K3s token from master..."
# Use -n to prevent reading from stdin, though not strictly needed here as we are not in a loop yet
K3S_TOKEN=$(ssh -n -t "$MASTER_USER@$MASTER_IP" "sudo cat /var/lib/rancher/k3s/server/node-token" | tr -d '\r')
K3S_URL="https://$MASTER_IP:6443"

if [ -z "$K3S_TOKEN" ]; then
    log_err "Failed to retrieve K3s token from master"
    exit 1
fi

# Clean up token
K3S_TOKEN=$(echo "$K3S_TOKEN" | awk '{print $1}')

log_info "Token retrieved. Cluster URL: $K3S_URL"

# Apply Master Labels
if [ -n "$MASTER_LABELS" ]; then
    log_info "Applying labels to master node: $MASTER_HOST"
    # Replace commas with spaces for kubectl
    KUBECTL_LABELS=$(echo "$MASTER_LABELS" | tr ',' ' ')
    ssh -n -t "$MASTER_USER@$MASTER_IP" "sudo k3s kubectl label nodes $MASTER_HOST $KUBECTL_LABELS --overwrite" || log_warn "Failed to label master node"
fi

# Process Workers using File Descriptor 3 to avoid SSH eating stdin
while IFS=',' read -r WORKER_IP WORKER_USER WORKER_ROLE WORKER_HOST WORKER_LABELS <&3; do
    # Skip commented lines
    [[ "$WORKER_IP" =~ ^#.* ]] && continue

    log_info "Processing worker: $WORKER_USER@$WORKER_IP ($WORKER_HOST)"

    # Check connectivity
    if ! ssh -n -o BatchMode=yes -o ConnectTimeout=5 "$WORKER_USER@$WORKER_IP" "exit" 2>/dev/null; then
        log_warn "Cannot connect to $WORKER_IP via SSH (BatchMode). You may be prompted for a password."
    fi

    # Check if already joined
    # We use -n for the check command
    if ssh -n "$WORKER_USER@$WORKER_IP" "sudo systemctl is-active --quiet k3s-agent" 2>/dev/null; then
        log_info "Node $WORKER_HOST is already running k3s-agent."
    else
        log_info "Installing/Joining K3s on $WORKER_HOST..."
        
        # For the install command, we DO want interactive sudo if needed, so we DON'T use -n here.
        # Since we redirected the loop input to FD 3, stdin (FD 0) is still available for user interaction!
        if ssh -t "$WORKER_USER@$WORKER_IP" "curl -sfL https://get.k3s.io | K3S_URL='$K3S_URL' K3S_TOKEN='$K3S_TOKEN' sh -"; then
            log_info "Successfully joined $WORKER_HOST to the cluster"
        else
            log_err "Failed to install K3s on $WORKER_HOST (SSH/Install failed)"
            # We do NOT continue here, so we can attempt to label if the node exists in K3s (e.g. from a previous run)
        fi
    fi

    # Apply Worker Labels
    if [ -n "$WORKER_LABELS" ]; then
        log_info "Applying labels to worker node: $WORKER_HOST"
        # Replace commas with spaces for kubectl
        KUBECTL_LABELS=$(echo "$WORKER_LABELS" | tr ',' ' ')
        
        # Check if node exists in cluster before labeling to avoid errors
        if ssh -n -t "$MASTER_USER@$MASTER_IP" "sudo k3s kubectl get node $WORKER_HOST >/dev/null 2>&1"; then
            # Run kubectl on MASTER
            ssh -n -t "$MASTER_USER@$MASTER_IP" "sudo k3s kubectl label nodes $WORKER_HOST $KUBECTL_LABELS --overwrite" || log_warn "Failed to label worker node $WORKER_HOST"
        else
            log_warn "Node $WORKER_HOST not found in cluster. Skipping labels."
        fi
    fi

done 3< <(grep ",worker," "$INVENTORY_FILE")

log_info "Cluster application complete. Verifying nodes and labels..."
ssh -n -t "$MASTER_USER@$MASTER_IP" "sudo k3s kubectl get nodes --show-labels"
