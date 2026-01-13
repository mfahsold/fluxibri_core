#!/usr/bin/env bash
#
# deploy_netbird.sh - Deploy Netbird mesh network for Exo multi-node discovery
#
# Usage:
#   ./scripts/ops/deploy_netbird.sh [--skip-setup-key]
#
# Features:
# - Deploys Netbird server (PostgreSQL, Management, Signal)
# - Generates setup key for client authentication
# - Deploys Netbird client DaemonSet on all nodes
# - Verifies mesh connectivity
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
NETBIRD_DIR="$REPO_ROOT/deploy/k3s/core/networking/netbird"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${BLUE}[INFO]${NC} $*"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $*"
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $*"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $*"
}

# Check if kubectl is available
if ! command -v kubectl &> /dev/null; then
    log_error "kubectl not found. Please install kubectl first."
    exit 1
fi

# Check cluster connectivity
if ! kubectl cluster-info &> /dev/null; then
    log_error "Cannot connect to Kubernetes cluster. Check your kubeconfig."
    exit 1
fi

# Parse arguments
SKIP_SETUP_KEY=false
if [[ "${1:-}" == "--skip-setup-key" ]]; then
    SKIP_SETUP_KEY=true
    log_warning "Skipping setup key generation (manual configuration required)"
fi

log_info "=== Netbird Mesh Network Deployment ==="

# Step 1: Deploy Netbird Server
log_info "Step 1/5: Deploying Netbird Server..."
kubectl apply -f "$NETBIRD_DIR/netbird-server.yaml"

log_info "Waiting for PostgreSQL to be ready..."
kubectl -n netbird-system wait --for=condition=ready pod -l app=netbird-postgres --timeout=180s || {
    log_error "PostgreSQL failed to start. Check logs:"
    kubectl -n netbird-system logs -l app=netbird-postgres --tail=50
    exit 1
}
log_success "PostgreSQL is ready"

log_info "Waiting for Management Server to be ready..."
kubectl -n netbird-system wait --for=condition=ready pod -l app=netbird-management --timeout=180s || {
    log_error "Management server failed to start. Check logs:"
    kubectl -n netbird-system logs -l app=netbird-management --tail=50
    exit 1
}
log_success "Management Server is ready"

log_info "Waiting for Signal Server to be ready..."
kubectl -n netbird-system wait --for=condition=ready pod -l app=netbird-signal --timeout=120s || {
    log_error "Signal server failed to start. Check logs:"
    kubectl -n netbird-system logs -l app=netbird-signal --tail=50
    exit 1
}
log_success "Signal Server is ready"

# Step 2: Generate Setup Key (if not skipped)
if [ "$SKIP_SETUP_KEY" = false ]; then
    log_info "Step 2/5: Generating setup key..."

    # Port-forward to management server (background process)
    log_info "Creating port-forward to management server..."
    kubectl -n netbird-system port-forward svc/netbird-management 8080:80 > /dev/null 2>&1 &
    PORT_FORWARD_PID=$!

    # Wait for port-forward to be ready
    sleep 3

    # Generate setup key via API
    log_info "Calling Netbird API to create setup key..."
    SETUP_KEY_RESPONSE=$(curl -s -X POST http://localhost:8080/api/setup-keys \
        -H "Content-Type: application/json" \
        -d '{
            "name": "k3s-cluster-'"$(date +%Y%m%d)"'",
            "type": "reusable",
            "expires_in": 31536000,
            "auto_groups": [],
            "usage_limit": 0
        }' 2>/dev/null || {
            log_error "Failed to create setup key. Management API may not be ready yet."
            kill $PORT_FORWARD_PID 2>/dev/null || true
            log_info "Retrying in 5 seconds..."
            sleep 5
            SETUP_KEY_RESPONSE=$(curl -s -X POST http://localhost:8080/api/setup-keys \
                -H "Content-Type: application/json" \
                -d '{
                    "name": "k3s-cluster-'"$(date +%Y%m%d)"'",
                    "type": "reusable",
                    "expires_in": 31536000,
                    "auto_groups": [],
                    "usage_limit": 0
                }' 2>/dev/null)
        })

    # Kill port-forward
    kill $PORT_FORWARD_PID 2>/dev/null || true

    # Extract setup key from response
    SETUP_KEY=$(echo "$SETUP_KEY_RESPONSE" | jq -r '.key // empty' 2>/dev/null || echo "")

    if [ -z "$SETUP_KEY" ] || [ "$SETUP_KEY" = "null" ]; then
        log_error "Failed to extract setup key from API response:"
        echo "$SETUP_KEY_RESPONSE"
        log_warning "Please generate a setup key manually:"
        log_info "  1. kubectl -n netbird-system port-forward svc/netbird-management 8080:80"
        log_info "  2. Visit Netbird UI or use netbirdctl to create a setup key"
        log_info "  3. Update the secret: kubectl -n netbird-system create secret generic netbird-setup-key --from-literal=setup-key=YOUR_KEY"
        log_info "  4. Re-run with --skip-setup-key flag"
        exit 1
    fi

    log_success "Setup key generated: ${SETUP_KEY:0:20}...${SETUP_KEY: -10}"

    # Update secret with setup key
    log_info "Updating netbird-setup-key secret..."
    kubectl -n netbird-system create secret generic netbird-setup-key \
        --from-literal=setup-key="$SETUP_KEY" \
        --dry-run=client -o yaml | kubectl apply -f - > /dev/null

    log_success "Setup key configured"
