---
title: "Traefik hostNetwork Solution - Final Implementation"
summary: "Complete hostNetwork deployment solving K3s ClusterIP routing issues"
updated: 2025-11-11
---

# Traefik hostNetwork Solution - Final Implementation

## Problem Summary

The original issue: Traefik running as regular Pod couldn't access backend ClusterIP services due to K3s kube-router network policy controller intercepting pod→ClusterIP traffic before DNAT.

## Solution: hostNetwork Deployment

Running Traefik with `hostNetwork: true` bypasses the ClusterIP routing entirely. Traefik binds directly to the host's network interface and accesses backend services without going through K3s ClusterIP routing.

## Implementation

### Deployment Configuration

File: `traefik-hostnetwork-deployment.yaml`

```yaml
---
# Direct hostNetwork Deployment (bypasses K8s hostPort allocation)
# Traefik runs with host networking, binds directly to ports 80/443
apiVersion: apps/v1
kind: Deployment
metadata:
  name: traefik-hostnet
  namespace: kube-system
  labels:
    app: traefik-hostnet
spec:
  replicas: 1
  selector:
    matchLabels:
      app: traefik-hostnet
  template:
    metadata:
      labels:
        app: traefik-hostnet
    spec:
      hostNetwork: true
      dnsPolicy: ClusterFirstWithHostNet
      serviceAccountName: traefik
      nodeSelector:
        node-role.kubernetes.io/control-plane: "true"
      containers:
      - name: traefik
        image: traefik:v3.6.0
        args:
          - --entrypoints.web.address=0.0.0.0:80
          - --entrypoints.websecure.address=0.0.0.0:443
          - --providers.kubernetesingress=true
          - --providers.kubernetesingress.ingressclass=traefik
          - --api.dashboard=true
          - --accesslog=true
          - --log.level=INFO
        ports:
          - name: web
            containerPort: 80
            protocol: TCP
          - name: websecure
            containerPort: 443
            protocol: TCP
        securityContext:
          capabilities:
            add:
              - NET_BIND_SERVICE
            drop:
              - ALL
          readOnlyRootFilesystem: true
          runAsNonRoot: false
          runAsUser: 0
```

### Key Configuration Points

1. **hostNetwork: true**: Pod uses host's network namespace
2. **dnsPolicy: ClusterFirstWithHostNet**: Maintains K8s DNS resolution despite hostNetwork
3. **IPv4 Explicit Binding**: `0.0.0.0:80` (not `:80`) ensures IPv4 binding
4. **nodeSelector**: Runs only on control-plane node where DNS points (raspillm8850/192.168.1.13)
5. **NET_BIND_SERVICE**: Allows binding to privileged ports 80/443 as root

## Deployment Steps

```bash
# 1. Scale down old Traefik
kubectl scale deployment traefik -n kube-system --replicas=0

# 2. Deploy hostNetwork version
kubectl apply -f traefik-hostnetwork-deployment.yaml

# 3. Wait for readiness
kubectl wait --for=condition=ready pod -l app=traefik-hostnet -n kube-system --timeout=60s

# 4. Verify listening ports
kubectl exec -n kube-system -l app=traefik-hostnet -- netstat -tlnp | grep traefik
```

## Verification

### From Control-Plane Node (raspillm8850)

```bash
# Test locally
curl -I http://localhost

# Expected output:
# HTTP/1.1 404 Not Found
# (404 is normal - means Traefik responds but no ingress route matches)
```

### From Another Cluster Node

```bash
# From any K3s node
curl -I http://192.168.1.13

# Expected: HTTP/1.1 404 Not Found
```

### From External Network

**IMPORTANT**: External access may be blocked by UniFi Gateway firewall or router firewall rules.

```bash
# From laptop/desktop
curl -I http://fluxibri.lan
curl -I http://192.168.1.13
```

If this times out, check:
1. UniFi Gateway Firewall rules (Settings → Firewall & Security → Firewall Rules)
2. Router NAT/Firewall settings
3. ISP modem firewall

## Access URLs

- **Within K3s Cluster**: `http://192.168.1.13` or `http://fluxibri.lan`
- **From Local Network**: `http://fluxibri.lan` (requires firewall rules)
- **Ingress Routes**: All `*.fluxibri.lan` domains route through Traefik

