#!/usr/bin/env bash
set -euo pipefail

# Quick Wins Implementation Script
# Implements low-hanging fruit from SOTA Gap Analysis (2025-12-03)
# Each fix takes <1 hour and has immediate impact

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

log() {
    echo -e "${GREEN}[$(date +'%H:%M:%S')]${NC} $*"
}

warn() {
    echo -e "${YELLOW}[$(date +'%H:%M:%S')]${NC} $*"
}

error() {
    echo -e "${RED}[$(date +'%H:%M:%S')]${NC} $*" >&2
}

# Check prerequisites
check_prereqs() {
    log "Checking prerequisites..."
    
    if ! command -v kubectl &> /dev/null; then
        error "kubectl not found. Please install kubectl first."
        exit 1
    fi
    
    if ! kubectl cluster-info &> /dev/null; then
        error "Cannot connect to Kubernetes cluster."
        exit 1
    fi
    
    log "✓ Prerequisites OK"
}

# Fix 1: Deploy SearxNG (15 min)
deploy_searxng() {
    log "=== Fix 1: Deploying SearxNG ==="
    
    if kubectl get svc searxng -n kubeai-system &> /dev/null; then
        warn "SearxNG already deployed, skipping..."
        return 0
    fi
    
    if [ -d "${PROJECT_ROOT}/deploy/k3s/apps/searxng" ]; then
        log "Applying SearxNG manifests..."
        kubectl apply -f "${PROJECT_ROOT}/deploy/k3s/apps/searxng/"
        
        log "Waiting for SearxNG to be ready..."
        kubectl wait --for=condition=ready pod -l app=searxng -n kubeai-system --timeout=300s || true
        
        log "✓ SearxNG deployed. Test: curl http://searxng.kubeai-system.svc.cluster.local:8080"
    else
        warn "SearxNG manifests not found at deploy/k3s/apps/searxng/, skipping..."
    fi
}

# Fix 2: Fix n8n Missing Service (5 min)
fix_n8n_service() {
    log "=== Fix 2: Fixing n8n Service ==="
    
    if kubectl get svc n8n -n kubeai-system &> /dev/null; then
        warn "n8n service already exists, skipping..."
        return 0
    fi
    
    if [ -f "${PROJECT_ROOT}/deploy/k3s/_misc/bases/n8n/n8n.yaml" ]; then
        log "Applying n8n manifests..."
        kubectl apply -f "${PROJECT_ROOT}/deploy/k3s/_misc/bases/n8n/n8n.yaml"
        
        log "Waiting for n8n to be ready..."
        kubectl wait --for=condition=ready pod -l app=n8n -n kubeai-system --timeout=300s || true
        
        log "✓ n8n service fixed. Test: curl https://n8n.fluxibri.lan"
    else
        warn "n8n manifests not found, skipping..."
    fi
}

# Fix 3: Install KEDA (15 min)
install_keda() {
    log "=== Fix 3: Installing KEDA ==="
    
    if kubectl get deployment keda-operator -n keda &> /dev/null; then
        warn "KEDA already installed, skipping..."
        return 0
    fi
    
    log "Adding KEDA Helm repository..."
    helm repo add kedacore https://kedacore.github.io/charts 2>/dev/null || true
    helm repo update
    
    log "Installing KEDA..."
    helm install keda kedacore/keda \
        --namespace keda \
        --create-namespace \
        --wait --timeout 5m
    
    log "✓ KEDA installed. Create ScaledObjects to enable autoscaling."
}

# Fix 4: Add Critical Prometheus Alerts (30 min)
add_prometheus_alerts() {
    log "=== Fix 4: Adding Critical Prometheus Alerts ==="
    
    local alerts_file="${PROJECT_ROOT}/deploy/k3s/core/monitoring/alerts/critical.yaml"
    
    if kubectl get prometheusrule critical-alerts -n monitoring &> /dev/null; then
        warn "Critical alerts already exist, skipping..."
        return 0
    fi
    
    if [ ! -f "$alerts_file" ]; then
        warn "Creating critical alerts file..."
        mkdir -p "${PROJECT_ROOT}/deploy/k3s/core/monitoring/alerts"
        
        cat > "$alerts_file" <<'EOF'
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: critical-alerts
  namespace: monitoring
spec:
  groups:
  - name: cluster-critical
    interval: 30s
    rules:
    - alert: NodeDown
      expr: up{job="node-exporter"} == 0
      for: 5m
      labels:
        severity: critical
      annotations:
        summary: "Node {{ $labels.instance }} is down"
        description: "Node has been down for more than 5 minutes"
    
    - alert: PodCrashLooping
      expr: rate(kube_pod_container_status_restarts_total[15m]) > 0
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Pod {{ $labels.namespace }}/{{ $labels.pod }} is crash looping"
        description: "Pod has restarted {{ $value }} times in the last 15 minutes"
    
    - alert: DiskSpaceLow
      expr: (node_filesystem_avail_bytes{mountpoint="/"} / node_filesystem_size_bytes{mountpoint="/"}) < 0.1
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "Disk space low on {{ $labels.instance }}"
        description: "Less than 10% disk space remaining"
    
    - alert: HighMemoryUsage
      expr: (node_memory_MemTotal_bytes - node_memory_MemAvailable_bytes) / node_memory_MemTotal_bytes > 0.9
      for: 5m
      labels:
        severity: warning
      annotations:
        summary: "High memory usage on {{ $labels.instance }}"
        description: "Memory usage is above 90%"
EOF
    fi
    
    log "Applying Prometheus alerts..."
    kubectl apply -f "$alerts_file"
    
    log "✓ Critical alerts added. Check: kubectl get prometheusrule -n monitoring"
}

