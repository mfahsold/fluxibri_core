---
title: "Dual Ingress Architecture: NGINX + Traefik Coexistence"
summary: Operational guide for running NGINX Ingress Controller alongside Traefik for specialized routing needs
updated: 2026-03-07
---

# Dual Ingress Architecture: NGINX + Traefik Coexistence

## Overview

This guide documents the operational patterns for running two Ingress Controllers simultaneously:
- **Traefik**: Primary Ingress for LLM inference services (llama-box inference, Open WebUI)
- **NGINX**: Specialized Ingress for KEDA HTTP Add-on autoscaling workloads

## Architecture

### Network Topology

```
                    <CONTROL_PLANE_IP> (Shared External IP)
                              ↓
        ┌─────────────────────┴─────────────────────┐
        │                                            │
   Traefik Ingress                          NGINX Ingress
   (NodePort 30551/31838)                   (LoadBalancer 31200/30832)
   ingressClass: traefik                    ingressClass: nginx
        │                                            │
        ├─ llama-box.fluxibri.lan                      ├─ comfyui.fluxibri.lan
        ├─ open-webui.fluxibri.lan                  └─ (future KEDA workloads)
        └─ (other services)
```

### Routing Logic

Kubernetes routes incoming traffic to the correct Ingress Controller based on the `ingressClassName` field:

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: example-service
spec:
  ingressClassName: nginx   # ← Routes to NGINX Ingress Controller
  # OR
  ingressClassName: traefik # ← Routes to Traefik Ingress Controller
```

## Installation and Configuration

### 1. Traefik Ingress (Pre-Existing)

**Service Type**: NodePort
**Ports**: HTTP=30551, HTTPS=31838
**IngressClass**: `traefik`

```bash
# Verify Traefik installation
kubectl get ingressclass traefik
kubectl get svc -n kube-system traefik
```

### 2. NGINX Ingress (New Installation)

**Service Type**: LoadBalancer
**External IP**: <CONTROL_PLANE_IP> (shared with Traefik)
**Ports**: HTTP=80→31200, HTTPS=443→30832
**IngressClass**: `nginx`

**Installation** (Helm):
```bash
helm repo add ingress-nginx https://kubernetes.github.io/ingress-nginx
helm repo update

helm install nginx-ingress ingress-nginx/ingress-nginx \
  --namespace ingress-nginx \
  --create-namespace \
  --set controller.service.type=LoadBalancer \
  --set controller.service.externalIPs[0]=<CONTROL_PLANE_IP> \
  --set controller.ingressClassResource.name=nginx \
  --set controller.ingressClass=nginx
```

**Verification**:
```bash
# Check NGINX Ingress Controller pod
kubectl get pods -n ingress-nginx

# Check LoadBalancer service
kubectl get svc -n ingress-nginx nginx-ingress-ingress-nginx-controller

# Verify IngressClass
kubectl get ingressclass nginx
```

## Service Routing Rules

### Traefik-Routed Services

Use `ingressClassName: traefik` for:
- llama-box inference endpoints (`llama-box.fluxibri.lan/v1/chat/completions`)
- Open WebUI chat interface (`open-webui.fluxibri.lan`)
- Any service requiring Traefik-specific features (middleware, TCP routing)

**Example Ingress**:
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: llama-box-gateway
  namespace: llama-box-system
  annotations:
    traefik.ingress.kubernetes.io/router.entrypoints: websecure
spec:
  ingressClassName: traefik
  tls:
    - hosts:
        - llama-box.fluxibri.lan
      secretName: llama-box-tls
  rules:
    - host: llama-box.fluxibri.lan
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: llama-box-gateway
                port:
                  number: 80
```

### NGINX-Routed Services

Use `ingressClassName: nginx` for:
- KEDA HTTP Add-on autoscaling workloads (ComfyUI, image generation)
- Services requiring ExternalName service routing (cross-namespace)
- Workloads needing NGINX-specific features (modsecurity, custom headers)

**Example Ingress** (KEDA HTTP Add-on):
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui
  namespace: llama-box-system
  annotations:
    nginx.ingress.kubernetes.io/proxy-read-timeout: "600"
    nginx.ingress.kubernetes.io/proxy-send-timeout: "600"
    nginx.ingress.kubernetes.io/enable-cors: "true"
    nginx.ingress.kubernetes.io/websocket-services: "keda-interceptor-proxy"
    nginx.ingress.kubernetes.io/ssl-redirect: "false"  # For HTTP testing
spec:
  ingressClassName: nginx
  tls:
    - hosts:
        - comfyui.fluxibri.lan
      secretName: comfyui-nginx-tls
  rules:
    - host: comfyui.fluxibri.lan
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: keda-interceptor-proxy  # ExternalName service
                port:
                  number: 8080
