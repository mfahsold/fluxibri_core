---
title: "Ingress SOTA Patterns - Fluxibri Reference"
summary: "State-of-the-art Ingress configuration patterns with Traefik, standard labels, and DRY principles"
updated: 2026-01-05
---

# Ingress SOTA Patterns

**DRY/KISS/SOTA best practices for Kubernetes Ingress resources in Fluxibri.**

---

## 📐 Standard Template (Copy & Adapt)

```yaml
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: <service-name>
  namespace: <namespace>
  labels:
    # MANDATORY: Standard Kubernetes labels
    app.kubernetes.io/name: <app-name>
    app.kubernetes.io/version: "<version>"
    app.kubernetes.io/component: ingress
    app.kubernetes.io/part-of: fluxibri
    app.kubernetes.io/managed-by: kustomize
  annotations:
    # Traefik routing (HTTPS-only recommended)
    traefik.ingress.kubernetes.io/router.entrypoints: websecure
    traefik.ingress.kubernetes.io/router.tls: "true"
    
    # Optional: Middleware chain (comma-separated)
    traefik.ingress.kubernetes.io/router.middlewares: <namespace>-<middleware1>@kubernetescrd,<namespace>-<middleware2>@kubernetescrd
    
    # Fluxibri metadata (recommended)
    fluxibri.ai/description: "<service description>"
    fluxibri.ai/documentation: "https://docs.fluxibri.ai/<path>"
    fluxibri.ai/backup-policy: "daily|none"  # or weekly, monthly
spec:
  ingressClassName: traefik
  tls:
  - hosts:
    - <service>.fluxibri.lan
    secretName: fluxibri-wildcard-tls
  rules:
  - host: <service>.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: <service-name>
            port:
              number: 80  # or your service port
```

---

## 🛡️ Common Traefik Middlewares

### Rate Limiting (Recommended for Public APIs)

```yaml
---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: ratelimit
  namespace: <namespace>
  labels:
    app.kubernetes.io/name: <app-name>
    app.kubernetes.io/component: middleware
    app.kubernetes.io/part-of: fluxibri
spec:
  rateLimit:
    average: 100      # Requests per period
    period: 1m        # 1 minute window
    burst: 50         # Burst capacity
```

**Usage in Ingress:**
```yaml
traefik.ingress.kubernetes.io/router.middlewares: <namespace>-ratelimit@kubernetescrd
```

---

### Request Buffering (Large File Uploads)

```yaml
---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: buffering
  namespace: <namespace>
  labels:
    app.kubernetes.io/name: <app-name>
    app.kubernetes.io/component: middleware
    app.kubernetes.io/part-of: fluxibri
spec:
  buffering:
    maxRequestBodyBytes: 104857600   # 100MB max upload
    memRequestBodyBytes: 10485760    # 10MB in-memory buffer
    maxResponseBodyBytes: 104857600  # 100MB max response
    memResponseBodyBytes: 10485760   # 10MB response buffer
```

---

### Timeout Hints (Long-Running Requests)

```yaml
---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: inference-timeout
  namespace: <namespace>
  labels:
    app.kubernetes.io/name: <app-name>
    app.kubernetes.io/component: middleware
    app.kubernetes.io/part-of: fluxibri
spec:
  headers:
    customRequestHeaders:
      X-Request-Timeout: "300"  # 5 minutes (in seconds)
```

**Note:** Actual timeout enforcement is controlled by Traefik's global configuration or Service annotations. This header provides hints to backends.

---

### CORS (Cross-Origin Requests)

```yaml
---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: cors
  namespace: <namespace>
  labels:
    app.kubernetes.io/name: <app-name>
    app.kubernetes.io/component: middleware
    app.kubernetes.io/part-of: fluxibri
spec:
  headers:
    accessControlAllowOriginList:
    - "https://fluxibri.lan"
    - "https://*.fluxibri.lan"
    accessControlAllowMethods:
    - GET
    - POST
    - PUT
    - DELETE
    - OPTIONS
    accessControlAllowHeaders:
    - "Content-Type"
    - "Authorization"
    accessControlMaxAge: 100
```

---

## 🏷️ Standard Labels (Mandatory)

All Ingress resources **must** include these labels:

```yaml
labels:
  app.kubernetes.io/name: <app-name>           # e.g., "exo", "grafana"
  app.kubernetes.io/version: "<version>"       # e.g., "0.1.0", "10.2.2"
  app.kubernetes.io/component: ingress         # Fixed value
  app.kubernetes.io/part-of: fluxibri          # Fixed value
  app.kubernetes.io/managed-by: kustomize      # or "helm", "flux"
```

**Optional Fluxibri labels:**
```yaml
  fluxibri.ai/tier: large                      # resource tier
  fluxibri.ai/gpu-enabled: "true"              # GPU workload
  fluxibri.ai/architecture: "arm64"            # architecture constraint
```

---

## 📝 Recommended Annotations