Example ingress routes:
- `http://fluxibri.lan` → splash-screen
- `http://openwebui.fluxibri.lan` → Open WebUI
- `http://grafana.fluxibri.lan` → Grafana
- `http://kubeai.fluxibri.lan` → KubeAI dashboard

## Troubleshooting

### Port 80 Timeout from External Network

**Symptom**: `curl -I http://fluxibri.lan` times out, but works from cluster nodes

**Root Cause**: UniFi Gateway or router firewall blocking incoming port 80

**Solutions**:

1. **Option A: Add UniFi Firewall Rule**
   - Navigate to: Settings → Firewall & Security → Firewall Rules
   - Create rule: Allow WAN/LAN → Port 80/443 → 192.168.1.13

2. **Option B: Use HTTPS (Port 443)**
   - Port 443 may be allowed by default
   - Configure TLS certificates for Traefik

3. **Option C: Use Alternative Port**
   - Change Traefik entrypoints to non-privileged ports (e.g., 8080/8443)
   - Update DNS/port forwarding accordingly

### IPv6 Only Binding

**Symptom**: `netstat -tlnp | grep ':80'` shows `:::80` instead of `0.0.0.0:80`

**Explanation**: Linux IPv6 `::` binding includes IPv4 (dual-stack). This is normal behavior.

**Verify IPv4 Works**:
```bash
curl -4 -I http://localhost
```

### Backend Services Return 502 Bad Gateway

**Symptom**: Traefik responds, but backend returns 502

**Diagnosis**:
```bash
# Test backend service directly from Traefik pod
kubectl exec -n kube-system -l app=traefik-hostnet -- \
  curl -I http://splash-screen.kubeai-system.svc.cluster.local
```

**Solution**: With hostNetwork, Traefik uses host's DNS. Ensure ClusterFirst DNS resolution works.

## Architecture Comparison

### Before (ClusterIP Service)

```
External → NodePort 30551 → Traefik Pod (10.42.0.79)
                                 ↓
                          ClusterIP 10.43.211.222 (❌ BLOCKED by kube-router)
                                 ↓
                          Backend Pod
```

### After (hostNetwork)

```
External → Port 80 → Traefik (hostNetwork on 192.168.1.13)
                           ↓
                     ClusterIP 10.43.211.222 (✅ WORKS - routed via host)
                           ↓
                     Backend Pod
```

## Benefits of hostNetwork Solution

1. ✅ **Bypasses ClusterIP Routing Issue**: Traffic flows through host network stack
2. ✅ **Standard Ports**: Uses port 80/443 (no :30551 suffix)
3. ✅ **Simpler Architecture**: No NodePort, no port forwarding needed
4. ✅ **Production-Grade**: Common pattern for ingress controllers
5. ✅ **Avoids K8s hostPort**: Deployment (not DaemonSet) sidesteps allocation issues

## Limitations

1. ⚠️ **Single Node**: Only runs on one node (control-plane with DNS record)
2. ⚠️ **Firewall Dependency**: Requires proper firewall rules for external access
3. ⚠️ **Port Conflicts**: Cannot run other services on port 80/443 on that node
4. ⚠️ **No High Availability**: Single replica (consider multiple replicas + external LB for HA)

## Next Steps for Production

1. **Configure UniFi Firewall**: Allow external port 80/443 to 192.168.1.13
2. **TLS Certificates**: Set up Let's Encrypt or internal CA for HTTPS
3. **Monitoring**: Add Prometheus metrics for Traefik
4. **High Availability**: Deploy additional Traefik replicas on other nodes + external load balancer
5. **Rate Limiting**: Configure Traefik middleware for DDoS protection

## Related Documentation

- Root Cause Analysis: `TRAEFIK_NODEPORT_SOLUTION.md`
- Quick Reference: `TRAEFIK_QUICK_REFERENCE.md`
- K3s ClusterIP Issue: `docs/infrastructure/K3S_CLUSTERIP_ROUTING_ISSUE.md`

---

**Status**: ✅ **Working** (within cluster + other nodes)
**External Access**: ⚠️ Requires firewall configuration
**Last Updated**: 2025-11-11
**Deployed**: `kubectl get deployment traefik-hostnet -n kube-system`
