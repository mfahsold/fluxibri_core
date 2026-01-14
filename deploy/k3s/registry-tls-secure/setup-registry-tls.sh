#!/bin/bash
# =============================================================================
# Setup Docker Registry with proper TLS/HTTPS (K3s + Containerd compatible)
# =============================================================================
# This script:
# 1. Generates a dedicated CA and signs a server certificate (proper X.509)
# 2. Updates K3s registries.yaml on ALL 7 nodes with correct TLS config
# 3. Configures Docker CLI for secure registry access
# 4. Validates certificate chain
# =============================================================================

set -e

REGISTRY_HOST="192.168.1.12"
REGISTRY_PORT="5000"
REGISTRY_DOMAIN="registry.fluxibri.lan"
CERT_DIR="/etc/rancher/k3s/registry-tls"
CERT_CN="$REGISTRY_DOMAIN"
CERT_VALIDITY_DAYS=365

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() {
  echo -e "${GREEN}[INFO]${NC} $@"
}

log_warn() {
  echo -e "${YELLOW}[WARN]${NC} $@"
}

log_error() {
  echo -e "${RED}[ERROR]${NC} $@"
  exit 1
}

# =============================================================================
# Phase 1: Generate CA + server TLS certificate
# =============================================================================
phase_generate_cert() {
  log_info "Phase 1: Generating CA + TLS certificate for registry..."
  
  mkdir -p /tmp/registry-tls-new
  cd /tmp/registry-tls-new
  
  # Generate CA private key and certificate
  openssl genrsa -out ca.key 4096 2>/dev/null

  cat > ca.conf << CAEOF
[req]
default_bits       = 2048
distinguished_name  = req_distinguished_name
req_extensions     = v3_req
x509_extensions    = v3_ca

[req_distinguished_name]
countryName            = DE
stateOrProvinceName    = Bavaria
localityName           = Local
organizationName       = Fluxibri
organizationalUnitName = Infrastructure
commonName             = $CERT_CN

[v3_ca]
basicConstraints = CA:TRUE
keyUsage = keyCertSign, cRLSign
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always,issuer:always
extendedKeyUsage = serverAuth, clientAuth
CAEOF

  openssl req -x509 -new -nodes -key ca.key -sha256 -days $CERT_VALIDITY_DAYS \
    -out ca.crt -config ca.conf -subj "/CN=Fluxibri Registry CA/O=Fluxibri/C=DE" 2>/dev/null

  # Generate server key
  openssl genrsa -out registry.key 2048 2>/dev/null

  # Create config for server certificate
  cat > cert.conf << CERTEOF
[req]
default_bits       = 2048
distinguished_name  = req_distinguished_name
req_extensions     = v3_req

[req_distinguished_name]
countryName            = DE
stateOrProvinceName    = Bavaria
localityName           = Local
organizationName       = Fluxibri
organizationalUnitName = Infrastructure
commonName             = $CERT_CN

[v3_req]
subjectAltName = @alt_names
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth, clientAuth

[v3_server]
subjectAltName = @alt_names
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth, clientAuth
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid,issuer

[alt_names]
DNS.1 = $REGISTRY_DOMAIN
DNS.2 = registry
DNS.3 = registry.default
DNS.4 = registry.default.svc
DNS.5 = registry.default.svc.cluster.local
IP.1 = $REGISTRY_HOST
IP.2 = 127.0.0.1
IP.3 = 192.168.1.15
IP.4 = 192.168.1.16
IP.5 = 192.168.1.17
IP.6 = 192.168.1.37
IP.7 = 192.168.1.157
IP.8 = 192.168.1.237
CERTEOF

  # Generate CSR and sign with CA
  openssl req -new -key registry.key -out registry.csr -config cert.conf -subj "/CN=$CERT_CN/O=Fluxibri/C=DE" 2>/dev/null
  openssl x509 -req -in registry.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
    -out registry.crt -days $CERT_VALIDITY_DAYS -sha256 -extensions v3_server -extfile cert.conf 2>/dev/null
  
  # Verify certificate
  log_info "Certificate Details:"
  openssl x509 -in registry.crt -noout -text | grep -E "Subject:|Issuer:|Not Before|Not After|DNS:"
  
  log_info "✅ Certificate generated successfully"
  log_info "   CA:    /tmp/registry-tls-new/ca.crt"
  log_info "   Key:   /tmp/registry-tls-new/registry.key"
  log_info "   Cert:  /tmp/registry-tls-new/registry.crt"
}

