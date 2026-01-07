---
title: "Application Deployment Guide"
summary: "Complete guide for deploying applications with frontend access in Fluxibri K3s cluster using Traefik Ingress"
updated: 2026-01-06
---

# Application Deployment Guide

**Target Audience:** Developers deploying applications to Fluxibri cluster  
**Prerequisites:** kubectl access, application containerized  
**Estimated Time:** 15-30 minutes per application

---

## Architecture Overview

### 3-Layer Model

```
┌─────────────────────────────────────────────────────────────┐
│  External Network (LAN/Internet)                            │
└────────────────────┬────────────────────────────────────────┘
                     │
                     ▼
┌─────────────────────────────────────────────────────────────┐
│  Layer 1: Traefik Ingress Controller (Load Balancer)       │
│  - HTTP/HTTPS routing                                        │
│  - TLS termination (auto self-signed certs)                 │
│  - Host-based routing (*.fluxibri.lan)                      │
│  - External IPs: 192.168.1.12, 192.168.1.16, etc.          │
└────────────────────┬────────────────────────────────────────┘
                     │
                     ▼
┌─────────────────────────────────────────────────────────────┐
│  Layer 2: Kubernetes Service (ClusterIP)                    │
│  - Internal load balancing across pods                      │
│  - Service discovery (DNS: servicename.namespace.svc)       │
│  - Port mapping (80 → 8080)                                 │
└────────────────────┬────────────────────────────────────────┘
                     │
                     ▼
┌─────────────────────────────────────────────────────────────┐
│  Layer 3: Pod Replicas (Containers)                         │
│  - Application runtime                                       │
│  - Auto-restart on failure                                   │
│  - Resource limits enforced                                  │
│  - Health checks (liveness/readiness probes)                │
└─────────────────────────────────────────────────────────────┘
```

---

## Deployment Workflow (SOTA 2026)

### Step 1: Build Multi-Arch Container Image

**Best Practice:** Native builds for ARM64 + AMD64 (no emulation)

```bash
# Setup distributed buildkit (one-time)
cd /home/codeai/fluxibri_core
bash scripts/setup-distributed-buildkit.sh

# Build for multiple architectures
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/my-webapp:latest \
  --push \
  .
```

**Alternative: Use example script**
```bash
bash scripts/build-example-multiarch.sh my-webapp latest
```

**Key Points:**
- ✅ Use local registry `192.168.1.12:5000` (no auth required)
- ✅ Build on native architecture nodes (faster)
- ✅ Tag with semantic versioning: `v1.2.3` or commit SHA
- ❌ Avoid `latest` in production (use specific versions)

---

### Step 2: Create Kubernetes Deployment

**File:** `deploy/k3s/apps/my-webapp/deployment.yaml`

```yaml
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-webapp
  namespace: apps
  labels:
    app.kubernetes.io/name: my-webapp
    app.kubernetes.io/version: "1.0.0"
    app.kubernetes.io/component: web
    app.kubernetes.io/part-of: fluxibri
    fluxibri.ai/tier: small
spec:
  replicas: 3  # High availability
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 1
      maxUnavailable: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: my-webapp
  template:
    metadata:
      labels:
        app.kubernetes.io/name: my-webapp
        app.kubernetes.io/version: "1.0.0"
      annotations:
        prometheus.io/scrape: "true"
        prometheus.io/port: "9090"
    spec:
      # Security Context (non-root user)
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        fsGroup: 1000
      
      # Pod anti-affinity (spread across nodes)
      affinity:
        podAntiAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            podAffinityTerm:
              labelSelector:
                matchExpressions:
                - key: app.kubernetes.io/name
                  operator: In
                  values:
                  - my-webapp
              topologyKey: kubernetes.io/hostname
      
      containers:
      - name: webapp
        image: 192.168.1.12:5000/my-webapp:v1.0.0
        imagePullPolicy: Always
        
        ports:
        - name: http
          containerPort: 8080
          protocol: TCP
        - name: metrics
          containerPort: 9090
          protocol: TCP
        
        # Resource limits (required by LimitRange)
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 1
            memory: 1Gi
        
        # Health checks
        livenessProbe:
          httpGet:
            path: /health
            port: 8080
          initialDelaySeconds: 30
          periodSeconds: 10
          timeoutSeconds: 5
          failureThreshold: 3
        
        readinessProbe:
          httpGet:
            path: /ready
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 5
          timeoutSeconds: 3
          failureThreshold: 2
        
        # Environment variables
        env:
        - name: APP_ENV
          value: "production"
        - name: LOG_LEVEL
          value: "info"
        - name: METRICS_PORT
          value: "9090"
        
        # Security context (container-level)
        securityContext:
          allowPrivilegeEscalation: false
          capabilities:
            drop:
            - ALL
          readOnlyRootFilesystem: true
        
        # Volume mounts (if needed)
        volumeMounts:
        - name: tmp
          mountPath: /tmp
        - name: cache
          mountPath: /app/cache
      
      volumes:
      - name: tmp
        emptyDir: {}
      - name: cache
        emptyDir: {}
```

