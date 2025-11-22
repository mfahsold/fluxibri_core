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

IFS=',' read -r MASTER_IP MASTER_USER MASTER_ROLE MASTER_HOST <<< "$MASTER_LINE"

log_info "Master node identified: $MASTER_USER@$MASTER_IP"

# Fetch Token from Master
log_info "Fetching K3s token from master..."
# We use -t here in case sudo asks for password on master
K3S_TOKEN=$(ssh -t "$MASTER_USER@$MASTER_IP" "sudo cat /var/lib/rancher/k3s/server/node-token" | tr -d '\r')
K3S_URL="https://$MASTER_IP:6443"

if [ -z "$K3S_TOKEN" ]; then
    log_err "Failed to retrieve K3s token from master"
    exit 1
fi

# Clean up token (sometimes ssh -t adds extra chars)
K3S_TOKEN=$(echo "$K3S_TOKEN" | awk '{print $1}')

log_info "Token retrieved. Cluster URL: $K3S_URL"

# Process Workers
grep ",worker," "$INVENTORY_FILE" | while IFS=',' read -r WORKER_IP WORKER_USER WORKER_ROLE WORKER_HOST; do
    # Skip commented lines
    [[ "$WORKER_IP" =~ ^#.* ]] && continue

    log_info "Processing worker: $WORKER_USER@$WORKER_IP ($WORKER_HOST)"

    # Check connectivity
    if ! ssh -o BatchMode=yes -o ConnectTimeout=5 "$WORKER_USER@$WORKER_IP" "exit" 2>/dev/null; then
        log_warn "Cannot connect to $WORKER_IP via SSH (BatchMode). You may be prompted for a password."
    fi

    # Check if already joined
    # We use 'sudo systemctl' because k3s-agent usually runs as root service
    if ssh -t "$WORKER_USER@$WORKER_IP" "sudo systemctl is-active --quiet k3s-agent" 2>/dev/null; then
        log_info "Node $WORKER_HOST is already running k3s-agent. Skipping."
        continue
    fi

    log_info "Installing/Joining K3s on $WORKER_HOST..."
    
    # Construct the install command
    # We use 'sh -s -' to pipe the script
    # We pass K3S_URL and K3S_TOKEN env vars
    # We use ssh -t to allow sudo prompts
    
    ssh -t "$WORKER_USER@$WORKER_IP" "curl -sfL https://get.k3s.io | K3S_URL='$K3S_URL' K3S_TOKEN='$K3S_TOKEN' sh -" || {
        log_err "Failed to install K3s on $WORKER_HOST"
        continue
    }

    log_info "Successfully joined $WORKER_HOST to the cluster"
done

log_info "Cluster application complete. Verifying nodes..."
ssh -t "$MASTER_USER@$MASTER_IP" "sudo k3s kubectl get nodes"