```

## Port Allocation Strategy

### Why Both Use Port 80/443?

Both Ingress Controllers listen on the same ports (80/443) but on different interfaces:
- **Traefik**: NodePort bindings (30551→80, 31838→443)
- **NGINX**: LoadBalancer with direct port mapping (80, 443)

Kubernetes routes traffic to the correct controller based on the Ingress resource's `ingressClassName`.

### External Traffic Flow

```
Client Request (http://<CONTROL_PLANE_IP>/)
    ↓
DNS lookup: Host header determines routing
    ├─ Host: llama-box.fluxibri.lan → Traefik Ingress (llama-box-gateway service)
    └─ Host: comfyui.fluxibri.lan → NGINX Ingress (keda-interceptor-proxy service)
```

## DNS Configuration

Add DNS records (or `/etc/hosts` entries) for all hostnames:

```bash
# /etc/hosts
<CONTROL_PLANE_IP>    llama-box.fluxibri.lan
<CONTROL_PLANE_IP>    open-webui.fluxibri.lan
<CONTROL_PLANE_IP>    comfyui.fluxibri.lan
```

**Testing**:
```bash
# Test Traefik-routed service
curl http://<CONTROL_PLANE_IP>/ -H "Host: llama-box.fluxibri.lan"

# Test NGINX-routed service
curl http://<CONTROL_PLANE_IP>/ -H "Host: comfyui.fluxibri.lan"
```

## Cross-Namespace Service Routing (NGINX Only)

### Problem: Traefik Blocks ExternalName Services

Traefik Ingress Controller blocks ExternalName services for security reasons:
```
Error: Service llama-box-system/keda-interceptor-proxy is of type ExternalName, which is not supported
```

### Solution: NGINX Supports ExternalName Services

NGINX Ingress Controller natively supports ExternalName services, enabling cross-namespace routing.

**Use Case**: KEDA HTTP Add-on Interceptor lives in `keda` namespace, but ComfyUI Ingress is in `llama-box-system` namespace.

**ExternalName Service Pattern**:
```yaml
apiVersion: v1
kind: Service
metadata:
  name: keda-interceptor-proxy
  namespace: llama-box-system  # Same namespace as Ingress
spec:
  type: ExternalName
  externalName: keda-add-ons-http-interceptor-proxy.keda.svc.cluster.local
  ports:
    - protocol: TCP
      port: 8080
      targetPort: 8080
```

**Ingress References Short Name** (same namespace):
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui
  namespace: llama-box-system
spec:
  ingressClassName: nginx  # REQUIRED: Traefik would block this
  rules:
    - host: comfyui.fluxibri.lan
      http:
        paths:
          - path: /
            backend:
              service:
                name: keda-interceptor-proxy  # Short name, NOT FQDN
                port: 8080
```

## TLS Certificate Management

### Separate Certificates for Each Ingress

To avoid conflicts, use different TLS secret names:

**Traefik Certificates**:
```yaml
tls:
  - hosts:
      - llama-box.fluxibri.lan
    secretName: llama-box-tls  # Managed by cert-manager or manual creation
```

**NGINX Certificates**:
```yaml
tls:
  - hosts:
      - comfyui.fluxibri.lan
    secretName: comfyui-nginx-tls  # Separate secret to avoid conflicts
```

### Creating TLS Secrets Manually

```bash
# Generate self-signed certificate for testing
openssl req -x509 -nodes -days 365 -newkey rsa:2048 \
  -keyout comfyui-tls.key \
  -out comfyui-tls.crt \
  -subj "/CN=comfyui.fluxibri.lan"

# Create Kubernetes TLS secret
kubectl create secret tls comfyui-nginx-tls \
  --cert=comfyui-tls.crt \
  --key=comfyui-tls.key \
  -n llama-box-system
```

### Using cert-manager (Production)

```yaml
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: comfyui-nginx-tls
  namespace: llama-box-system
spec:
  secretName: comfyui-nginx-tls
  issuerRef:
    name: letsencrypt-prod  # ClusterIssuer or Issuer
    kind: ClusterIssuer
  dnsNames:
    - comfyui.fluxibri.lan
```

## Troubleshooting

### Issue 1: Ingress Not Routing Traffic

**Symptom**: HTTP 404 or connection refused when accessing service.

**Diagnosis**:
```bash
# Check Ingress resource exists and has correct ingressClassName
kubectl get ingress -n llama-box-system comfyui -o yaml | grep ingressClassName

# Verify Ingress Controller sees the resource
kubectl describe ingress -n llama-box-system comfyui

# Check Ingress Controller logs
kubectl logs -n ingress-nginx -l app.kubernetes.io/name=ingress-nginx-controller
```

**Common Causes**:
- Wrong `ingressClassName` (e.g., using `traefik` for NGINX-only features like ExternalName)
- Missing or incorrect `host` header in curl test
- Ingress Controller pod not running

### Issue 2: ExternalName Service "Not Found"

**Symptom**: NGINX returns 503 Service Unavailable.

**Diagnosis**:
```bash
# Check ExternalName service exists
kubectl get svc -n llama-box-system keda-interceptor-proxy

# Verify externalName points to correct FQDN
kubectl get svc -n llama-box-system keda-interceptor-proxy -o jsonpath='{.spec.externalName}'

# Test DNS resolution from inside cluster
kubectl run -it --rm debug --image=busybox --restart=Never -- nslookup keda-add-ons-http-interceptor-proxy.keda.svc.cluster.local
```

**Common Causes**:
- Typo in externalName FQDN (must be `<service>.<namespace>.svc.cluster.local`)
- Target service not running in referenced namespace
- Port mismatch between ExternalName service and target service

### Issue 3: TLS Certificate Conflicts

**Symptom**: Wrong certificate served for hostname (e.g., seeing `llama-box.fluxibri.lan` cert when accessing `comfyui.fluxibri.lan`).

**Diagnosis**:
```bash
# Check which TLS secret is used by Ingress
kubectl get ingress -n llama-box-system comfyui -o jsonpath='{.spec.tls[0].secretName}'

# Verify certificate CN/SAN matches hostname
kubectl get secret -n llama-box-system comfyui-nginx-tls -o jsonpath='{.data.tls\.crt}' | base64 -d | openssl x509 -noout -text | grep -E "CN=|DNS:"
```

**Solution**: Use separate TLS secret names for each Ingress (`llama-box-tls` vs `comfyui-nginx-tls`).

### Issue 4: Both Ingresses Respond to Same Host

**Symptom**: Traefik and NGINX both respond to the same hostname.

**Diagnosis**:
```bash
# Check for duplicate Ingress resources with same host
kubectl get ingress -A | grep comfyui.fluxibri.lan
```

**Solution**: Ensure each hostname is defined in ONLY ONE Ingress resource.

## Performance Comparison

### Latency Overhead (NGINX vs Traefik)

| Routing Pattern | Latency | Notes |
|----------------|---------|-------|
| Traefik → Direct Service | <1ms | Simple reverse proxy |
| NGINX → Direct Service | <1ms | Similar to Traefik |
| NGINX → ExternalName → KEDA Interceptor | ~10-20ms | Additional DNS lookup + proxy hop |

**Conclusion**: ExternalName routing adds minimal latency (~10-20ms), acceptable for most workloads.

### Resource Utilization

| Component | CPU (idle) | Memory (idle) |
|-----------|-----------|---------------|
| Traefik Controller | ~50m | ~100Mi |
| NGINX Controller | ~30m | ~80Mi |
| **Total Overhead** | **~80m** | **~180Mi** |

**Conclusion**: Running both Ingress Controllers adds minimal overhead (~1 vCPU, ~200Mi RAM).

## Best Practices

### 1. Use Annotations for Controller-Specific Features

Traefik annotations (only work with `ingressClassName: traefik`):
```yaml
annotations:
  traefik.ingress.kubernetes.io/router.entrypoints: websecure
  traefik.ingress.kubernetes.io/router.middlewares: default-redirect-https
```

NGINX annotations (only work with `ingressClassName: nginx`):
```yaml
annotations:
  nginx.ingress.kubernetes.io/proxy-read-timeout: "600"
  nginx.ingress.kubernetes.io/enable-cors: "true"
  nginx.ingress.kubernetes.io/websocket-services: "service-name"
```

### 2. Document Ingress Choice in Deployment Files

Add comments explaining why a specific Ingress Controller was chosen:

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui
  # Uses NGINX Ingress because:
  # - KEDA HTTP Add-on requires ExternalName service routing
  # - Traefik blocks ExternalName services for security
spec:
  ingressClassName: nginx
```

### 3. Monitor Both Ingress Controllers

Set up Prometheus + Grafana dashboards for both:

```bash
# NGINX metrics endpoint
curl http://<nginx-controller-pod-ip>:10254/metrics

# Traefik metrics endpoint
curl http://<traefik-pod-ip>:9100/metrics
```

### 4. Plan for Migration Path

If Traefik adds ExternalName support in the future, migration is straightforward:

1. Update Ingress `ingressClassName: nginx` → `traefik`
2. Adjust annotations (Traefik-specific syntax)
3. Test routing still works
4. Optionally remove NGINX Ingress Controller (if no longer needed)

## Decision Matrix: Which Ingress to Use?

| Requirement | Use Traefik | Use NGINX |
|------------|-------------|-----------|
| LLM inference (llama-box) | ✅ | ❌ |
| Open WebUI chat | ✅ | ❌ |
| KEDA HTTP autoscaling | ❌ | ✅ |
| ExternalName services | ❌ | ✅ |
| TCP routing | ✅ | ⚠️ (requires extra config) |
| modsecurity WAF | ❌ | ✅ |
| Custom Lua scripting | ❌ | ✅ |
| Already deployed services | ✅ | ❌ (avoid breaking changes) |

**General Rule**: Use Traefik for existing services, NGINX for new KEDA-autoscaled workloads.

## References

- **KEDA HTTP Add-on Documentation**: https://keda.sh/docs/2.18/scalers/http-add-on/
- **NGINX Ingress Controller**: https://kubernetes.github.io/ingress-nginx/
- **Traefik Documentation**: https://doc.traefik.io/traefik/
- **Kubernetes Ingress Spec**: https://kubernetes.io/docs/concepts/services-networking/ingress/
- **KEDA Migration Guide**: `docs/2_how-to/guides/KEDA_HTTP_Addon_Migration_NGINX.md`

---

**Document Status**: Production
**Last Updated**: 2025-11-13
**Maintainer**: Fluxibri Infrastructure Team
