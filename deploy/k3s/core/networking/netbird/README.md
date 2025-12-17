---
title: "Netbird Mesh Network (K3s)"
summary: "Deploy Netbird mesh VPN to enable Exo multi-node discovery via UDP in K3s clusters."
updated: 2025-12-17
---

## Overview

Netbird provides a WireGuard-based mesh VPN that enables:
- **Exo Discovery**: UDP broadcast works across nodes via mesh IPs
- **Zero-config Networking**: Automatic peer discovery and routing
- **NAT Traversal**: Works across different subnets/data centers

**Architecture:**
- **Netbird Server**: Management API, Signal Server, PostgreSQL
- **Netbird Client**: DaemonSet running on all K3s nodes
- **Mesh Network**: Each node gets a `100.64.0.x` IP on `wt0` interface

## Prerequisites

1. **K3s cluster** with at least 2 nodes
2. **Nginx Ingress Controller** (for management UI, optional)
3. **cert-manager** (for TLS certificates, optional)

## Deployment Steps

### 1. Deploy Netbird Server

```bash
# Create namespace and deploy server components
kubectl apply -f deploy/k3s/core/networking/netbird/netbird-server.yaml

# Wait for all components to be ready
kubectl -n netbird-system wait --for=condition=ready pod -l app=netbird-postgres --timeout=120s
kubectl -n netbird-system wait --for=condition=ready pod -l app=netbird-management --timeout=120s
kubectl -n netbird-system wait --for=condition=ready pod -l app=netbird-signal --timeout=120s

# Verify server is running
kubectl -n netbird-system get pods
```

### 2. Generate Setup Key

The setup key is used to authenticate clients joining the mesh.

```bash
# Port-forward to management server
kubectl -n netbird-system port-forward svc/netbird-management 8080:80 &

# Generate setup key (expires in 1 year)
# Option A: Using netbirdctl (if installed locally)
netbirdctl setup-key create \
  --management-url http://localhost:8080 \
  --name k3s-cluster \
  --expires-in 8760h

# Option B: Using curl (manual API call)
curl -X POST http://localhost:8080/api/setup-keys \
  -H "Content-Type: application/json" \
  -d '{
    "name": "k3s-cluster",
    "type": "reusable",
    "expires_in": 31536000,
    "auto_groups": [],
    "usage_limit": 0
  }'

# Example output:
# {
#   "id": "abc123",
#   "key": "A1B2C3D4-E5F6-G7H8-I9J0-K1L2M3N4O5P6",
#   "name": "k3s-cluster",
#   ...
# }

# Stop port-forward
pkill -f "port-forward.*netbird-management"
```

### 3. Update Setup Key Secret

```bash
# Replace PLACEHOLDER with your actual setup key
SETUP_KEY="A1B2C3D4-E5F6-G7H8-I9J0-K1L2M3N4O5P6"  # From step 2

kubectl -n netbird-system create secret generic netbird-setup-key \
  --from-literal=setup-key="$SETUP_KEY" \
  --dry-run=client -o yaml | kubectl apply -f -
```

### 4. Deploy Netbird Client DaemonSet

```bash
# Deploy client on all nodes
kubectl apply -f deploy/k3s/core/networking/netbird/netbird-client.yaml

# Wait for client pods to start on all nodes
kubectl -n netbird-system rollout status ds/netbird-client

# Verify all nodes joined the mesh
kubectl -n netbird-system get pods -l app=netbird-client -o wide
```

### 5. Verify Mesh Connectivity

```bash
# Get mesh IPs assigned to each node
kubectl -n netbird-system exec -it ds/netbird-client -- ip addr show wt0

# Example output:
# 5: wt0: <POINTOPOINT,NOARP,UP,LOWER_UP>
#     inet 100.64.0.1/16 brd 100.64.255.255 scope global wt0

# Test connectivity between nodes (from node 1 to node 2)
NODE1_POD=$(kubectl -n netbird-system get pods -l app=netbird-client -o jsonpath='{.items[0].metadata.name}')
NODE2_MESH_IP="100.64.0.2"  # Replace with actual mesh IP from previous command

kubectl -n netbird-system exec -it "$NODE1_POD" -- ping -c 3 "$NODE2_MESH_IP"

# Should show successful ping responses
```

## Integration with Exo

Once Netbird mesh is established, Exo pods can discover each other via mesh IPs.

### Option A: Exo with Host Network (Recommended)

Exo DaemonSet uses `hostNetwork: true`, so it automatically inherits the mesh interface.

