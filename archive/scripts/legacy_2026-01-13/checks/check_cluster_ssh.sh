#!/bin/bash
#
# This script performs a health check on the cluster's SSH connectivity.
# It verifies that the current machine can connect to all defined nodes
# and that the master node can connect to all worker nodes.

# ==============================================================================
# --- Cluster Configuration ---
# Define all your cluster nodes here.
# The script will automatically determine roles based on these arrays.
# DNS-first pattern: Load from .env if available, fallback to defaults
# ==============================================================================

# Source .env if available
if [ -f "$(dirname "$0")/../../.env" ]; then
    source "$(dirname "$0")/../../.env" 2>/dev/null || true
fi

# The node that orchestrates the swarm
# Use K3S_CONTROL_PLANE_IP from environment or fallback
MASTER_IP="${K3S_CONTROL_PLANE_IP:-192.168.1.12}"
MASTER_USER="${CLUSTER_SSH_USER:-codeai}"
MASTER_NODE="${MASTER_USER}@${MASTER_IP}"

# All worker nodes that should join the swarm
# Override in .env as: WORKER_NODES="user1@ip1 user2@ip2"
if [ -n "${WORKER_NODES:-}" ]; then
    IFS=' ' read -r -a WORKER_NODES_ARRAY <<< "$WORKER_NODES"
else
    WORKER_NODES_ARRAY=(
        "codeai@192.168.1.215"
        "codeaijetson@192.168.1.155"
    )
fi

# The local machine from which this script is run (the control node)
# This is used to test master -> control node connectivity.
CONTROL_NODE="${CLUSTER_SSH_CONTROL_NODE:-codeai@192.168.1.37}"

# ==============================================================================
# --- Script Logic ---
# (No changes should be needed below this line)
# ==============================================================================

# Combine all nodes for initial checks from the control node
ALL_NODES=("$MASTER_NODE" "${WORKER_NODES_ARRAY[@]}")

# --- Helper Functions ---
# Function to print colored output
print_status() {
    local status=$1
    local message=$2
    if [ "$status" == "SUCCESS" ]; then
        echo -e "  [ \e[32mSUCCESS\e[0m ] $message"
    elif [ "$status" == "FAILURE" ]; then
        echo -e "  [ \e[31mFAILURE\e[0m ] $message"
    elif [ "$status" == "SKIPPED" ]; then
        echo -e "  [ \e[33mSKIPPED\e[0m ] $message"
    fi
}

# Function to test SSH connection
test_ssh() {
    local source_desc=$1
    local target_user_host=$2
    local ssh_options="-o BatchMode=yes -o ConnectTimeout=5"

    # Don't test connecting to self
    if [[ "$source_desc" == *"$target_user_host"* || ("$source_desc" == "Control Node" && "$target_user_host" == "$CONTROL_NODE") ]]; then
        print_status "SKIPPED" "Connection from $source_desc to itself."
        return
    fi

    echo "  - Testing connection from $source_desc to $target_user_host..."
    
    # If the source is the control node, execute directly
    if [ "$source_desc" == "Control Node" ]; then
        if ssh $ssh_options "$target_user_host" "hostname" &> /dev/null; then
            print_status "SUCCESS" "Control Node -> $target_user_host"
        else
            print_status "FAILURE" "Control Node -> $target_user_host. Check SSH keys or host availability."
        fi
    else # If the source is a remote node, execute via SSH
        source_user_host=$(echo "$source_desc" | sed -E 's/.* \((.*)\)/\1/')
        if ssh $ssh_options "$source_user_host" "ssh $ssh_options $target_user_host 'hostname'" &> /dev/null; then
            print_status "SUCCESS" "$source_desc -> $target_user_host"
        else
            print_status "FAILURE" "$source_desc -> $target_user_host. Check SSH keys or host availability."
        fi
    fi
}

# --- Main Execution ---
echo "🚀 Starting SSH Connectivity Check for the Cluster..."
echo ""

# Part 1: Test connections FROM this control node
echo "--- Part 1: Testing connections from Control Node ($CONTROL_NODE) ---"
for node in "${ALL_NODES[@]}"; do
    test_ssh "Control Node" "$node"
done
echo ""

# Part 2: Test connections FROM the master node
echo "--- Part 2: Testing connections from Master Node ($MASTER_NODE) ---"
# First, check if we can even reach the master
if ! ssh -o BatchMode=yes -o ConnectTimeout=5 "$MASTER_NODE" "exit" &> /dev/null; then
    print_status "FAILURE" "Cannot connect to Master Node. Aborting subsequent tests."
else
    print_status "SUCCESS" "Connection to Master Node is OK."
    # Test master to all other nodes (including this control node)
    ALL_TARGETS=("${WORKER_NODES_ARRAY[@]}" "$CONTROL_NODE")
    for target in "${ALL_TARGETS[@]}"; do
        test_ssh "Master Node ($MASTER_NODE)" "$target"
    done
fi
echo ""

echo "✅ SSH Connectivity Check Complete."
