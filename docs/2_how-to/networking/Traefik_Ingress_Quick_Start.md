---
title: "Traefik Ingress & DNS Quick Start"
summary: "Get any K3s service accessible at *.fluxibri.lan in 5 minutes"
updated: 2026-01-08
---

# Traefik Ingress Quick Start

**Problem:** Your pod runs fine, but `app.fluxibri.lan` returns "no available server"  
**Solution:** Create an Ingress resource (2 minutes)

---

## ⚡ The 30-Second Fix

### 1. Apply an Ingress for Your Service

```yaml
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
```

### 2. Verify It Works

```bash
# Check ingress created
kubectl get ingress -n montage-ai

# Test access (from any machine on LAN)
curl http://montage-ai.fluxibri.lan/health
```

That's it! Your service is now accessible.

---

## 🔍 Understanding What Just Happened

### K3s Traefik Setup (Default)

K3s ships with **Traefik installed by default**:

```bash
# Check traefik running
kubectl -n kube-system get deployment traefik
# Output: traefik   1/1   1/1   1/1   ...

# Traefik listens on:
# - HTTP: port 80
# - HTTPS: port 443 (self-signed cert)
```

### DNS Resolution

**How DNS works:**
1. Router/DNS server: Wildcard entry `*.fluxibri.lan` → `192.168.1.12` (control-plane)
2. Your machine: `montage-ai.fluxibri.lan` resolves to `192.168.1.12`
3. Traefik: Receives request on port 80, routes to matching `Ingress` rule

**Current setup:**
- ✅ Wildcard DNS configured (or use `/etc/hosts` entry)
- ✅ Traefik listening on 0.0.0.0:80 and 0.0.0.0:443
- ✅ Ingress resources create routing rules

---

## 📋 Common Ingress Patterns

### Pattern 1: Simple HTTP (No TLS)

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: my-app
  namespace: default
spec:
  ingressClassName: traefik
  rules:
  - host: myapp.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: my-service
            port:
              number: 3000
```

### Pattern 2: Multiple Paths

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: multi-path
spec:
  ingressClassName: traefik
  rules:
  - host: api.fluxibri.lan
    http:
      paths:
      - path: /v1
        pathType: Prefix
        backend:
          service:
            name: api-service
            port:
              number: 8000
      - path: /health
        pathType: Prefix
        backend:
          service:
            name: health-checker
            port:
              number: 9090
```

### Pattern 3: Multiple Hosts (Same Backend)

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: multi-host
spec:
  ingressClassName: traefik
  rules:
  - host: app1.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: shared-service
            port:
              number: 8080
  - host: app2.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: shared-service
            port:
              number: 8080
```

---

## 🧪 Troubleshooting

### ❌ Problem: "Connection refused"

**Likely cause:** Service not exposed  
**Fix:**

```bash
# Verify service exists
kubectl get svc -n <namespace>

# Check service selector matches pods
kubectl get pods -n <namespace> -l app=<app-label>

# Verify pod is Running
kubectl get pods -n <namespace>
```

### ❌ Problem: "503 Service Unavailable"

**Likely cause:** Port mismatch or pod not ready  
**Fix:**

```bash
# Check pod logs
kubectl logs -n <namespace> <pod-name>

# Verify port in container
kubectl exec -n <namespace> <pod-name> -- netstat -tlnp | grep LISTEN

# Check Ingress config matches service port
kubectl describe ingress <ingress-name> -n <namespace>
```

### ❌ Problem: "no available server"

**Likely cause:** Ingress rule exists but Traefik can't route  
**Fix:**

```bash
# Verify Ingress is accepted
kubectl describe ingress <ingress-name> -n <namespace>
# Should show: Ingress Status with addresses

# Check Traefik logs
kubectl logs -n kube-system deployment/traefik | grep "montage"

# Test directly to pod (bypass ingress)
POD_IP=$(kubectl get pods -n montage-ai -o jsonpath='{.items[0].status.podIP}')
curl http://$POD_IP:8080/health
```

---

## 🔐 HTTPS/TLS (Optional - Advanced)

### Using Self-Signed Certificates

**Current state:** Traefik has self-signed cert at `/var/lib/rancher/k3s/server/tls/`

**To enable HTTPS:**

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: my-app-https
  namespace: default
  annotations:
    cert.traefik.io/enabled: "true"  # Enable HTTPS redirect
spec:
  ingressClassName: traefik
  tls:
  - hosts:
    - myapp.fluxibri.lan
    secretName: my-app-tls  # K3s will auto-create or use existing
  rules:
  - host: myapp.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: my-service
            port:
              number: 3000
```

**Notes:**
- Self-signed certs trigger browser warnings (expected on internal network)
- For production: Use cert-manager + Let's Encrypt (see `docs/3_reference/TLS_Certificate_Management.md`)

---

## 📚 Next Steps

1. **Create Ingress for your service** (use one of the patterns above)
2. **Test**: `curl http://<hostname>.fluxibri.lan`
3. **Advanced TLS**: See [TLS Certificate Management](../setup/TLS_Certificate_Management.md)
4. **Custom middleware**: See [Traefik Middleware Guide](../3_reference/Traefik_Middleware_Advanced.md)

---

## 🔗 Related Documentation

- [Container Registry TLS Setup](../ops/Container_Registry_TLS_Setup.md) - Registry behind Traefik
- [DNS Configuration](../ops/DNS_Based_Configuration.md) - Wildcard DNS setup
- [K3s Networking Overview](../3_reference/K3s_Networking_Overview.md)

---

## Quick Reference: Service Port Mapping

| Service | Namespace | Service Port | Hostname | Status |
|---------|-----------|--------------|----------|--------|
| montage-ai | montage-ai | 8080 | montage-ai.fluxibri.lan | Needs Ingress ✗ |
| exo-vllm-frontend | exo-system | 8000 | api.fluxibri.lan | Ready ✓ |
| grafana | monitoring | 3000 | grafana.fluxibri.lan | Ready ✓ |
| prometheus | monitoring | 9090 | prometheus.fluxibri.lan | Ready ✓ |

*Note: Add your service to this table as you create Ingress rules.*

---

**Questions?** See the troubleshooting section above, or check pod logs:
```bash
kubectl logs -n kube-system deployment/traefik -f
```
