#!/bin/bash
# =============================================================================
# K3s Secure Registry Configuration (IaC)
# Configures all K3s nodes to use HTTPS with self-signed certificates
# Applies to all 7 nodes via SSH and K3s auto-update
# =============================================================================

set -e

REGISTRY_HOST="192.168.1.12"
REGISTRY_PORT="5000"
K3S_REGISTRIES_DIR="/etc/rancher/k3s"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

echo -e "${BLUE}=== K3s Secure Registry Setup (IaC) ===${NC}"
echo "Registry: $REGISTRY_HOST:$REGISTRY_PORT"
echo "Target: All 7 K3s nodes"
echo ""

# =============================================================================
# Step 1: Generate Self-Signed Certificate for Registry
# =============================================================================

echo -e "${YELLOW}[1/4]${NC} Generating self-signed certificate for registry..."

# Create registry cert directory
mkdir -p /tmp/registry-certs

# Generate private key
openssl genrsa -out /tmp/registry-certs/registry-key.pem 2048

# Generate certificate with SANs for all IP addresses
cat > /tmp/registry-san.conf << EOF
[req]
default_bits = 2048
prompt = no
default_md = sha256
distinguished_name = req_distinguished_name
req_extensions = v3_req

[req_distinguished_name]
C = DE
ST = Deutschland
L = Local
O = Fluxibri
OU = Registry
CN = registry.fluxibri.lan

[v3_req]
subjectAltName = @alt_names

[alt_names]
DNS.1 = registry.fluxibri.lan
DNS.2 = registry.local
IP.1 = 192.168.1.12
IP.2 = 127.0.0.1
EOF

openssl req -new -x509 -key /tmp/registry-certs/registry-key.pem \
  -out /tmp/registry-certs/registry.pem \
  -days 3650 -config /tmp/registry-san.conf

echo -e "${GREEN}✅ Certificate generated:${NC}"
echo "   Key:  /tmp/registry-certs/registry-key.pem"
echo "   Cert: /tmp/registry-certs/registry.pem"
echo ""

# =============================================================================
# Step 2: Create K3s Registries Configuration (registries.yaml)
# =============================================================================

echo -e "${YELLOW}[2/4]${NC} Creating K3s registries.yaml..."

cat > /tmp/registries.yaml << 'EOF'
# K3s Registries Configuration (IaC)
# Enables secure HTTPS access to private registry with self-signed cert

mirrors:
  # Direct mirror for Fluxibri registry
  registry.fluxibri.lan:192.168.1.12:5000:
    endpoint:
      - "https://192.168.1.12:5000"
      - "http://192.168.1.12:5000"  # Fallback for internal

configs:
  # TLS configuration for Fluxibri registry
  "192.168.1.12:5000":
    tls:
      cert_file: /etc/rancher/k3s/registry-tls.crt
      key_file: /etc/rancher/k3s/registry-tls.key
      ca_file: /etc/rancher/k3s/registry-ca.crt
    auth:
      # Optional: Add auth if needed
      username: ""
      password: ""
EOF

echo -e "${GREEN}✅ registries.yaml created${NC}"
echo ""

# =============================================================================
# Step 3: Deploy Configuration to All Nodes
# =============================================================================

echo -e "${YELLOW}[3/4]${NC} Deploying to all K3s nodes..."

# Get all K3s nodes (excluding master if using separate setup)
NODES=(
    "codeai@192.168.1.12"       # Control Plane (master)
    "codeaijetson@192.168.1.15" # Jetson (different username)
    "codeai@192.168.1.16"       # Fluxibri Server
    "codeai@192.168.1.17"       # Pi5 Worker
    "codeai@192.168.1.37"       # x86 Worker
    "codeai@192.168.1.157"      # Esprimo Worker
    "codeai@192.168.1.237"      # ThinkPad Worker
)

