---
title: "Exo StatefulSet Deployment - SOTA 2026"
summary: "Production-ready Kubernetes deployment using libp2p mDNS for automatic peer discovery"
updated: 2026-01-07
---

# Exo StatefulSet Deployment (SOTA 2026)

## Overview

This deployment follows **State-of-the-Art (SOTA) best practices** from the Exo development team:

1. **Native libp2p mDNS Discovery**: Exo's Rust networking stack (`rust/networking/src/discovery.rs`) handles peer discovery automatically
2. **StatefulSet Pattern**: Stable pod identities (exo-0, exo-1, ...) enable predictable DNS names
3. **Headless Service**: Direct pod-to-pod communication via DNS (no ClusterIP)
4. **No hostNetwork Required**: Uses Kubernetes cluster networking + libp2p TCP transport
5. **Zero Configuration**: Pods discover each other automatically on startup

## Architecture

```
┌────────────────────────────────────────────────────────┐
│                   Exo Cluster                          │
│                                                        │
│  exo-0.exo-headless ←→ exo-1.exo-headless             │
│       ↕                       ↕                        │
│  exo-2.exo-headless ←→ exo-3.exo-headless             │
│       ↕                       ↕                        │
│  exo-4.exo-headless ←→ exo-5.exo-headless             │
│                                                        │
│  Discovery: libp2p mDNS (TCP/IP + Gossipsub)          │
│  Communication: gRPC (port 50051)                     │
│  API: OpenAI-compatible (port 52415)                  │
└────────────────────────────────────────────────────────┘
         ↓
    exo-api Service
    (ClusterIP 80 → 52415)
```

## Why StatefulSet vs DaemonSet?

| Feature | DaemonSet (Old) | StatefulSet (New) |
|---------|----------------|-------------------|
| Pod identity | Random (exo-xyz123) | Stable (exo-0, exo-1) |
| DNS name | No stable DNS | exo-N.exo-headless |
| Discovery | hostNetwork + UDP multicast (broken) | libp2p mDNS + TCP |
| P2P mesh | ❌ Isolated nodes | ✅ Full mesh |
| Node spreading | 1 per node (rigid) | Flexible (anti-affinity) |
| Scaling | Manual (node count) | Kubectl scale |

## Key Design Decisions

### 1. Headless Service (`clusterIP: None`)

**Why:** Provides DNS records for each pod without a virtual IP.

```yaml
apiVersion: v1
kind: Service
metadata:
  name: exo-headless
spec:
  clusterIP: None  # No ClusterIP - direct pod DNS
  selector:
    app: exo
  publishNotReadyAddresses: true  # DNS records even during startup
```

**DNS Resolution:**
```bash
# Each pod gets a DNS name
exo-0.exo-headless.kubeai-system.svc.cluster.local → 10.42.0.10
exo-1.exo-headless.kubeai-system.svc.cluster.local → 10.42.1.15
exo-2.exo-headless.kubeai-system.svc.cluster.local → 10.42.2.20
```

### 2. Libp2p mDNS Discovery (Automatic)

**What:** Exo's Rust networking stack uses libp2p for peer-to-peer discovery.

**How it works:**
1. Each pod starts a libp2p swarm listening on port 5678 (UDP + TCP)
2. mDNS discovers peers on the same network segment
3. Gossipsub establishes full mesh topology
4. Exo master collects topology via gRPC (port 50051)

**Code Reference:**
```rust
// rust/networking/src/discovery.rs
pub struct Behaviour {
    managed: managed::Behaviour,  // mDNS + ping
    mdns_discovered: HashMap<PeerId, BTreeSet<Multiaddr>>,
    retry_delay: Delay,
    pending_events: WakerDeque<ToSwarm<Event, Infallible>>,
}
```

### 3. PodAntiAffinity (Node Spreading)

**Why:** Distribute pods across nodes for better resource utilization.

```yaml
affinity:
  podAntiAffinity:
    preferredDuringSchedulingIgnoredDuringExecution:
    - weight: 100
      podAffinityTerm:
        labelSelector:
          matchExpressions:
          - key: app
            operator: In
            values: [exo]
        topologyKey: kubernetes.io/hostname
```

**Result:** Scheduler prefers placing pods on different nodes.

### 4. Parallel Pod Management

```yaml
podManagementPolicy: Parallel
updateStrategy:
  type: RollingUpdate
  rollingUpdate:
    maxUnavailable: 2
```

