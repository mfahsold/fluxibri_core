#!/bin/bash
#
# Install sysbench on all cluster nodes and run CPU performance benchmarks
# This completes the performance measurement validation
#

# Source library functions
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/lib/bash_utils.sh" 2>/dev/null || {
  # Minimal logging if library not available
  log_info() { echo "[INFO] $*"; }
  log_action() { echo "[ACTION] $*"; }
  log_success() { echo "[✓] $*"; }
  log_warn() { echo "[⚠] $*"; }
}

# ============================================================================
# NODE CONFIGURATION
# ============================================================================

# Define cluster nodes: IP:USER pairs
NODES=(
  "192.168.1.37:codeai"
  "192.168.1.237:codeai"
  "192.168.1.157:codeai"
  "192.168.1.16:codeai"
  "192.168.1.17:codeai"
  "192.168.1.15:codeaijetson"
  "192.168.1.12:codeai"
)

# ============================================================================
# INSTALL SYSBENCH ON ALL NODES
# ============================================================================

log_info "Installing sysbench on all cluster nodes..."
echo

# Track installation status
INSTALLED=0
FAILED=0
TEMP_DIR=$(mktemp -d)
INSTALL_LOG="$TEMP_DIR/install_results.txt"

# Function to install on a single node
install_on_node() {
  local ip="$1"
  local user="$2"
  
  log_action "Installing sysbench on $ip ($user)..."
  
  if ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$user@$ip" \
    "sudo apt-get update -qq 2>/dev/null && sudo apt-get install -y sysbench >/dev/null 2>&1"; then
    echo "SUCCESS:$ip" >> "$INSTALL_LOG"
  else
    echo "FAILED:$ip" >> "$INSTALL_LOG"
  fi
}

# Install on all nodes in parallel
for node_pair in "${NODES[@]}"; do
  ip=$(echo "$node_pair" | cut -d: -f1)
  user=$(echo "$node_pair" | cut -d: -f2)
  install_on_node "$ip" "$user" &
done

# Wait for all background jobs
wait

# Parse results
if [ -f "$INSTALL_LOG" ]; then
  while IFS=: read -r status ip; do
    if [ "$status" = "SUCCESS" ]; then
      log_success "sysbench installed on $ip"
      ((INSTALLED++))
    else
      log_warn "sysbench installation failed on $ip"
      ((FAILED++))
    fi
  done < "$INSTALL_LOG"
fi

echo
log_info "Installation Summary: $INSTALLED successful, $FAILED failed"
echo

# ============================================================================
# VERIFY INSTALLATIONS
# ============================================================================

log_info "Verifying sysbench installation..."
echo

VERIFIED=0
for node_pair in "${NODES[@]}"; do
  ip=$(echo "$node_pair" | cut -d: -f1)
  user=$(echo "$node_pair" | cut -d: -f2)
  
  if ssh -o ConnectTimeout=5 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "$user@$ip" \
    "which sysbench >/dev/null 2>&1"; then
    log_success "sysbench verified on $ip"
    ((VERIFIED++))
  else
    log_warn "sysbench NOT found on $ip (may need manual install)"
  fi
done

echo
log_info "Verified: $VERIFIED / ${#NODES[@]} nodes have sysbench"
echo

# ============================================================================
# RUN CPU PERFORMANCE BENCHMARKS
# ============================================================================

log_info "Running CPU performance benchmarks..."
echo

cd "$SCRIPT_DIR"
bash bare-metal-monitoring.sh cpu-perf

echo
log_info "CPU performance benchmarking complete!"
log_info "Results saved for comparison"

# Cleanup
rm -rf "$TEMP_DIR"
