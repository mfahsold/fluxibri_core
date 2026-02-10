---
title: "KEDA HTTP Add-on Migration: Traefik → NGINX Ingress"
summary: Migrating ComfyUI HTTP autoscaling from Traefik to NGINX Ingress Controller for KEDA HTTP Add-on compatibility
updated: 2025-11-13
---

# KEDA HTTP Add-on Migration: Traefik → NGINX Ingress

## Executive Summary

**Problem**: Traefik blocks ExternalName services, preventing KEDA HTTP Add-on interceptor routing.

**Root Cause**: KEDA HTTP Add-on requires routing through `keda-add-ons-http-interceptor-proxy` service in the `keda` namespace. Traefik's Ingress implementation does not support cross-namespace service references.

**Solution**: Install NGINX Ingress Controller (parallel to Traefik) for KEDA HTTP Add-on workloads.

## Architecture Comparison

### Current (Broken) Architecture
```
Client → Traefik Ingress → comfyui Service (llama-box-system)
                              ❌ KEDA metrics NOT collected
                              ❌ Scale-from-zero FAILS
```

### Target (NGINX) Architecture
```
Client → NGINX Ingress → keda-add-ons-http-interceptor-proxy (keda namespace)
                           → comfyui Service (llama-box-system)
                           → ComfyUI Pods
         ✅ KEDA metrics collected (request rate, concurrency)
         ✅ Scale-from-zero works
         ✅ HTTP-based autoscaling enabled
```

## Migration Steps

### 1. Install NGINX Ingress Controller

```bash
# Add NGINX Ingress Helm repo
helm repo add ingress-nginx https://kubernetes.github.io/ingress-nginx
helm repo update

# Install NGINX Ingress (parallel to Traefik)
helm install nginx-ingress ingress-nginx/ingress-nginx \
  --namespace ingress-nginx \
  --create-namespace \
  --set controller.ingressClassResource.name=nginx \
  --set controller.ingressClass=nginx \
  --set controller.service.type=LoadBalancer \
  --set controller.service.externalIPs[0]=<CONTROL_PLANE_IP>

# Verify installation
kubectl get pods -n ingress-nginx
kubectl get svc -n ingress-nginx nginx-ingress-ingress-nginx-controller
```

### 2. Update ComfyUI Ingress

```yaml
# deploy/k3s/comfyui-keda-deployment.yaml (Ingress section)
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui
  namespace: llama-box-system
  annotations:
    cert-manager.io/cluster-issuer: "letsencrypt-prod"
    # NGINX-specific annotations
    nginx.ingress.kubernetes.io/proxy-read-timeout: "600"
    nginx.ingress.kubernetes.io/proxy-send-timeout: "600"
    nginx.ingress.kubernetes.io/proxy-connect-timeout: "600"
    nginx.ingress.kubernetes.io/websocket-services: "comfyui"
spec:
  ingressClassName: nginx  # Changed from traefik
  tls:
  - hosts:
    - comfyui.fluxibri.lan
    secretName: comfyui-tls
  rules:
  - host: comfyui.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            # NGINX supports cross-namespace service references via serviceName
            name: keda-add-ons-http-interceptor-proxy
            namespace: keda  # ✅ NGINX resolves this correctly!
            port:
              number: 8080
```

**Alternative (NGINX 1.x compatible)**:

```yaml
backend:
  serviceName: keda-add-ons-http-interceptor-proxy.keda.svc.cluster.local
  servicePort: 8080
```

### 3. Apply Changes

```bash
kubectl apply -f deploy/k3s/comfyui-keda-deployment.yaml

# Verify Ingress created
kubectl get ingress -n llama-box-system comfyui -o yaml
```

### 4. Test HTTP Autoscaling

```bash
# Verify 0 replicas at idle
kubectl get deployment -n llama-box-system comfyui

# Send HTTP request via NGINX
curl -v http://comfyui.fluxibri.lan/

# Watch ComfyUI scale up
kubectl get pods -n llama-box-system -w | grep comfyui

# Expected: Pod starts within 5-15 seconds
# Expected: Pod becomes Ready after image pull + startup
```

### 5. Monitor KEDA Metrics

```bash
# Check KEDA External Scaler logs
kubectl logs -n keda deploy/keda-add-ons-http-external-scaler --tail=50

# Check Interceptor Proxy logs
kubectl logs -n keda deploy/keda-add-ons-http-interceptor --tail=50

# Expected: Request metrics logged, scale-up triggered
```

## Rollback Plan

If migration fails, revert to direct service routing:

```bash
# Revert Ingress to Traefik + direct service
kubectl patch ingress comfyui -n llama-box-system --type=merge -p '
spec:
  ingressClassName: traefik
  rules:
  - host: comfyui.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: comfyui
            port:
              number: 8188
'

# Note: This disables HTTP-based autoscaling, requires manual scaling
```

## Benefits of NGINX Migration

| Feature | Traefik (Current) | NGINX (Proposed) |
|---------|-------------------|------------------|
| Cross-namespace Service | ❌ Blocked | ✅ Supported |
| KEDA HTTP Add-on | ❌ Incompatible | ✅ Fully Compatible |
| Scale-from-zero | ❌ Fails | ✅ Works |
| HTTP Metrics | ❌ Not collected | ✅ Collected |
| Production Status | Used for LLM services | Used for HTTP autoscaling |

## Alternative: Envoy Gateway API

For a more modern approach, consider Envoy Gateway (Kubernetes Gateway API):

```yaml
apiVersion: gateway.networking.k8s.io/v1beta1
kind: HTTPRoute
metadata:
  name: comfyui
  namespace: llama-box-system
spec:
  parentRefs:
  - name: eg
  hostnames:
  - "comfyui.fluxibri.lan"
  rules:
  - backendRefs:
    - name: keda-add-ons-http-interceptor-proxy
      namespace: keda  # Gateway API supports cross-namespace natively
      port: 8080
```

**Pros**: Modern standard, better for multi-cluster
**Cons**: Requires Envoy Gateway installation (additional complexity)

## References

- KEDA HTTP Add-on Walkthrough: https://github.com/kedacore/http-add-on/blob/main/docs/walkthrough.md
- NGINX Ingress cross-namespace: https://kubernetes.github.io/ingress-nginx/user-guide/basic-usage/
- KEDA HTTP Add-on Architecture: https://github.com/kedacore/http-add-on/blob/main/docs/design.md
- Integration Tests (30+ examples): https://github.com/kedacore/http-add-on/tree/main/tests/checks

## Conclusion

**NGINX Ingress Controller is the recommended solution** for KEDA HTTP Add-on integration. It:
1. ✅ Fully supports cross-namespace service routing
2. ✅ Is officially documented by KEDA project
3. ✅ Has extensive production usage (Kubernetes community standard)
4. ✅ Enables HTTP-based autoscaling with scale-from-zero

Migration is straightforward and can be done without downtime (parallel installation).