**No changes needed** - Exo's UDP discovery will automatically work over `wt0`.

### Option B: Exo with Netbird Sidecar

If not using host network, add Netbird as a sidecar container:

```yaml
spec:
  containers:
  - name: exo
    # ... exo configuration ...
  - name: netbird
    image: netbirdio/netbird:latest
    # ... same config as DaemonSet ...
    securityContext:
      capabilities:
        add: ["NET_ADMIN"]
```

### Option C: Manual Discovery (If Netbird Fails)

If Netbird is too complex, use manual peer discovery:

```bash
# Get all Exo pod IPs on mesh network
kubectl -n kubeai-system get pods -l app=exo -o wide

# Pass to Exo via --discovery-module manual
--discovery-module manual --discovery-peers "100.64.0.1:5678,100.64.0.2:5678"
```

## Verify Exo Multi-Node Discovery

```bash
# Check Exo logs for peer discovery
kubectl -n kubeai-system logs -l app=exo --tail=50 | grep -i "discover\|peer"

# Expected output:
# INFO: Discovered peer: 100.64.0.2:5678
# INFO: Connected to 2 peers in cluster

# Query Exo API to see cluster status
kubectl -n kubeai-system exec -it deploy/exo-node -- \
  curl -s http://localhost:52415/v1/models | jq '.data[] | {id, owned_by}'

# If distributed correctly, you should see models sharded across nodes
```

## Troubleshooting

### Netbird Client Fails to Start

```bash
# Check logs
kubectl -n netbird-system logs -l app=netbird-client

# Common issues:
# 1. Setup key expired → Generate new key (step 2)
# 2. Management server not ready → Wait for postgres to initialize
# 3. Privileged mode denied → Enable privileged PSP/PSA in K3s
```

### Mesh Network Not Created

```bash
# Verify wt0 interface exists
kubectl -n netbird-system exec -it ds/netbird-client -- ip link show wt0

# If missing, check kernel modules
kubectl -n netbird-system exec -it ds/netbird-client -- lsmod | grep wireguard

# WireGuard must be available (K3s includes it by default)
```

### Exo Still Can't Discover Peers

```bash
# 1. Verify Exo is using UDP on correct port
kubectl -n kubeai-system logs -l app=exo | grep "discovery\|5678"

# 2. Check if Exo pods can reach mesh network
kubectl -n kubeai-system exec -it deploy/exo-node -- ping 100.64.0.1

# 3. Verify firewall allows UDP 5678
# (K3s usually has permissive CNI, but check your network policies)

# 4. Fall back to manual discovery (Option C above)
```

## Monitoring

### Check Mesh Status

```bash
# List all peers in mesh
kubectl -n netbird-system port-forward svc/netbird-management 8080:80 &
curl -s http://localhost:8080/api/peers | jq '.[] | {name, ip, connected}'
```

### Metrics (Optional)

Netbird doesn't expose Prometheus metrics by default. For monitoring:

```bash
# Watch connection logs
kubectl -n netbird-system logs -f -l app=netbird-client

# Check bandwidth usage (from node's wt0 interface)
kubectl -n netbird-system exec -it ds/netbird-client -- \
  cat /proc/net/dev | grep wt0
```

## Cleanup

```bash
# Remove clients first
kubectl delete -f deploy/k3s/core/networking/netbird/netbird-client.yaml

# Then remove server
kubectl delete -f deploy/k3s/core/networking/netbird/netbird-server.yaml

# Delete namespace
kubectl delete namespace netbird-system
```

## Security Notes

1. **Production Setup Key**: Rotate the setup key regularly (e.g., every 90 days)
2. **Database Password**: Use a Kubernetes Secret instead of hardcoded value
3. **TLS**: Enable HTTPS for management server in production (via Ingress)
4. **Network Policies**: Restrict access to `netbird-system` namespace
5. **OIDC Integration**: For user management, configure Keycloak/Auth0 in `management.json`

## Alternative: Tailscale

If Netbird is too complex, consider Tailscale:

```bash
# Tailscale is simpler but proprietary (free for <20 devices)
helm repo add tailscale https://pkgs.tailscale.com/helmcharts
helm install tailscale tailscale/tailscale-operator -n tailscale-system --create-namespace
```

Tailscale requires an account at https://tailscale.com, but setup is easier.

## References

- Netbird Docs: https://docs.netbird.io/
- Exo Discovery: https://github.com/exo-explore/exo#discovery
- WireGuard Kernel Module: https://www.wireguard.com/
