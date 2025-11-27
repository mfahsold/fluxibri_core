---
title: "Traefik NodePort Solution"
summary: "NodePort-based Traefik ingress configuration bypassing K3s ClusterIP routing issues"
updated: 2025-11-11
---

# Traefik NodePort Solution

## Problem Summary

**Root Cause**: K3s ClusterIP service routing fails for pod-originated traffic due to built-in kube-router network policy controller processing packets through FORWARD chain before reaching DNAT/nat table.

**Symptoms**:
- ✅ Node → ClusterIP works (HTTP 404 from Traefik)
- ❌ Pod → ClusterIP fails (Connection refused, no conntrack entries)
- ✅ Pod → Pod IP works (HTTP 404 from Traefik)
- ✅ External → NodePort works (HTTP 404 from Traefik)

**Technical Details**:
- Packets from pods to ClusterIP IPs never create conntrack entries
- K3s kube-router network policy chains (KUBE-POD-FW-*, KUBE-NWPLCY-DEFAULT) intercept traffic
- ClusterIP DNAT rules are correctly configured but never reached
- Issue is specific to K3s CNI/kube-router integration, not Traefik

## Implemented Solution (KISS Approach)

### Configuration: NodePort Deployment

**File**: `traefik-values.yaml`

```yaml
# KISS Solution: NodePort with iptables redirect
# Pros: Works reliably, no K8s hostPort allocation issues
# Cons: Need iptables rule (automated via systemd)

deployment:
  kind: Deployment
  replicas: 1

# Run on control-plane node where fluxibri.lan DNS points
nodeSelector:
  node-role.kubernetes.io/control-plane: "true"

ports:
  web:
    port: 8000
    expose:
      default: true
    exposedPort: 80
    nodePort: 30551
  websecure:
    port: 8443
    expose:
      default: true
    exposedPort: 443
    nodePort: 31838

service:
  type: NodePort
```

### Installation

```bash
helm upgrade --install traefik traefik/traefik \
  -n kube-system \
  -f traefik-values.yaml \
  --wait --timeout 2m
```

### Verification

```bash
# 1. Check pod status
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik -o wide
# Expected: 1/1 Running on raspillm8850

# 2. Check service
kubectl get svc -n kube-system traefik
# Expected: NodePort 10.43.x.x 80:30551/TCP,443:31838/TCP

# 3. Test NodePort access
curl -I http://192.168.1.13:30551
# Expected: HTTP/1.1 404 Not Found (Traefik responds)

# 4. Check ingress routes
kubectl get ingress --all-namespaces | grep fluxibri
# Expected: fluxibri.lan, openwebui.fluxibri.lan, etc.
```

## Access Methods

### Option A: NodePort Direct Access (Current Working State)

**Recommended for development/testing**

- URL: `http://fluxibri.lan:30551`
- URL: `http://192.168.1.13:30551`
- No additional configuration needed
- Works immediately after Helm install

### Option B: Port 80 via iptables Redirect (Advanced)

**Optional for production-like setup**

Attempts to redirect port 80 → 30551 were blocked by K3s/firewall. Two approaches:

#### B1: iptables on Node (Attempted, blocked by K3s)

```bash
# Script location: /tmp/port80_forward.sh
iptables -t nat -I PREROUTING 1 -p tcp --dport 80 -j REDIRECT --to-port 30551
iptables -t nat -I OUTPUT 1 -p tcp -d 127.0.0.1 --dport 80 -j REDIRECT --to-port 30551
iptables -t nat -I OUTPUT 1 -p tcp -d 192.168.1.13 --dport 80 -j REDIRECT --to-port 30551
```

**Status**: Rules apply but packets don't reach the node (firewall/routing issue).

#### B2: UniFi Gateway Port Forwarding (Recommended)

Configure UniFi UCG Gateway to forward:
- External port 80 → 192.168.1.13:30551
- External port 443 → 192.168.1.13:31838

**Advantages**:
- Centralized configuration
- Works for all devices on network
- No per-node iptables management
- Production-grade solution

### Option C: hostNetwork DaemonSet (Attempted, failed)

**NOT RECOMMENDED - Complex K8s hostPort allocation issues**

Attempted configuration with `hostNetwork: true` and `hostPort: 80` failed due to:
- K8s scheduler cannot allocate hostPort 80
- Simple nginx pod with hostPort 80 works instantly
- Traefik DaemonSet pods stuck in Pending state
- Root cause unclear (possibly Helm chart complexity, security context, or K3s quirk)

**Lessons Learned**:
- hostNetwork is SOTA for production ingress controllers
- But adds complexity (NET_BIND_SERVICE capability, port conflicts, etc.)
- NodePort approach is simpler and more debuggable
- K3s may have quirks with hostPort allocation

## Architecture Comparison

### Before (ClusterIP - Broken)

```
External → fluxibri.lan:80 → 192.168.1.13:80
                                  ↓ (timeout/blocked)
                            ClusterIP 10.43.109.105:80
                                  ↓ (DNAT never reached from pods)
                            Pod 10.42.0.66:8000 (Traefik)
```

### After (NodePort - Working)

```
External → fluxibri.lan:30551 → 192.168.1.13:30551
                                       ↓ (NodePort)
                                 Pod 10.42.0.66:8000 (Traefik)
                                       ↓
                                 Ingress routes (fluxibri.lan, etc.)
                                       ↓
                                 Backend services
```

## Future Improvements

1. **UniFi Gateway Port Forwarding**: Configure 80→30551, 443→31838 for seamless external access
2. **Investigate K3s Fix**: Open issue with K3s project about pod→ClusterIP routing failure
3. **Alternative CNI**: Consider Cilium or Calico if ClusterIP routing is critical
4. **LoadBalancer Service**: Use MetalLB for proper LoadBalancer IPs (overkill for single-node)

## References

- Root cause analysis: Conversation logs (2025-11-11)
- K3s networking: https://docs.k3s.io/networking
- Traefik ingress: https://doc.traefik.io/traefik/providers/kubernetes-ingress/
- hostNetwork pattern: https://kubernetes.io/docs/concepts/services-networking/service/#type-nodeport

## Related Issues

- ClusterIP service routing failure: See conversation summary for detailed packet tracing
- NetworkPolicy investigation: Deleted `traefik-allow-ingress` with no effect
- hostPort allocation: DaemonSet pods perpetually Pending despite free port

---

**Status**: ✅ Working solution deployed (2025-11-11)
**Access**: http://fluxibri.lan:30551 (NodePort 30551)
**Next Steps**: Configure UniFi gateway port forwarding for port 80→30551
