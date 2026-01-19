---
title: "Montage-AI Ingress Configuration"
summary: "Quick deploy: Get montage-ai accessible at montage-ai.fluxibri.lan"
updated: 2026-01-19
---

## Problem Statement

Montage-AI pod is running and healthy, but external HTTP access fails:

```bash
curl http://montage-ai.fluxibri.lan/health
# Response: "no available server" (Traefik routing rule missing)
```

## Solution

Apply an Ingress resource that tells Traefik how to route traffic to the montage-ai service.

## Prerequisites

**External Access Requirements:**

1. **Traefik with hostNetwork:** For external access, deploy the `traefik-hostnet` deployment which exposes Traefik on the control plane's host network (ports 80/443):
   ```bash
   kubectl apply -f deploy/k3s/core/traefik/traefik-hostnetwork-deployment.yaml
   ```

2. **DNS Configuration:** Add `montage-ai.fluxibri.lan` to your DNS or hosts file pointing to the control plane IP (see [Unifi_Simple_DNS_Setup.md](../deploy/Unifi_Simple_DNS_Setup.md)):
   ```bash
   # Add to /etc/hosts
   <CONTROL_PLANE_IP> montage-ai.fluxibri.lan
   ```

3. **Network Policy:** The montage-ai namespace includes a NetworkPolicy that allows traffic from:
   - Traefik pods in kube-system with label `app.kubernetes.io/name: traefik`
   - Control plane node IP for hostNetwork mode traffic

---

## ✅ Quick Deploy (Copy-Paste Ready)

### Option 1: Simple HTTP (Recommended for Testing)

```bash
cat <<'EOF' | kubectl apply -f -
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: montage-ai
  namespace: montage-ai
  annotations:
    kubernetes.io/ingress.class: traefik
spec:
  rules:
  - host: montage-ai.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: montage-ai
            port:
              number: 8080
EOF
```

### Option 2: HTTPS with Auto-Redirect (Production)

```bash
cat <<'EOF' | kubectl apply -f -
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: montage-ai
  namespace: montage-ai
  annotations:
    kubernetes.io/ingress.class: traefik
    cert.traefik.io/enabled: "true"
spec:
  tls:
  - hosts:
    - montage-ai.fluxibri.lan
    secretName: montage-ai-tls
  rules:
  - host: montage-ai.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: montage-ai
            port:
              number: 8080
EOF
```

---

## 🧪 Verify Deployment

```bash
# Check ingress created
kubectl get ingress -n montage-ai

# Expected output:
# NAME          CLASS     HOSTS                          ADDRESS             PORTS   AGE
# montage-ai    traefik   montage-ai.fluxibri.lan       <CONTROL_PLANE_IP>  80      10s

# Check ingress details
kubectl describe ingress montage-ai -n montage-ai

# Test access
curl http://montage-ai.fluxibri.lan/health

# Expected response:
# {"status": "healthy", "version": "..."}
```

---

## 🔍 Troubleshooting

If access still fails, run diagnostics:

```bash
# 1. Verify service exists and has endpoints
kubectl get svc -n montage-ai
kubectl get endpoints -n montage-ai

# Expected: montage-ai service with at least 1 endpoint

# 2. Check pod is Running
kubectl get pods -n montage-ai

# 3. Verify Traefik routing
kubectl logs -n kube-system deployment/traefik | tail -20

# Look for lines like:
# "Adding route..."
# "montage-ai.fluxibri.lan"

# 4. Test direct pod access (bypass ingress)
POD_IP=$(kubectl get pods -n montage-ai -o jsonpath='{.items[0].status.podIP}')
PORT=$(kubectl get svc -n montage-ai montage-ai -o jsonpath='{.spec.ports[0].targetPort}')
curl http://$POD_IP:$PORT/health

# 5. If direct pod works but ingress fails, check ingress status
kubectl get ingress montage-ai -n montage-ai -o yaml | grep -A 5 "status"
```

---

## 🔧 Common Fixes

### Service Port Mismatch

**Symptom:** Connection refused
**Fix:** Verify service port matches Ingress backend port

```bash
# Get service port
kubectl get svc montage-ai -n montage-ai -o jsonpath='{.spec.ports[0].targetPort}'
```

### DNS Not Resolving

**Symptom:** curl: Could not resolve host montage-ai.fluxibri.lan
**Fix:** Add to `/etc/hosts` (on your local machine):

```bash
# Linux/Mac
echo "<CONTROL_PLANE_IP> montage-ai.fluxibri.lan" >> /etc/hosts
```

### HTTPS Certificate Error

**Symptom:** `curl: (60) SSL certificate problem`
**Fix (Testing Only):** Skip certificate verification

```bash
curl -k https://montage-ai.fluxibri.lan/health
```

**Fix (Production):** See [TLS Certificate Management](../setup/TLS_Certificate_Management.md)

1. **Apply Ingress** (use Option 1 above)
2. **Test Access** (see Verify Deployment section)
3. **Optional: Enable HTTPS** (use Option 2 above)
4. **Optional: Setup Monitoring** → Create Grafana dashboard with Traefik metrics

---

## 🔗 Related

- [Traefik Ingress Quick Start](./Traefik_Ingress_Quick_Start.md) - Detailed guide
- [DNS Configuration](../ops/DNS_Based_Configuration.md) - Setup wildcard DNS
- [Container Registry Behind Traefik](../ops/Container_Registry_TLS_Setup.md) - Registry ingress

---

## Delete/Troubleshoot

**To remove ingress (revert to pod-only access):**

```bash
kubectl delete ingress montage-ai -n montage-ai
```

**To edit ingress:**

```bash
kubectl edit ingress montage-ai -n montage-ai
```

---

**Status:** Production-ready
**Tested:** 2026-01-08 on 7-node K3s cluster
**Support:** Check Traefik logs if issues: `kubectl logs -n kube-system deployment/traefik -f`