**Key Best Practices:**
- ✅ **Labels:** Use standard Kubernetes labels (`app.kubernetes.io/*`)
- ✅ **Replicas:** Minimum 3 for HA (survives node failures)
- ✅ **Resources:** Always define requests/limits (enforced by ResourceQuota)
- ✅ **Health Checks:** Liveness + Readiness probes
- ✅ **Security:** Non-root user, read-only filesystem, drop capabilities
- ✅ **Anti-Affinity:** Spread pods across nodes (high availability)

---

### Step 3: Create Kubernetes Service

**File:** `deploy/k3s/apps/my-webapp/service.yaml`

```yaml
---
apiVersion: v1
kind: Service
metadata:
  name: my-webapp
  namespace: apps
  labels:
    app.kubernetes.io/name: my-webapp
spec:
  type: ClusterIP  # Internal only (Ingress handles external access)
  sessionAffinity: ClientIP  # Sticky sessions (optional)
  sessionAffinityConfig:
    clientIP:
      timeoutSeconds: 3600
  selector:
    app.kubernetes.io/name: my-webapp
  ports:
  - name: http
    port: 80
    targetPort: http
    protocol: TCP
  - name: metrics
    port: 9090
    targetPort: metrics
    protocol: TCP
```

**Service Types:**
- **ClusterIP** (default): Internal only, requires Ingress for external access
- **NodePort**: Exposes on all nodes (ports 30000-32767) - avoid in production
- **LoadBalancer**: Cloud provider load balancer (K3s creates ServiceLB)

**Best Practice:** Use ClusterIP + Ingress for HTTP/HTTPS applications

---

### Step 4: Create Traefik Ingress

**File:** `deploy/k3s/apps/my-webapp/ingress.yaml`

```yaml
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: my-webapp
  namespace: apps
  labels:
    app.kubernetes.io/name: my-webapp
  annotations:
    # Traefik-specific annotations
    traefik.ingress.kubernetes.io/router.entrypoints: web,websecure
    traefik.ingress.kubernetes.io/router.tls: "true"
    
    # Security headers
    traefik.ingress.kubernetes.io/router.middlewares: default-security-headers@kubernetescrd
    
    # Rate limiting (optional)
    traefik.ingress.kubernetes.io/router.middlewares: default-rate-limit@kubernetescrd
spec:
  ingressClassName: traefik
  rules:
  # Primary hostname (internal LAN)
  - host: my-webapp.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: my-webapp
            port:
              number: 80
  
  # Alternative: nip.io (wildcard DNS for any IP)
  - host: my-webapp.192.168.1.12.nip.io
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: my-webapp
            port:
              number: 80
  
  tls:
  - hosts:
    - my-webapp.fluxibri.lan
    - my-webapp.192.168.1.12.nip.io
    secretName: fluxibri-tls  # Auto-generated by cert-manager or manual
```