else
    log_info "Step 2/5: Skipped (manual setup key configuration required)"
fi

# Step 3: Deploy Netbird Client DaemonSet
log_info "Step 3/5: Deploying Netbird Client DaemonSet..."

# Check if setup key secret exists
if ! kubectl -n netbird-system get secret netbird-setup-key &> /dev/null; then
    log_error "Setup key secret not found. Please create it manually:"
    log_info "  kubectl -n netbird-system create secret generic netbird-setup-key --from-literal=setup-key=YOUR_SETUP_KEY"
    exit 1
fi

kubectl apply -f "$NETBIRD_DIR/netbird-client.yaml"

log_info "Waiting for Netbird clients to start on all nodes..."
sleep 10  # Give DaemonSet time to schedule pods

# Wait for client pods (may take longer on first run due to image pull)
kubectl -n netbird-system rollout status ds/netbird-client --timeout=300s || {
    log_error "Client DaemonSet rollout failed. Check pod status:"
    kubectl -n netbird-system get pods -l app=netbird-client
    kubectl -n netbird-system logs -l app=netbird-client --tail=50
    exit 1
}

log_success "Netbird clients deployed on all nodes"

# Step 4: Verify Mesh Connectivity
log_info "Step 4/5: Verifying mesh connectivity..."

# Get all client pods
CLIENT_PODS=($(kubectl -n netbird-system get pods -l app=netbird-client -o jsonpath='{.items[*].metadata.name}'))
NUM_CLIENTS=${#CLIENT_PODS[@]}

if [ "$NUM_CLIENTS" -eq 0 ]; then
    log_error "No Netbird client pods found"
    exit 1
fi

log_info "Found $NUM_CLIENTS Netbird client(s)"

# Get mesh IPs from each pod
log_info "Mesh IP addresses:"
for pod in "${CLIENT_PODS[@]}"; do
    NODE_NAME=$(kubectl -n netbird-system get pod "$pod" -o jsonpath='{.spec.nodeName}')
    MESH_IP=$(kubectl -n netbird-system exec "$pod" -- ip addr show wt0 2>/dev/null | grep 'inet ' | awk '{print $2}' | cut -d/ -f1 || echo "N/A")
    log_info "  - Node: $NODE_NAME → Mesh IP: $MESH_IP"
done

# Test connectivity if multiple nodes
if [ "$NUM_CLIENTS" -ge 2 ]; then
    log_info "Testing connectivity between nodes..."

    POD1="${CLIENT_PODS[0]}"
    POD2="${CLIENT_PODS[1]}"

    MESH_IP2=$(kubectl -n netbird-system exec "$POD2" -- ip addr show wt0 2>/dev/null | grep 'inet ' | awk '{print $2}' | cut -d/ -f1 || echo "")

    if [ -n "$MESH_IP2" ]; then
        log_info "Pinging $MESH_IP2 from $POD1..."
        if kubectl -n netbird-system exec "$POD1" -- ping -c 3 -W 5 "$MESH_IP2" > /dev/null 2>&1; then
            log_success "Mesh connectivity verified!"
        else
            log_warning "Ping failed. Mesh may still be establishing connections."
            log_info "Check logs: kubectl -n netbird-system logs -l app=netbird-client"
        fi
    else
        log_warning "Could not get mesh IP for connectivity test"
    fi
else
    log_warning "Only 1 node detected. Multi-node connectivity test skipped."
fi

# Step 5: Integration Check with Exo (if deployed)
log_info "Step 5/5: Checking Exo integration..."

if kubectl -n kubeai-system get daemonset exo-node &> /dev/null; then
    log_info "Exo DaemonSet detected. Checking pod status..."

    EXO_PODS=($(kubectl -n kubeai-system get pods -l app=exo -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || echo ""))

    if [ ${#EXO_PODS[@]} -gt 0 ]; then
        log_info "Exo pods:"
        kubectl -n kubeai-system get pods -l app=exo -o wide

        log_info "Checking Exo discovery logs (last 20 lines per pod)..."
        for exo_pod in "${EXO_PODS[@]}"; do
            echo ""
            log_info "=== $exo_pod ==="
            kubectl -n kubeai-system logs "$exo_pod" --tail=20 | grep -i "discover\|peer\|connection" || true
        done

        log_info ""
        log_info "If Exo uses hostNetwork, it will automatically use mesh network (wt0)"
        log_info "Expected behavior: Exo should discover peers via UDP on mesh IPs"
    else
        log_warning "No Exo pods found. Exo may not be deployed yet."
    fi
else
    log_info "Exo not deployed yet. Deploy with:"
    log_info "  kubectl apply -f deploy/k3s/exo/exo.yaml"
fi

log_success "=== Netbird Deployment Complete ==="
echo ""
log_info "Next steps:"
log_info "  1. Verify mesh status: kubectl -n netbird-system get pods -o wide"
log_info "  2. Check mesh IPs: kubectl -n netbird-system exec -it ds/netbird-client -- ip addr show wt0"
log_info "  3. View logs: kubectl -n netbird-system logs -l app=netbird-client -f"
log_info "  4. Deploy Exo (if not already): kubectl apply -f deploy/k3s/exo/exo.yaml"
log_info "  5. Verify Exo discovery: kubectl -n kubeai-system logs -l app=exo | grep -i peer"
echo ""
log_info "Troubleshooting:"
log_info "  - README: $NETBIRD_DIR/README.md"
log_info "  - Netbird docs: https://docs.netbird.io/"
echo ""