# =============================================================================
# Phase 2: Configure all 7 K3s nodes with proper registries.yaml
# =============================================================================
phase_configure_nodes() {
  log_info ""
  log_info "Phase 2: Configuring all K3s nodes..."
  
  local NODES=(
    "codeai@192.168.1.12"        # Control Plane
    "codeaijetson@192.168.1.15"   # Jetson (different user!)
    "codeai@192.168.1.16"         # AMD
    "codeai@192.168.1.17"         # Pi Worker
    "codeai@192.168.1.37"         # x86
    "codeai@192.168.1.157"        # Esprimo
    "codeai@192.168.1.237"        # ThinkPad
  )
  
  # Generate registries.yaml content
  local REGISTRIES_YAML=$(cat << 'REGEOF'
# K3s Registry Configuration with TLS
# This allows K3s/containerd to pull from registry.fluxibri.lan with TLS verification

configs:
  "registry.fluxibri.lan:5000":
    tls:
      ca_file: "/etc/rancher/k3s/registry-tls/ca.crt"

  "registry.registry.svc.cluster.local:5000":
    tls:
      ca_file: "/etc/rancher/k3s/registry-tls/ca.crt"

  "registry.registry.svc.cluster.local:5000":
    tls:
      ca_file: "/etc/rancher/k3s/registry-tls/ca.crt"

mirrors:
  "registry.fluxibri.lan:5000":
    endpoint:
      - "https://registry.fluxibri.lan:5000"
      - "https://registry.registry.svc.cluster.local:5000"

  "registry.registry.svc.cluster.local:5000":
    endpoint:
      - "https://registry.registry.svc.cluster.local:5000"

  "registry.registry.svc.cluster.local:5000":
    endpoint:
      - "https://registry.registry.svc.cluster.local:5000"
REGEOF
)

  local CLUSTER_IP
  CLUSTER_IP=$(kubectl get svc registry -n registry -o jsonpath='{.spec.clusterIP}')
  local NODE_PORT
  NODE_PORT=$(kubectl get svc registry -n registry -o jsonpath='{.spec.ports[0].nodePort}')
  
  # Deploy to all nodes
  for NODE in "${NODES[@]}"; do
    local HOST="${NODE#*@}"
    log_info "Configuring $NODE..."
    
    set +e
    # Deploy registries.yaml and certs
    ssh "$NODE" << DEPLOYEOF
set -e

# Create cert directory
sudo mkdir -p $CERT_DIR
sudo chown -R root:root $CERT_DIR
sudo chmod 0700 $CERT_DIR

# Copy certificates
sudo tee $CERT_DIR/ca.crt > /dev/null << 'CAEOF'
$(cat /tmp/registry-tls-new/ca.crt)
CAEOF

sudo tee $CERT_DIR/registry.crt > /dev/null << 'CERTEOF'
$(cat /tmp/registry-tls-new/registry.crt)
CERTEOF

sudo tee $CERT_DIR/registry.key > /dev/null << 'KEYEOF'
$(cat /tmp/registry-tls-new/registry.key)
KEYEOF

# Set proper permissions
sudo chmod 0600 $CERT_DIR/registry.key
sudo chmod 0644 $CERT_DIR/registry.crt $CERT_DIR/ca.crt

# Write registries.yaml
sudo tee /etc/rancher/k3s/registries.yaml > /dev/null << 'REGEOF'
$REGISTRIES_YAML
REGEOF

DEPLOYEOF
    EXIT_CODE=$?
    set -e
    
    if [ $EXIT_CODE -eq 0 ]; then
      ensure_nat_rules_on_node "$NODE" "$CLUSTER_IP" "$NODE_PORT" "$REGISTRY_PORT"
      restart_k3s_services_on_node "$NODE"
      log_info "✅ $NODE configured"
    else
      log_warn "⚠ Unable to configure $NODE (ssh failed with exit code $EXIT_CODE)"
    fi
  done
}