**DNS Options:**
1. **Local DNS:** Add `192.168.1.12 my-webapp.fluxibri.lan` to `/etc/hosts`
2. **nip.io:** Wildcard DNS service (no configuration needed)
   - `my-webapp.192.168.1.12.nip.io` → resolves to `192.168.1.12`
3. **Production:** Use real domain + Let's Encrypt with cert-manager

---

### Step 5: Deploy to Cluster

#### Option A: Direct Apply (Simple)

```bash
cd /home/codeai/fluxibri_core

kubectl apply -f deploy/k3s/apps/my-webapp/deployment.yaml
kubectl apply -f deploy/k3s/apps/my-webapp/service.yaml
kubectl apply -f deploy/k3s/apps/my-webapp/ingress.yaml
```

#### Option B: Kustomize (Recommended - DRY)

**File:** `deploy/k3s/apps/my-webapp/kustomization.yaml`

```yaml
---
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

namespace: apps

resources:
- deployment.yaml
- service.yaml
- ingress.yaml

# Common labels
commonLabels:
  app.kubernetes.io/managed-by: kustomize
  fluxibri.ai/component: webapp

# Image transformation
images:
- name: my-webapp
  newName: 192.168.1.12:5000/my-webapp
  newTag: v1.0.0

# ConfigMap generator (optional)
configMapGenerator:
- name: my-webapp-config
  literals:
  - APP_ENV=production
  - LOG_LEVEL=info
```

**Deploy with Kustomize:**
```bash
kubectl apply -k deploy/k3s/apps/my-webapp/
```

**Benefits:**
- ✅ Single command deployment
- ✅ Environment-specific overlays (dev/staging/prod)
- ✅ Centralized image management
- ✅ No hardcoded values in YAML

---

### Step 6: Verify Deployment

```bash
# 1. Check deployment status
kubectl get deployment my-webapp -n apps
kubectl rollout status deployment/my-webapp -n apps

# 2. Check pods are running
kubectl get pods -n apps -l app.kubernetes.io/name=my-webapp

# 3. Check service endpoints
kubectl get endpoints my-webapp -n apps

# 4. Check ingress
kubectl get ingress my-webapp -n apps

# 5. Test internal connectivity
kubectl run -it --rm debug --image=curlimages/curl --restart=Never -- \
  curl http://my-webapp.apps.svc.cluster.local

# 6. Test external connectivity
curl http://my-webapp.fluxibri.lan
curl https://my-webapp.192.168.1.12.nip.io
```

**Expected Output:**
```
NAME        READY   UP-TO-DATE   AVAILABLE   AGE
my-webapp   3/3     3            3           2m

NAME                         READY   STATUS    RESTARTS   AGE
my-webapp-7d9f8c5b6d-abc12   1/1     Running   0          2m
my-webapp-7d9f8c5b6d-def34   1/1     Running   0          2m
my-webapp-7d9f8c5b6d-ghi56   1/1     Running   0          2m
```

---

## Real-World Examples from Fluxibri

### Example 1: Grafana (Monitoring UI)

```bash
# View configuration
kubectl get ingress grafana-ingress -n monitoring -o yaml
```

**Hostnames:**
- `grafana.fluxibri.lan` (internal LAN)
- `grafana.192.168.1.16.nip.io` (public wildcard DNS)
- `grafana.192.168.1.237.nip.io` (alternative IP)

**Access:** https://grafana.fluxibri.lan

### Example 2: Prometheus (Metrics DB)

```bash
kubectl get ingress prometheus-ingress -n monitoring -o yaml
```

**Hostnames:**
- `prometheus.fluxibri.lan`
- `prometheus.192.168.1.12.nip.io`

**Access:** http://prometheus.fluxibri.lan

### Example 3: MCP Gateway (AI Agent Integration)

```bash
kubectl get ingress mcp-gateway -n default -o yaml
```