**Why:** Faster startup and updates (pods don't wait for each other).

## Deployment

### 1. Apply StatefulSet

```bash
kubectl apply -f deploy/k3s/exo/exo-statefulset.yaml

# Wait for all pods to be Running
kubectl -n kubeai-system rollout status statefulset/exo
```

### 2. Verify Pod Distribution

```bash
# Check which nodes pods are running on
kubectl -n kubeai-system get pods -l app=exo -o wide

# Expected output: pods spread across different nodes
NAME    READY   STATUS    RESTARTS   NODE
exo-0   1/1     Running   0          node-amd64-1
exo-1   1/1     Running   0          node-arm64-1
exo-2   1/1     Running   0          node-amd64-2
exo-3   1/1     Running   0          node-arm64-2
exo-4   1/1     Running   0          node-gpu-1
exo-5   1/1     Running   0          node-gpu-2
```

### 3. Verify P2P Mesh Formation

```bash
# Check logs for peer discovery
kubectl -n kubeai-system logs exo-0 | grep -i "discover\|peer\|connection"

# Expected output:
# INFO: mDNS discovered a new peer: 12D3KooW... on /ip4/10.42.1.15/tcp/50051
# INFO: Connected to peer exo-1 (10.42.1.15)
# INFO: Topology updated: 6 nodes discovered

# Query API to see cluster topology
kubectl -n kubeai-system exec exo-0 -- \
  curl -s http://localhost:52415/state | jq '.nodeProfiles | keys | length'

# Expected: 6 (all pods in cluster)
```

### 4. Test Inference

```bash
# List available models (should show 30+ models)
kubectl -n kubeai-system exec exo-0 -- \
  curl -s http://localhost:52415/v1/models | jq '.data | length'

# Create instance (auto-placement across nodes)
kubectl -n kubeai-system exec exo-0 -- \
  curl -X POST http://localhost:52415/place_instance \
    -H "Content-Type: application/json" \
    -d '{
      "model_id": "mlx-community/Llama-3.2-1B-Instruct-4bit",
      "sharding": "Pipeline",
      "instance_meta": "MlxRing"
    }'

# Wait 10-15s for instance to start, then test inference
kubectl -n kubeai-system exec exo-0 -- \
  curl -X POST http://localhost:52415/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{
      "model": "mlx-community/Llama-3.2-1B-Instruct-4bit",
      "messages": [{"role": "user", "content": "Hello"}],
      "stream": false
    }'
```

## Scaling

```bash
# Scale up to 10 replicas
kubectl -n kubeai-system scale statefulset exo --replicas=10

# Scale down to 4 replicas
kubectl -n kubeai-system scale statefulset exo --replicas=4

# Note: StatefulSet scales up sequentially (exo-6, exo-7, ...)
#       and scales down in reverse (exo-9, exo-8, ...)
```

## Troubleshooting

### Pods stuck in Pending

```bash
# Check events
kubectl -n kubeai-system describe statefulset exo

# Common causes:
# 1. Insufficient resources (CPU/memory)
# 2. PVC not bound (shared-models-cache)
# 3. Node taints preventing scheduling
```

### P2P Discovery not working

```bash
# 1. Check if libp2p is listening
kubectl -n kubeai-system exec exo-0 -- netstat -ulnp | grep 5678

# 2. Test DNS resolution between pods
kubectl -n kubeai-system exec exo-0 -- \
  nslookup exo-1.exo-headless.kubeai-system.svc.cluster.local

# 3. Check mDNS logs
kubectl -n kubeai-system logs exo-0 | grep -i mdns

# 4. Verify no network policies blocking traffic
kubectl -n kubeai-system get networkpolicies
```

### Inference requests return 404

```bash
# 1. Check if instance is actually created
kubectl -n kubeai-system exec exo-0 -- \
  curl -s http://localhost:52415/state | jq '.instances'

# 2. If empty, place instance first
kubectl -n kubeai-system exec exo-0 -- \
  curl -X POST http://localhost:52415/place_instance \
    -H "Content-Type: application/json" \
    -d '{"model_id": "llama-3.2-1b", "sharding": "Pipeline", "instance_meta": "MlxRing"}'

# 3. Wait 10-15s, then retry chat completion
```

## Monitoring

### Prometheus Metrics

```bash
# Scrape endpoint
curl http://exo-api.kubeai-system/metrics

# Key metrics:
# - exo_inference_tokens_per_second
# - exo_model_load_time_seconds
# - exo_peer_count
# - exo_gpu_utilization_percent
```

### Grafana Dashboard

Import dashboard from `deploy/dashboards/exo-cluster.json`

## Migration from DaemonSet

```bash
# 1. Scale down old DaemonSet
kubectl -n kubeai-system scale daemonset exo-node --replicas=0

# 2. Delete old DaemonSet (keeps PVC)
kubectl -n kubeai-system delete daemonset exo-node

# 3. Deploy StatefulSet
kubectl apply -f deploy/k3s/exo/exo-statefulset.yaml

# 4. Verify new pods running
kubectl -n kubeai-system get pods -l app=exo

# 5. Test inference (see above)

# 6. Delete old services (if any)
kubectl -n kubeai-system delete svc exo-discovery
```

## Advanced Configuration

### Custom Peer List (Manual Discovery)

If mDNS fails, provide explicit peer list:

```yaml
env:
- name: EXO_CLUSTER_PEERS
  value: "exo-0.exo-headless:50051,exo-1.exo-headless:50051,..."
```

### Node Affinity (GPU-only deployment)

```yaml
affinity:
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
      - matchExpressions:
        - key: fluxibri.ai/gpu-enabled
          operator: In
          values: ["true"]
```

### Resource Limits (Per-node)

```yaml
resources:
  requests:
    cpu: "2000m"      # 2 cores
    memory: 8Gi       # 8 GB
  limits:
    cpu: "8000m"      # 8 cores
    memory: 32Gi      # 32 GB
```

## References

- **Exo GitHub**: https://github.com/exo-explore/exo
- **Libp2p Docs**: https://docs.libp2p.io/
- **Kubernetes StatefulSet**: https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/
- **Headless Services**: https://kubernetes.io/docs/concepts/services-networking/service/#headless-services
- **AGENTS_V2.md**: Current cluster state and best practices

## FAQ

**Q: Why not use Netbird mesh network?**  
A: Exo's libp2p mDNS works natively in Kubernetes. Adding an overlay network is unnecessary complexity.

**Q: Can I use this with external nodes (outside K3s)?**  
A: Yes, but you'll need to expose ports and provide manual peer list via `EXO_CLUSTER_PEERS`.

**Q: How does this compare to KubeAI?**  
A: Exo is P2P distributed inference (sharding across nodes). KubeAI is centralized model serving. Different use cases.

**Q: What about multi-architecture (ARM64 + AMD64)?**  
A: StatefulSet works with heterogeneous clusters. Use `nodeSelector` or `affinity` to target specific architectures if needed.

---

**Last Updated:** 2026-01-07  
**Author:** Fluxibri AI Team  
**Status:** Production-ready ✅