```yaml
annotations:
  # Traefik (required for routing)
  traefik.ingress.kubernetes.io/router.entrypoints: websecure
  traefik.ingress.kubernetes.io/router.tls: "true"
  
  # Fluxibri metadata (highly recommended)
  fluxibri.ai/description: "<one-line service description>"
  fluxibri.ai/documentation: "https://docs.fluxibri.ai/<path>"
  fluxibri.ai/backup-policy: "daily|weekly|monthly|none"
  
  # Prometheus (if service exposes metrics)
  prometheus.io/scrape: "true"
  prometheus.io/port: "<metrics-port>"
  prometheus.io/path: "/metrics"
```

---

## 🔗 Middleware Chaining

To apply multiple middlewares, chain them with commas:

```yaml
annotations:
  traefik.ingress.kubernetes.io/router.middlewares: |
    <namespace>-cors@kubernetescrd,
    <namespace>-ratelimit@kubernetescrd,
    <namespace>-buffering@kubernetescrd
```

**Order matters:** Middlewares are applied left-to-right.

**Example chain:**
1. CORS (handle preflight OPTIONS requests)
2. Rate limiting (block excessive requests)
3. Buffering (handle large uploads)
4. Timeout (set request timeout hints)

---

## 📋 Complete Example (Exo API)

```yaml
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: exo-api
  namespace: kubeai-system
  labels:
    app.kubernetes.io/name: exo
    app.kubernetes.io/version: "0.1.0"
    app.kubernetes.io/component: ingress
    app.kubernetes.io/part-of: fluxibri
    app.kubernetes.io/managed-by: kustomize
  annotations:
    # Traefik routing
    traefik.ingress.kubernetes.io/router.entrypoints: websecure
    traefik.ingress.kubernetes.io/router.tls: "true"
    
    # Middleware chain
    traefik.ingress.kubernetes.io/router.middlewares: |
      kubeai-system-inference-timeout@kubernetescrd,
      kubeai-system-ratelimit@kubernetescrd,
      kubeai-system-buffering@kubernetescrd
    
    # Fluxibri metadata
    fluxibri.ai/description: "OpenAI-compatible inference API for distributed LLM execution"
    fluxibri.ai/documentation: "https://docs.fluxibri.ai/exo"
    fluxibri.ai/backup-policy: "none"  # Stateless service
spec:
  ingressClassName: traefik
  tls:
  - hosts:
    - exo.fluxibri.lan
    secretName: fluxibri-wildcard-tls
  rules:
  - host: exo.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: exo-api
            port:
              number: 80
```

---

## 🧪 Testing Ingress

### Verify DNS Resolution

```bash
# Local DNS (via /etc/hosts or CoreDNS)
ping exo.fluxibri.lan
```

### Test HTTP Endpoint

```bash
# HTTP (if web entrypoint enabled)
curl http://exo.fluxibri.lan/v1/models

# HTTPS (production)
curl -k https://exo.fluxibri.lan/v1/models
```

### Check Ingress Status

```bash
# List all Ingress resources
kubectl get ingress -A

# Describe specific Ingress
kubectl describe ingress <name> -n <namespace>

# Check Traefik routing
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik
```

---

## 🔍 Troubleshooting

### 1. Ingress Not Accessible

**Check Traefik pod:**
```bash
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik
```

**Verify IngressClass:**
```bash
kubectl get ingressclass
# Should show: traefik (default)
```

### 2. TLS Certificate Issues

**Check secret exists:**
```bash
kubectl get secret fluxibri-wildcard-tls -n <namespace>
```

**Regenerate self-signed cert:**
```bash
# See: docs/2_how-to/TLS_CERTIFICATE_GUIDE.md
```

### 3. Middleware Errors

**Check Middleware resources:**
```bash
kubectl get middleware -n <namespace>
kubectl describe middleware <name> -n <namespace>
```

**Common issues:**
- Typo in middleware name
- Wrong namespace reference
- Invalid YAML syntax in spec

### 4. Rate Limiting Too Strict

**Adjust rate limit:**
```yaml
spec:
  rateLimit:
    average: 1000  # Increase from 100
    burst: 500     # Increase from 50
```

---

## 📚 Additional Resources

- **Traefik Docs:** https://doc.traefik.io/traefik/routing/providers/kubernetes-ingress/
- **Traefik Middlewares:** https://doc.traefik.io/traefik/middlewares/overview/
- **Kubernetes Ingress:** https://kubernetes.io/docs/concepts/services-networking/ingress/
- **Fluxibri Config:** `deploy/k3s/config-global.yaml` (DRY source of truth)

---

## ✅ Checklist (Before Committing Ingress)

- [ ] Standard Kubernetes labels (`app.kubernetes.io/*`)
- [ ] Fluxibri metadata annotations (`fluxibri.ai/*`)
- [ ] TLS enabled (`traefik.ingress.kubernetes.io/router.tls: "true"`)
- [ ] Appropriate middleware chain (rate-limit, buffering, etc.)
- [ ] Prometheus annotations (if service has metrics)
- [ ] Documentation link (`fluxibri.ai/documentation`)
- [ ] Tested with `curl` (HTTP/HTTPS)
- [ ] Added to `kustomization.yaml` (if new file)

---

**Last Updated:** 2026-01-05  
**Maintained By:** Fluxibri Core Team  
**Status:** Production-Ready (SOTA 2026)