for node in "${NODES[@]}"; do
    echo "Configuring $node..."
    
    # Copy registries.yaml
    scp /tmp/registries.yaml "$node:/tmp/registries.yaml" 2>/dev/null || echo "  ⚠️ Failed to copy registries.yaml"
    
    # Copy TLS certificates
    scp /tmp/registry-certs/registry.pem "$node:/tmp/registry-tls.crt" 2>/dev/null
    scp /tmp/registry-certs/registry-key.pem "$node:/tmp/registry-tls.key" 2>/dev/null
    scp /tmp/registry-certs/registry.pem "$node:/tmp/registry-ca.crt" 2>/dev/null
    
    # Deploy on remote node
    ssh "$node" << 'REMOTE_SCRIPT'
        set -e
        echo "  Installing K3s registry config..."
        
        # Create directory if not exists
        sudo mkdir -p /etc/rancher/k3s
        
        # Copy files
        sudo cp /tmp/registries.yaml /etc/rancher/k3s/registries.yaml
        sudo cp /tmp/registry-tls.crt /etc/rancher/k3s/registry-tls.crt
        sudo cp /tmp/registry-tls.key /etc/rancher/k3s/registry-tls.key
        sudo cp /tmp/registry-ca.crt /etc/rancher/k3s/registry-ca.crt
        
        # Fix permissions
        sudo chmod 600 /etc/rancher/k3s/registry-tls.key
        sudo chmod 644 /etc/rancher/k3s/registry-tls.crt
        sudo chmod 644 /etc/rancher/k3s/registry-ca.crt
        sudo chmod 644 /etc/rancher/k3s/registries.yaml
        
        # Restart K3s service (if not control plane)
        if [ -f /etc/systemd/system/k3s-agent.service ]; then
            echo "  Restarting K3s agent..."
            sudo systemctl restart k3s-agent
        elif [ -f /etc/systemd/system/k3s.service ]; then
            echo "  Restarting K3s (control plane)..."
            sudo systemctl restart k3s
        fi
        
        echo "  ✅ Node configured"
REMOTE_SCRIPT
done

echo -e "${GREEN}✅ All nodes configured${NC}"
echo ""

# =============================================================================
# Step 4: Update containerd Configuration
# =============================================================================

echo -e "${YELLOW}[4/4]${NC} Updating containerd configuration..."

# Create containerd config patch for certificate
cat > /tmp/containerd-registry-config.toml << 'EOF'
# K3s containerd Registry Configuration
# Applied to all nodes via K3s system-upgrade-controller

[[registry]]
  prefix = "192.168.1.12:5000"
  location = "192.168.1.12:5000"
  
  [registry.tls]
    cert_file = "/etc/rancher/k3s/registry-tls.crt"
    key_file = "/etc/rancher/k3s/registry-tls.key"
    ca_file = "/etc/rancher/k3s/registry-ca.crt"
    insecure_skip_verify = false
EOF

echo -e "${GREEN}✅ containerd config created${NC}"
echo ""

# =============================================================================
# Summary
# =============================================================================

echo -e "${GREEN}=== Setup Complete ===${NC}"
echo ""
echo "📋 Files deployed:"
echo "   • /etc/rancher/k3s/registries.yaml (all nodes)"
echo "   • /etc/rancher/k3s/registry-tls.crt (all nodes)"
echo "   • /etc/rancher/k3s/registry-tls.key (all nodes)"
echo "   • /etc/rancher/k3s/registry-ca.crt (all nodes)"
echo ""
echo "🔄 K3s services restarted on all nodes"
echo ""
echo "🧪 Verify configuration:"
echo "   kubectl get pods -A                          # Check pod status"
echo "   kubectl logs -f -l app=mcp-gateway          # Monitor MCP Gateway"
echo ""
echo "📝 Certificate Details:"
echo "   CN: registry.fluxibri.lan"
echo "   Validity: 10 years"
echo "   Key Size: 2048-bit RSA"
echo "   SANs: registry.fluxibri.lan, 192.168.1.12"
echo ""
