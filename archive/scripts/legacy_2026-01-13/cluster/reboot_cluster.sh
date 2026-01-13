#!/bin/bash
set -e

INVENTORY_FILE="$(dirname "$0")/inventory.csv"

if [ ! -f "$INVENTORY_FILE" ]; then
    echo "Error: Inventory file not found at $INVENTORY_FILE"
    exit 1
fi

echo "Starting cluster reboot sequence..."

# Function to reboot a node
reboot_node() {
    local ip=$1
    local user=$2
    local hostname=$3

    # Check if it's the local machine by checking all network interfaces
    if ip addr show | grep -q "inet $ip/"; then
        echo "⚠️  Skipping local machine ($hostname - $ip) to prevent session disconnect."
        echo "   Please reboot this machine manually when ready."
        return
    fi

    echo "🔄 Rebooting $hostname ($ip) as user $user..."
    
    # We use '|| true' because ssh will return non-zero when the connection is closed by the reboot
    ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -t "$user@$ip" "sudo reboot" 2>/dev/null || true
}

# Main loop using FD 3 to prevent ssh from eating the loop input
while IFS=, read -r ip user role hostname_hint labels <&3; do
    # Skip header
    if [[ "$ip" == "ip" ]]; then continue; fi
    
    # Trim whitespace
    ip=$(echo "$ip" | xargs)
    user=$(echo "$user" | xargs)
    hostname_hint=$(echo "$hostname_hint" | xargs)

    if [ -n "$ip" ]; then
        reboot_node "$ip" "$user" "$hostname_hint"
    fi
done 3< "$INVENTORY_FILE"

echo "✅ Remote reboot commands issued."