**Hostnames:**
- `mcp.fluxibri.lan` (internal)
- `mcp-gateway.fluxibri.external` (external access)

**Access:** http://mcp.fluxibri.lan:8200

---

## Advanced Patterns

### 1. Blue-Green Deployment

Deploy new version alongside old:

```yaml
# Blue (current)
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-webapp-blue
spec:
  replicas: 3
  template:
    metadata:
      labels:
        app: my-webapp
        version: blue

---
# Green (new)
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-webapp-green
spec:
  replicas: 3
  template:
    metadata:
      labels:
        app: my-webapp
        version: green

---
# Service switches traffic
apiVersion: v1
kind: Service
metadata:
  name: my-webapp
spec:
  selector:
    app: my-webapp
    version: green  # Switch to new version
```

**Rollback:** Change selector back to `version: blue`

### 2. Canary Deployment (Gradual Rollout)

Use Traefik weighted routing:

```yaml
apiVersion: traefik.io/v1alpha1
kind: TraefikService
metadata:
  name: my-webapp-canary
spec:
  weighted:
    services:
    - name: my-webapp-v1
      weight: 90  # 90% to old version
      port: 80
    - name: my-webapp-v2
      weight: 10  # 10% to new version
      port: 80
```

### 3. Persistent Storage (StatefulSet)

For databases or stateful apps:

```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: my-database
spec:
  serviceName: my-database
  replicas: 3
  volumeClaimTemplates:
  - metadata:
      name: data
    spec:
      accessModes: ["ReadWriteOnce"]
      storageClassName: local-path
      resources:
        requests:
          storage: 10Gi
```

### 4. ConfigMap + Secret Management

```yaml
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: my-webapp-config
data:
  APP_ENV: "production"
  LOG_LEVEL: "info"
  DATABASE_HOST: "postgres.database.svc.cluster.local"

---
apiVersion: v1
kind: Secret
metadata:
  name: my-webapp-secrets
type: Opaque
stringData:
  DATABASE_PASSWORD: "changeme"
  API_KEY: "secret-api-key"

---
# Reference in Deployment
spec:
  containers:
  - name: webapp
    envFrom:
    - configMapRef:
        name: my-webapp-config
    - secretRef:
        name: my-webapp-secrets
```

---

## Troubleshooting

### Pod Not Starting

```bash
# Check pod status
kubectl get pods -n apps

# View pod logs
kubectl logs -f <pod-name> -n apps

# Describe pod (see events)
kubectl describe pod <pod-name> -n apps

# Check resource quotas
kubectl describe resourcequota apps-quota -n apps
```

**Common Issues:**
- **ImagePullBackOff:** Image not in registry (check `192.168.1.12:5000/v2/_catalog`)
- **CrashLoopBackOff:** Application crash on startup (check logs)
- **Pending:** Node resources exhausted (check `kubectl top nodes`)

### Ingress Not Working

```bash
# Check Traefik pods
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik

# View Traefik logs
kubectl logs -f -n kube-system -l app.kubernetes.io/name=traefik

# Check ingress status
kubectl describe ingress my-webapp -n apps

# Test DNS resolution
nslookup my-webapp.fluxibri.lan
ping my-webapp.192.168.1.12.nip.io
```

**Common Issues:**
- **404 Not Found:** Host header mismatch (use exact hostname from Ingress)
- **Connection Refused:** Traefik not running or Service misconfigured
- **TLS Errors:** Certificate not valid (use `curl -k` to bypass)

### Service Not Reachable

```bash
# Check service endpoints
kubectl get endpoints my-webapp -n apps

# Test from inside cluster
kubectl run -it --rm debug --image=nicolaka/netshoot --restart=Never -- \
  curl -v http://my-webapp.apps.svc.cluster.local

# Check NetworkPolicies
kubectl get networkpolicies -n apps
```

---

## Best Practices Checklist