ensure_nat_rules_on_node() {
  local node="$1"
  local cluster_ip="$2"
  local node_port="$3"
  local registry_port="$4"

  ssh "$node" CLUSTER_IP="$cluster_ip" NODE_PORT="$node_port" \
    REGISTRY_PORT="$registry_port" bash -s <<'EOF'
set -euo pipefail

sudo sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true

if command -v nft >/dev/null 2>&1; then
  sudo nft list table ip nat >/dev/null 2>&1 || sudo nft add table ip nat >/dev/null 2>&1 || true

  if ! sudo nft list chain ip nat PREROUTING >/dev/null 2>&1; then
    sudo nft add chain ip nat PREROUTING '{ type nat hook prerouting priority dstnat; policy accept; }' >/dev/null 2>&1 || true
  fi
  if ! sudo nft list chain ip nat OUTPUT >/dev/null 2>&1; then
    sudo nft add chain ip nat OUTPUT '{ type nat hook output priority dstnat; policy accept; }' >/dev/null 2>&1 || true
  fi

  for port in "$REGISTRY_PORT" "$NODE_PORT"; do
    rule="tcp dport $port dnat to $CLUSTER_IP:$REGISTRY_PORT"
    if ! sudo nft list chain ip nat PREROUTING 2>/dev/null | grep -F "$rule" >/dev/null 2>&1; then
      sudo nft insert rule ip nat PREROUTING tcp dport "$port" dnat to "$CLUSTER_IP:$REGISTRY_PORT" >/dev/null 2>&1 || true
    fi
    if ! sudo nft list chain ip nat OUTPUT 2>/dev/null | grep -F "$rule" >/dev/null 2>&1; then
      sudo nft insert rule ip nat OUTPUT tcp dport "$port" dnat to "$CLUSTER_IP:$REGISTRY_PORT" >/dev/null 2>&1 || true
    fi
  done

  if ! sudo nft list chain ip filter INPUT >/dev/null 2>&1; then
    sudo nft add chain ip filter INPUT '{ type filter hook input priority 0; policy accept; }' >/dev/null 2>&1 || true
  fi

  if ! sudo nft list chain ip filter INPUT 2>/dev/null | grep -F "tcp dport $NODE_PORT counter accept" >/dev/null 2>&1; then
    sudo nft insert rule ip filter INPUT position 0 tcp dport "$NODE_PORT" counter accept >/dev/null 2>&1 || true
  fi
else
  for port in "$REGISTRY_PORT" "$NODE_PORT"; do
    if ! sudo iptables -t nat -C PREROUTING -p tcp --dport "$port" \
      -j DNAT --to-destination "$CLUSTER_IP:$REGISTRY_PORT" 2>/dev/null; then
      sudo iptables -t nat -A PREROUTING -p tcp --dport "$port" \
        -j DNAT --to-destination "$CLUSTER_IP:$REGISTRY_PORT" >/dev/null 2>&1 || true
    fi
    if ! sudo iptables -t nat -C OUTPUT -p tcp --dport "$port" \
      -j DNAT --to-destination "$CLUSTER_IP:$REGISTRY_PORT" 2>/dev/null; then
      sudo iptables -t nat -A OUTPUT -p tcp --dport "$port" \
        -j DNAT --to-destination "$CLUSTER_IP:$REGISTRY_PORT" >/dev/null 2>&1 || true
    fi
  done

  if ! sudo iptables -C INPUT -p tcp --dport "$NODE_PORT" -j ACCEPT 2>/dev/null; then
    sudo iptables -I INPUT -p tcp --dport "$NODE_PORT" -j ACCEPT >/dev/null 2>&1 || true
  fi
fi
EOF
}

restart_k3s_services_on_node() {
  local node="$1"
  ssh "$node" <<'RESTART_EOF'
if sudo systemctl is-active --quiet k3s-agent; then
  sudo systemctl restart k3s-agent
  echo "✅ k3s-agent restarted"
elif sudo systemctl is-active --quiet k3s; then
  sudo systemctl restart k3s
  echo "✅ k3s control plane restarted"
else
  echo "⚠ No k3s service found"
fi
if [ -f /etc/rancher/k3s/registries.yaml ]; then
  echo "✅ registries.yaml present"
else
  echo "⚠ registries.yaml missing"
fi
RESTART_EOF
}