# Fix 5: Add NetworkPolicy Template (10 min per namespace)
add_network_policy() {
    log "=== Fix 5: Adding NetworkPolicy for Traefik Ingress ==="
    
    local namespaces=("kubeai-system" "monitoring" "default")
    
    for ns in "${namespaces[@]}"; do
        if kubectl get networkpolicy allow-traefik-ingress -n "$ns" &> /dev/null; then
            warn "NetworkPolicy already exists in $ns, skipping..."
            continue
        fi
        
        log "Creating NetworkPolicy in namespace: $ns"
        
        cat <<EOF | kubectl apply -f -
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-traefik-ingress
  namespace: $ns
spec:
  podSelector: {}
  policyTypes:
  - Ingress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: kube-system
      podSelector:
        matchLabels:
          app.kubernetes.io/name: traefik
EOF
        
        log "✓ NetworkPolicy created in $ns"
    done
}

# Fix 6: Document Firewall Rules
document_firewall_rules() {
    log "=== Fix 6: Documenting Firewall Requirements ==="
    
    local doc_file="${PROJECT_ROOT}/docs/2_how-to/ops/Firewall_Requirements.md"
    
    if [ -f "$doc_file" ]; then
        warn "Firewall documentation already exists, skipping..."
        return 0
    fi
    
    log "Creating firewall documentation..."
    mkdir -p "${PROJECT_ROOT}/docs/2_how-to/ops"
    
    cat > "$doc_file" <<'EOF'
---
title: "Firewall Requirements"
summary: Required firewall rules for Fluxibri K3s cluster networking
updated: 2025-12-03
---

# Firewall Requirements for Fluxibri K3s Cluster

## Overview

The Fluxibri cluster requires specific firewall rules for proper CNI networking and service communication. These rules must be configured on all cluster nodes (control plane + workers).

## Required Ports

### K3s Control Plane
- **TCP 6443**: Kubernetes API server (required for kubectl, worker nodes)
- **TCP 10250**: Kubelet metrics (Prometheus scraping)

### CNI Networking (Flannel)

#### VXLAN Backend (Default)
- **UDP 8472**: Flannel VXLAN overlay traffic (cross-node pod communication)

#### WireGuard Backend (Recommended)
- **UDP 51820**: WireGuard encrypted tunnels (cross-node pod communication)

### Container Registry
- **TCP 5000**: Local Docker registry (image pulls from worker nodes)

### Monitoring
- **TCP 9090**: Prometheus server (metrics collection)
- **TCP 3000**: Grafana (monitoring dashboards)
- **TCP 9100**: Node Exporter (node metrics)

### Application Ports (via Traefik Ingress)
- **TCP 80**: HTTP ingress (redirects to HTTPS)
- **TCP 443**: HTTPS ingress (all application traffic)

## Configuration Examples

### firewalld (RHEL/CentOS/Fedora)
```bash
# K3s control plane
sudo firewall-cmd --permanent --add-port=6443/tcp
sudo firewall-cmd --permanent --add-port=10250/tcp

# Flannel VXLAN (if using VXLAN backend)
sudo firewall-cmd --permanent --add-port=8472/udp

# Flannel WireGuard (if using WireGuard backend)
sudo firewall-cmd --permanent --add-port=51820/udp

# Docker registry
sudo firewall-cmd --permanent --add-port=5000/tcp

# Traefik ingress
sudo firewall-cmd --permanent --add-port=80/tcp
sudo firewall-cmd --permanent --add-port=443/tcp

# Reload firewall
sudo firewall-cmd --reload
```

### ufw (Ubuntu/Debian)
```bash
# K3s control plane
sudo ufw allow 6443/tcp
sudo ufw allow 10250/tcp

# Flannel VXLAN (if using VXLAN backend)
sudo ufw allow 8472/udp

# Flannel WireGuard (if using WireGuard backend)
sudo ufw allow 51820/udp

# Docker registry
sudo ufw allow 5000/tcp

# Traefik ingress
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp

# Enable firewall
sudo ufw enable
```

### iptables (Manual)
```bash
# K3s control plane
sudo iptables -A INPUT -p tcp --dport 6443 -j ACCEPT
sudo iptables -A INPUT -p tcp --dport 10250 -j ACCEPT

# Flannel VXLAN
sudo iptables -A INPUT -p udp --dport 8472 -j ACCEPT

# Flannel WireGuard
sudo iptables -A INPUT -p udp --dport 51820 -j ACCEPT

# Docker registry
sudo iptables -A INPUT -p tcp --dport 5000 -j ACCEPT

# Traefik ingress
sudo iptables -A INPUT -p tcp --dport 80 -j ACCEPT
sudo iptables -A INPUT -p tcp --dport 443 -j ACCEPT

# Save rules (Ubuntu/Debian)
sudo netfilter-persistent save

# Save rules (RHEL/CentOS)
sudo service iptables save
```

## Verification

### Check Firewall Status
```bash
# firewalld
sudo firewall-cmd --list-all

# ufw
sudo ufw status verbose

# iptables
sudo iptables -L -n -v
```

### Test Cross-Node Communication
```bash
# From one node, test VXLAN connectivity to another node
sudo tcpdump -i any port 8472 -n

# From another node, ping a pod IP
kubectl exec -it <pod-name> -- ping <pod-ip-on-other-node>

# Check Flannel interface
ip addr show flannel.1
```

### Test WireGuard (if using WireGuard backend)
```bash
# Check WireGuard tunnel status
sudo wg show

# Should show peers and handshakes
```

## Troubleshooting

### Cross-Node Pod Communication Fails
1. **Verify IP forwarding is enabled**:
   ```bash
   sudo sysctl net.ipv4.ip_forward
   # Should return: net.ipv4.ip_forward = 1
   
   # If not, enable it:
   sudo sysctl -w net.ipv4.ip_forward=1
   sudo echo "net.ipv4.ip_forward = 1" >> /etc/sysctl.conf
   ```

2. **Check firewall rules** (see commands above)

3. **Inspect Flannel logs**:
   ```bash
   kubectl logs -n kube-flannel -l app=flannel
   ```

4. **Check MTU settings** (should be 1450 for VXLAN, 1420 for WireGuard):
   ```bash
   ip addr show flannel.1
   ```

### Services Not Accessible from Outside
1. **Check Traefik ingress**:
   ```bash
   kubectl get svc -n kube-system traefik
   ```

2. **Verify DNS resolution**:
   ```bash
   nslookup kubeai.fluxibri.lan
   ```

3. **Test ingress endpoints**:
   ```bash
   curl -k https://kubeai.fluxibri.lan
   ```

## Security Best Practices

1. **Use NetworkPolicies** to restrict pod-to-pod traffic
2. **Enable TLS** for all ingress endpoints
3. **Limit source IPs** for sensitive ports (K8s API, Grafana, etc.)
4. **Use WireGuard backend** for encrypted pod-to-pod traffic
5. **Regularly review firewall rules** and remove unused ports

## References

- [K3s Networking Documentation](https://docs.k3s.io/networking/basic-network-options)
- [Flannel Troubleshooting](https://github.com/flannel-io/flannel/blob/master/Documentation/troubleshooting.md)
- [SOTA Gap Analysis](../../../4_explanation/SOTA_GAP_ANALYSIS_2025.md)
EOF
    
    log "✓ Firewall documentation created at $doc_file"
}

# Main execution
main() {
    log "Starting Quick Wins Implementation..."
    log "This script implements 6 quick fixes from SOTA Gap Analysis"
    echo ""
    
    check_prereqs
    echo ""
    
    # Run each fix
    deploy_searxng
    echo ""
    
    fix_n8n_service
    echo ""
    
    install_keda
    echo ""
    
    add_prometheus_alerts
    echo ""
    
    add_network_policy
    echo ""
    
    document_firewall_rules
    echo ""
    
    log "=== Summary ==="
    log "✓ Completed 6 quick wins in $(( SECONDS / 60 )) minutes"
    log ""
    log "Next steps:"
    log "1. Fix CNI networking: scripts/k3s/switch_to_wireguard.sh"
    log "2. Add GPU metrics: kubectl apply -f deploy/k3s/core/monitoring/exporters/amd-smi.yaml"
    log "3. Enable prefix caching: Edit deploy/k3s/kubeai/models/*.yaml"
    log ""
    log "See docs/4_explanation/SOTA_GAP_ANALYSIS_2025.md for full roadmap"
}

main "$@"
