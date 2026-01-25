#!/bin/bash
# ==============================================================================
# Fluxibri Cluster Drift Auditor (Canonical 2026)
# ==============================================================================
# Verifies that:
# 1. Documents (CLUSTER_STATE.md) match live node state.
# 2. Configuration (config-global.yaml) matches live node state.
# 3. Node labels and roles are consistent.
# ==============================================================================

set -uo pipefail

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
NC='\033[0m'

log() { echo -e "${BLUE}[audit]${NC} $*"; }
ok()  { echo -e "${GREEN}[  ok  ]${NC} $*"; }
warn(){ echo -e "${YELLOW}[ warn ]${NC} $*"; }
err() { echo -e "${RED}[error]${NC} $*" >&2; }

# Paths
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
CLUSTER_STATE="$ROOT_DIR/deploy/k3s/CLUSTER_STATE.md"
CONFIG_GLOBAL="$ROOT_DIR/deploy/k3s/config-global.yaml"

# 1. Check if files exist
[[ -f "$CLUSTER_STATE" ]] || { err "CLUSTER_STATE.md not found at $CLUSTER_STATE"; exit 1; }
[[ -f "$CONFIG_GLOBAL" ]] || { warn "config-global.yaml not found at $CONFIG_GLOBAL"; }

log "Starting Cluster Drift Audit..."

# 2. Extract expected nodes from CLUSTER_STATE.md (only from the Cluster Nodes section)
log "Parsing CLUSTER_STATE.md for expected nodes..."
# Extract the table under "## Cluster Nodes"
EXPECTED_NODES=$(sed -n '/## Cluster Nodes/,/##/p' "$CLUSTER_STATE" | grep "|" | grep -vE "Role|---|##" | awk -F "|" '{print $3}' | tr -d ' ' | grep -v "^$" | sort -u)

# 3. Get live nodes
log "Fetching live node list..."
LIVE_NODES=$(kubectl get nodes --no-headers -o custom-columns=NAME:.metadata.name | sort -u)

# 4. Compare Node List
log "Comparing node membership..."
for node in $EXPECTED_NODES; do
    if ! echo "$LIVE_NODES" | grep -q "^$node$"; then
        warn "Node '$node' defined in CLUSTER_STATE.md but NOT found in live cluster."
    else
        ok "Node '$node' is documented and live."
    fi
done

for node in $LIVE_NODES; do
    if ! echo "$EXPECTED_NODES" | grep -q "^$node$"; then
        warn "Live node '$node' found but NOT documented in CLUSTER_STATE.md."
    fi
done

# 5. Verify IP consistency (if config-global exists)
if [[ -f "$CONFIG_GLOBAL" ]]; then
    log "Verifying IP consistency with config-global.yaml..."
    
    # We use a state machine in the while loop for more robust parsing
    CURR_NAME=""
    while read -r line; do
        if [[ "$line" =~ name:[[:space:]]*\"?([^\"]+)\"? ]]; then
            CURR_NAME="${BASH_REMATCH[1]}"
        fi
        if [[ "$line" =~ ip:[[:space:]]*\"?([^\"]+)\"? ]]; then
            CURR_IP="${BASH_REMATCH[1]}"
            if [[ -n "$CURR_NAME" ]]; then
                LIVE_IP=$(kubectl get node "$CURR_NAME" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)
                if [[ -n "$LIVE_IP" ]]; then
                    if [[ "$CURR_IP" != "$LIVE_IP" ]]; then
                        err "IP Drift detected for node '$CURR_NAME': Config=$CURR_IP, Live=$LIVE_IP"
                    else
                        ok "Node '$CURR_NAME' IP alignment: $LIVE_IP"
                    fi
                else
                    warn "Could not fetch live IP for configured node '$CURR_NAME'."
                fi
                CURR_NAME="" # Reset for next node
            fi
        fi
    done < <(grep -A100 "nodes:" "$CONFIG_GLOBAL")
fi

# 6. Verify Critical Labels
log "Verifying hardware labels (DRY/SOTA)..."
TARGET_LABELS=(
    "fluxibri.ai/gpu-enabled"
    "fluxibri.ai/architecture"
    "fluxibri.ai/tier"
)

for node in $LIVE_NODES; do
    for label in "${TARGET_LABELS[@]}"; do
        VAL=$(kubectl get node "$node" -o jsonpath="{.metadata.labels['$label']}" 2>/dev/null || true)
        if [[ -z "$VAL" ]]; then
            warn "Node '$node' is missing critical label: $label"
        fi
    done
done

log "Audit complete."
