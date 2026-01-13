#!/bin/bash
# Configure K3s nodes to trust the local container registry
# Run this script from a machine with SSH access to all nodes

set -e

# Registry configuration
REGISTRY_HOST="192.168.1.16:30500"
REGISTRY_HOST="192.168.1.12:5000"
REGISTRY_INTERNAL="registry.registry.svc.cluster.local:5000"
CA_CERT_PATH="/tmp/registry-certs/ca.crt"

# Node list - adjust to your cluster
NODES=(
    "codeai@192.168.1.12"    # raspillm8850 (control plane)
    "codeai@192.168.1.16"    # codeai-fluxibriserver
    "codeai@192.168.1.37"    # codeai-worker-amd64
    "codeaijetson@192.168.1.15"    # codeaijetson-desktop
    "matthias@192.168.1.238" # matthias-thinkpad-t14s-gen-6
    "codeai@192.168.1.17"    # pi-worker-1
)

echo "=== K3s Registry TLS Configuration ==="
echo "Registry: $REGISTRY_HOST"
echo "CA Cert:  $CA_CERT_PATH"
echo ""

# Check CA cert exists
if [ ! -f "$CA_CERT_PATH" ]; then
    echo "ERROR: CA certificate not found at $CA_CERT_PATH"
    echo "Generate certificates first using the TLS setup guide."
    exit 1
fi

# Create registries.yaml content
REGISTRIES_YAML=$(cat <<EOF
mirrors:
  "$REGISTRY_HOST":
    endpoint:
      - "https://$REGISTRY_HOST"
  "$REGISTRY_INTERNAL":
    endpoint:
      - "https://$REGISTRY_INTERNAL"
  "192.168.1.12:5000":
    endpoint:
      - "https://$REGISTRY_HOST"
configs:
  "$REGISTRY_HOST":
    tls:
      ca_file: "/etc/rancher/k3s/registry-ca.crt"
  "$REGISTRY_INTERNAL":
    tls:
      ca_file: "/etc/rancher/k3s/registry-ca.crt"
  "192.168.1.12:5000":
    tls:
      ca_file: "/etc/rancher/k3s/registry-ca.crt"
EOF
)

configure_node() {
    local node=$1
    echo ""
    echo "=== Configuring $node ==="
    
    # Test SSH connection
    if ! ssh -o ConnectTimeout=5 -o BatchMode=yes "$node" "echo 'SSH OK'" 2>/dev/null; then
        echo "  SKIP: Cannot connect to $node (SSH failed)"
        return 1
    fi
    
    # Copy CA certificate
    echo "  Copying CA certificate..."
    scp -q "$CA_CERT_PATH" "$node:/tmp/registry-ca.crt"
    ssh "$node" "sudo mv /tmp/registry-ca.crt /etc/rancher/k3s/registry-ca.crt && sudo chmod 644 /etc/rancher/k3s/registry-ca.crt"
    
    # Create registries.yaml
    echo "  Creating registries.yaml..."
    echo "$REGISTRIES_YAML" | ssh "$node" "sudo tee /etc/rancher/k3s/registries.yaml > /dev/null"
    
    # Determine if this is a server or agent node
    if ssh "$node" "systemctl is-active k3s.service" &>/dev/null; then
        echo "  Restarting k3s server..."
        ssh "$node" "sudo systemctl restart k3s"
    elif ssh "$node" "systemctl is-active k3s-agent.service" &>/dev/null; then
        echo "  Restarting k3s-agent..."
        ssh "$node" "sudo systemctl restart k3s-agent"
    else
        echo "  WARNING: Could not find k3s or k3s-agent service"
    fi
    
    echo "  ✓ Node configured successfully"
}

echo ""
echo "Starting configuration..."

for node in "${NODES[@]}"; do
    configure_node "$node" || true
done

echo ""
echo "=== Configuration Complete ==="
echo ""
echo "Verify configuration by pulling an image on any node:"
echo "  kubectl run test --rm -it --image=$REGISTRY_HOST/alpine:test -- echo 'Registry works!'"
echo ""
echo "Or check containerd can access the registry:"
echo "  ssh <node> 'sudo crictl pull $REGISTRY_HOST/alpine:test'"