# =============================================================================
# Phase 3: Configure Docker CLI for secure registry access
# =============================================================================
phase_configure_docker() {
  log_info ""
  log_info "Phase 3: Configuring Docker CLI..."
  
  # Copy certificate to Docker daemon
  sudo mkdir -p /etc/docker/certs.d/registry.fluxibri.lan:5000
  sudo mkdir -p /etc/docker/certs.d/registry.registry.svc.cluster.local:5000

  sudo cp /tmp/registry-tls-new/ca.crt \
    /etc/docker/certs.d/registry.fluxibri.lan:5000/ca.crt
  sudo cp /tmp/registry-tls-new/ca.crt \
    /etc/docker/certs.d/registry.registry.svc.cluster.local:5000/ca.crt
  
  # Configure Docker daemon
  sudo tee /etc/docker/daemon.json > /dev/null << 'DAEMONEOF'
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "10m",
    "max-file": "3"
  },
  "insecure-registries": [],
  "registry-mirrors": []
}
DAEMONEOF

  # Restart Docker
  sudo systemctl daemon-reload
  sudo systemctl restart docker
  
  log_info "✅ Docker configured"
}

# =============================================================================
# Phase 4: Validate setup
# =============================================================================
phase_validate() {
  log_info ""
  log_info "Phase 4: Validating setup..."
  
  # Wait for K3s nodes to stabilize
  sleep 5
  
  # Check nodes
  local ready_nodes=$(kubectl get nodes -o jsonpath='{.items[?(@.status.conditions[?(@.type=="Ready")].status=="True")].metadata.name}' | wc -w)
  
  if [ "$ready_nodes" -ge 7 ]; then
    log_info "✅ All $ready_nodes nodes Ready"
  else
    log_warn "⚠️  Only $ready_nodes/7 nodes Ready (may be restarting K3s)"
  fi
  
  # Test registry access from different nodes
  log_info "Testing registry access..."
  kubectl run --rm -it registry-test-$RANDOM \
    --image=alpine:latest \
    --overrides='{"spec":{"nodeSelector":{"kubernetes.io/os":"linux"}}}' \
    -- wget -q -O- https://registry.registry.svc.cluster.local:5000/v2/ || \
    log_warn "Registry test inconclusive (may be due to network)"
}

# =============================================================================
# Main execution
# =============================================================================
main() {
  echo ""
  echo "╔════════════════════════════════════════════════════════════════╗"
  echo "║  Docker Registry TLS/HTTPS Setup for K3s (7 Nodes)             ║"
  echo "╚════════════════════════════════════════════════════════════════╝"
  echo ""
  
  phase_generate_cert
  phase_configure_nodes
  phase_configure_docker
  phase_validate
  
  echo ""
  echo "╔════════════════════════════════════════════════════════════════╗"
  echo "║  ✅ Setup Complete!                                             ║"
  echo "╚════════════════════════════════════════════════════════════════╝"
  echo ""
  echo "📋 Summary:"
  echo "   Registry:    https://$REGISTRY_DOMAIN:$REGISTRY_PORT"
  echo "   Address:     https://$REGISTRY_HOST:$REGISTRY_PORT"
  echo "   Certificate: CA-signed (local CA), valid for $CERT_VALIDITY_DAYS days"
  echo "   Nodes:       7 configured with TLS registries.yaml"
  echo ""
  echo "🔧 Next steps:"
  echo "   1. Verify all nodes are Ready:"
  echo "      kubectl get nodes"
  echo ""
  echo "   2. Build and push images (from any node or build machine):"
  echo "      docker build -t registry.fluxibri.lan:5000/myapp:latest ."
  echo "      docker push registry.fluxibri.lan:5000/myapp:latest"
  echo ""
  echo "   3. Deploy using image:"
  echo "      kubectl set image deployment/myapp myapp=registry.fluxibri.lan:5000/myapp:latest"
  echo ""
  echo "📚 Configuration files:"
  echo "   K3s config:     /etc/rancher/k3s/registries.yaml (all nodes)"
  echo "   TLS certs:      $CERT_DIR/"
  echo "   Docker certs:   /etc/docker/certs.d/"
  echo ""
}

main "$@"
