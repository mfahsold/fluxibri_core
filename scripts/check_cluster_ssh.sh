#!/bin/bash
#
# This script performs a health check on the cluster's SSH connectivity.
# It verifies that the current machine can connect to all defined nodes
# and that the master node can connect to all worker nodes.

# --- Cluster Configuration ---
# Add all your cluster nodes here in the format "user@ip_address"
MASTER_NODE="codeai@192.168.1.13"
WORKER_NODES=(
    "codeai@192.168.1.215"
    "codeaijetson@192.168.1.155"
    "codeai@192.168.1.214"
)
# The local machine from which this script is run
CONTROL_NODE_IP="192.168.1.37"
CONTROL_NODE_USER="codeai"

ALL_NODES=("$MASTER_NODE" "${WORKER_NODES[@]}")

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
    if [[ "$source_desc" == *"$target_user_host"* || ("$source_desc" == "Control Node" && "$target_user_host" == "$CONTROL_NODE_USER@$CONTROL_NODE_IP") ]]; then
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
echo "--- Part 1: Testing connections from Control Node ($CONTROL_NODE_USER@$CONTROL_NODE_IP) ---"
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
    ALL_TARGETS=("${WORKER_NODES[@]}" "$CONTROL_NODE_USER@$CONTROL_NODE_IP")
    for target in "${ALL_TARGETS[@]}"; do
        test_ssh "Master Node ($MASTER_NODE)" "$target"
    done
fi
echo ""

echo "✅ SSH Connectivity Check Complete."
