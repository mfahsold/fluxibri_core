---
title: "Network Robustness Analysis"
summary: "Analysis of cluster networking weaknesses and improvement recommendations"
updated: 2026-01-15
---

# Network Robustness Analysis

## Current Topology

| Node | Role | Connection | IP | Status |
|------|------|------------|-----|--------|
| raspillm8850 | Control Plane | Ethernet | 192.168.1.12 | ✅ Stable |
| codeai-esprimo-q958 | Worker | Ethernet | 192.168.1.157 | ✅ Stable |
| codeai | Worker | WiFi | 192.168.1.240 | ⚠️ Variable |
| codeai-fluxibriserver | Worker (GPU) | WiFi | 192.168.1.16 | ⚠️ Variable |
| codeai-thinkpad-t14s-gen-6 | Worker | WiFi | 192.168.1.237 | ⚠️ Variable |
| codeai-worker-amd64 | Worker | WiFi | 192.168.1.37 | ⚠️ Variable |
| pi-worker-1 | Worker | WiFi | 192.168.1.17 | ⚠️ Variable |
| codeaijetson-desktop | Worker (Jetson) | WiFi | 192.168.1.15 | ⚠️ Variable |

**Summary**: 6 of 8 nodes use WiFi (75%), only 2 have Ethernet.

## Identified Weaknesses

### 1. WiFi Power Management Enabled
- **Impact**: Latency variance 50-300ms+ due to adapter sleep/wake cycles
- **Evidence**: TCP response times vary 53ms-313ms with power management on
- **After disabling**: More consistent 80-170ms range

### 2. WiFi Infrastructure Mode (AP Routing)
- **Impact**: All WiFi-to-WiFi traffic routes through access point
- **Evidence**: WiFi-to-WiFi latency 40x higher than Ethernet-to-WiFi
- **Reason**: Standard WiFi mode doesn't allow direct client-to-client communication

### 3. VXLAN Encapsulation Overhead
- **Impact**: 50-byte header per packet, UDP encapsulation unreliable on lossy links
- **Current MTU**: 1450 (flannel.1), requiring fragmentation for large packets
- **On WiFi**: Lost VXLAN packets cause TCP retransmits, compounding latency

### 4. Single Point of Failure: Control Plane
- **Impact**: If raspillm8850 goes offline, entire cluster is unavailable
- **Current state**: Only 1 control plane node

### 5. Registry Access Over Overlay Network
- **Impact**: Image pulls from registry.registry.svc require working VXLAN
- **Evidence**: GPU node timeouts during image pulls (Issue #3300)

## Measured Performance

| Path | Latency | Notes |
|------|---------|-------|
| Ethernet → Ethernet | <1ms | Optimal |
| Ethernet → WiFi Pod | 14ms | Acceptable |
| WiFi → WiFi Pod (power mgmt ON) | 53-313ms | Highly variable |
| WiFi → WiFi Pod (power mgmt OFF) | 80-170ms | More stable |

## Recommendations

### Immediate (No hardware changes)

#### 1. Disable WiFi Power Management
Add to `/etc/NetworkManager/conf.d/wifi-powersave.conf` on all WiFi nodes:
```ini
[connection]
wifi.powersave = 2
```
Or via systemd service:
```bash
# /etc/systemd/system/wifi-powersave-off.service
[Unit]
Description=Disable WiFi Power Saving
After=network.target

[Service]
Type=oneshot
ExecStart=/sbin/iwconfig wlp4s0 power off
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
```

#### 2. Switch Flannel to host-gw Backend
Since all nodes are on the same L2 segment (192.168.1.0/24), `host-gw` eliminates VXLAN overhead:

**Verification completed**: All nodes reachable at L2 (ping times 0.6-5.4ms)

To switch (requires cluster restart):
```bash
# On control plane, edit K3s config
echo 'flannel-backend: host-gw' >> /etc/rancher/k3s/config.yaml
systemctl restart k3s
# Restart k3s-agent on all workers
```

**Benefits**:
- No encapsulation overhead
- Direct routing via host routes
- Lower CPU usage
- More reliable on lossy WiFi links

**Requirement**: All nodes must remain on same L2 network

#### 3. Local Registry Mirrors
Configure each node to cache images locally (already done for GPU node):
```yaml
# /etc/rancher/k3s/registries.yaml
mirrors:
  "registry.registry.svc.cluster.local:5000":
    endpoint:
      - "http://192.168.1.12:30500"  # NodePort fallback
```

### Medium-term (Hardware changes)

#### 4. Prioritize Ethernet Connections
Connect these nodes via Ethernet (highest priority first):
1. **codeai-fluxibriserver** (GPU node) - handles compute-intensive workloads
2. **codeai** - runs CI listener pods
3. **codeai-worker-amd64** - general worker

#### 5. Add Second Control Plane Node
For HA, add `codeai-esprimo-q958` as second control plane:
```bash
# On codeai-esprimo-q958:
curl -sfL https://get.k3s.io | K3S_TOKEN=<token> sh -s - server \
  --server https://192.168.1.12:6443
```

### Long-term (Infrastructure)

#### 6. Dedicated Cluster Network
- Separate VLAN for cluster traffic
- Managed switch with QoS for K3s ports
- Dedicated WiFi AP with client isolation disabled

## Testing Commands

```bash
# Test pod connectivity with large packets
kubectl run test --rm -it --image=busybox -- ping -c 3 -s 1400 <pod-ip>

# Monitor flannel interface
watch -n 1 'ip -s link show flannel.1'

# Check VXLAN FDB entries
bridge fdb show dev flannel.1

# Test registry accessibility
curl -v http://192.168.1.12:30500/v2/
```

## Image Pre-Load for WiFi Nodes

When WiFi nodes cannot pull images due to overlay network issues, use SSH transfer:

```bash
# 1. Export from working node
ssh codeai@192.168.1.37 "docker save REGISTRY/IMAGE:TAG -o /tmp/image.tar"

# 2. Transfer via SSH
scp codeai@192.168.1.37:/tmp/image.tar codeai@WIFI_NODE:/tmp/

# 3. Import into containerd
ssh codeai@WIFI_NODE "sudo ctr -n k8s.io images import --all-platforms --digests /tmp/image.tar"

# 4. Tag for K8s
ssh codeai@WIFI_NODE "sudo ctr -n k8s.io images tag \
  REGISTRY/IMAGE:TAG \
  registry.registry.svc.cluster.local:5000/IMAGE:TAG"
```

### Pre-Load Helper Script

```bash
#!/bin/bash
# scripts/ops/preload-image-wifi-node.sh
NODE_IP=$1
IMAGE=$2
PROXY="192.168.1.37"

ssh codeai@$PROXY "docker pull $IMAGE && docker save $IMAGE" | \
  ssh codeai@$NODE_IP "sudo ctr -n k8s.io images import -"

CLUSTER_REF=$(echo $IMAGE | sed 's|192.168.1.[0-9]*:[0-9]*|registry.registry.svc.cluster.local:5000|')
ssh codeai@$NODE_IP "sudo ctr -n k8s.io images tag $IMAGE $CLUSTER_REF 2>/dev/null || true"
echo "Image $IMAGE loaded on $NODE_IP"
```

## Related Issues
- Issue #3300: GPU node registry timeout (resolved via manual image import)