### Security ✅
- [ ] Run as non-root user (`runAsNonRoot: true`)
- [ ] Drop all capabilities (`drop: [ALL]`)
- [ ] Read-only root filesystem (`readOnlyRootFilesystem: true`)
- [ ] Use Secrets for sensitive data (not environment variables)
- [ ] Enable NetworkPolicies (restrict pod-to-pod traffic)
- [ ] Use TLS for external access (Ingress annotation)

### Reliability ✅
- [ ] Define resource requests/limits (CPU, memory)
- [ ] Configure liveness/readiness probes
- [ ] Use rolling updates (`maxSurge: 1, maxUnavailable: 1`)
- [ ] Minimum 3 replicas for HA
- [ ] Pod anti-affinity (spread across nodes)
- [ ] PodDisruptionBudget for critical services

### Observability ✅
- [ ] Expose metrics endpoint (Prometheus scraping)
- [ ] Add standard labels (`app.kubernetes.io/*`)
- [ ] Configure structured logging (JSON format)
- [ ] Add annotations for monitoring tools
- [ ] Health check endpoints (`/health`, `/ready`)

### Performance ✅
- [ ] Multi-arch images (ARM64 + AMD64)
- [ ] Use local registry (faster pulls)
- [ ] Image caching (shared NFS for models)
- [ ] CPU/memory limits prevent noisy neighbors
- [ ] Node selectors for GPU workloads

---

## Deployment Automation (GitOps - Future)

### Flux CD (Recommended for Production)

```yaml
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: GitRepository
metadata:
  name: fluxibri
  namespace: flux-system
spec:
  interval: 1m
  url: https://github.com/fluxibri/fluxibri_core
  ref:
    branch: main

---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata:
  name: apps
  namespace: flux-system
spec:
  interval: 5m
  path: ./deploy/k3s/apps
  prune: true
  sourceRef:
    kind: GitRepository
    name: fluxibri
```

**Benefits:**
- ✅ Git as single source of truth
- ✅ Automatic deployments on commit
- ✅ Rollback via Git revert
- ✅ Multi-cluster management

---

## Quick Reference

### Common Commands

```bash
# Deploy application
kubectl apply -k deploy/k3s/apps/my-webapp/

# Check status
kubectl get all -n apps -l app.kubernetes.io/name=my-webapp

# View logs
kubectl logs -f -n apps -l app.kubernetes.io/name=my-webapp

# Restart deployment
kubectl rollout restart deployment/my-webapp -n apps

# Scale replicas
kubectl scale deployment my-webapp -n apps --replicas=5

# Update image
kubectl set image deployment/my-webapp -n apps \
  webapp=192.168.1.12:5000/my-webapp:v1.1.0

# Delete application
kubectl delete -k deploy/k3s/apps/my-webapp/
```

### Useful Aliases

```bash
# Add to ~/.bashrc
alias k='kubectl'
alias kgp='kubectl get pods -A'
alias kgs='kubectl get services -A'
alias kgi='kubectl get ingress -A'
alias kl='kubectl logs -f'
alias kx='kubectl exec -it'
```

---

## Next Steps

1. **Deploy your first application** - Follow this guide
2. **Add monitoring** - See [Prometheus Integration Guide](../monitoring/Prometheus_Integration.md)
3. **Setup CI/CD** - See [Tekton Pipeline Guide](../ci-cd/Tekton_Setup.md)
4. **Enable GitOps** - See [Flux CD Setup](../gitops/Flux_Setup.md)

---

## Related Documentation

- [Distributed Multi-Arch Build Guide](Multi_Arch_Build_Complete_Reference.md)
- [Security Hardening Guide](../../5_development/SECURITY_HARDENING_GUIDE.md)
- [Resource Management](../../5_development/RESOURCE_MANAGEMENT_AUDIT.md)
- [Networking Guide](../../3_reference/Networking_Architecture.md)

---

**Last Updated:** 2026-01-06  
**Maintained By:** Fluxibri DevOps Team  
**Feedback:** Create issue or PR in GitHub repository
