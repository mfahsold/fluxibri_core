---
title: "Developer Deployment & Multi-Arch Build Guide"
summary: "Canonical workflow for secure cluster deployments with distributed multi-arch builds - SOTA standards"
updated: 2026-01-05
---

# Developer Deployment & Multi-Arch Build Guide

**Audience:** Backend developers deploying Fluxibri services  
**Scope:** Local development → K3s cluster deployment with multi-arch builds  
**Standards:** SOTA 2026 (GitOps, Kustomize, distributed buildkit, RBAC-aware)

---

## Quick Start (5 Minutes)

```bash
# 1️⃣  Setup local kubectl access
bash scripts/setup-kubeconfig.sh

# 2️⃣  Setup distributed buildkit cluster
bash scripts/setup-distributed-buildkit.sh

# 3️⃣  Build multi-arch image (native compilation on all nodes)
bash scripts/build-example-multiarch.sh

# 4️⃣  Deploy with GitOps
kubectl apply -k deploy/k3s/apps/your-service/

# 5️⃣  Verify deployment
make health
```

---

## Phase 1: Developer Setup (First Time Only)

### 1.1 Kubeconfig Access

```bash
# Request kubeconfig from control plane admin
# Located at: /etc/rancher/k3s/k3s.yaml (on Pi 5 control plane)

# If you're on the control plane (192.168.1.12):
sudo cp /etc/rancher/k3s/k3s.yaml ~/.kube/config
sudo chown $USER:$USER ~/.kube/config
chmod 600 ~/.kube/config

# If remote access needed:
# 1. Contact: codeai@fluxibri.lan (admin)
# 2. File transfer: scp codeai@192.168.1.12:/etc/rancher/k3s/k3s.yaml ~/.kube/config
# 3. Edit config: Replace 127.0.0.1 → 192.168.1.12
sed -i 's/127.0.0.1/192.168.1.12/g' ~/.kube/config

# 4. Test connection
kubectl get nodes
# Expected: 7 nodes (all Ready)
```

### 1.2 Verify Cluster Access

```bash
# List cluster nodes
kubectl get nodes -o wide
# Output:
# NAME          STATUS   ROLES                AGE    VERSION           INTERNAL-IP     OS-IMAGE
# pi5-control   Ready    control-plane,etcd   120d   v1.34.3+k3s1      192.168.1.12    Ubuntu 24.04 LTS
# jetson-gpu    Ready    <none>               100d   v1.34.3+k3s1      192.168.1.16    Ubuntu 22.04 LTS
# ...

# Verify namespace access
kubectl get namespaces | grep -E "default|apps|kube-system"

# Check RBAC: Can you list pods?
kubectl get pods -n default
```

### 1.3 Configure Git-Based Deployments (DRY)

```bash
# Clone infrastructure repository (private)
git clone ssh://git@github.com:fluxibri/fluxibri-core.git
cd fluxibri-core

# Configure git author
git config user.name "Developer Name"
git config user.email "dev@fluxibri.ai"

# Verify branch (should be 'main' or 'develop')
git branch -a
git status
```

---

## Phase 2: Multi-Arch Distributed Build Setup

### 2.1 Understanding Multi-Arch Strategy

**Why Distributed Builds?**
- ✅ **Native Compilation:** ARM64 on ARM nodes, AMD64 on x86 nodes (10x faster)
- ✅ **Parallel Builds:** 7 nodes compile simultaneously
- ✅ **No Emulation:** QEMU cross-compilation is slow (10 min → 100 min)
- ✅ **SOTA Standard:** Docker Buildkit + distributed buildkit-builder nodes

**Cluster Architecture:**

```
Your Dev Machine:
  ├─ buildctl (client)
  └─ DOCKER_BUILDKIT=1 docker build

                    ↓ (TCP: port 1234)

K3s Cluster (7 nodes):
  ├─ buildkit-amd64-0  (native AMD64 builds)
  ├─ buildkit-amd64-1  (native AMD64 builds)
  ├─ buildkit-arm64-0  (native ARM64 builds)
  ├─ buildkit-arm64-1  (native ARM64 builds)
  └─ buildkit-gpu-0    (GPU-optimized builds)

                    ↓ (results)

Registry (192.168.1.12:5000):
  ├─ myapp:amd64-latest
  ├─ myapp:arm64-latest
  └─ myapp:latest (multi-arch manifest)
```

### 2.2 Setup Distributed Buildkit (First Time)

```bash
# Step 1: Deploy buildkit-builder pods to cluster
kubectl apply -f deploy/k3s/build/buildkit-builders.yaml

# Expected output:
# deployment.apps/buildkit-amd64 created
# deployment.apps/buildkit-arm64 created
# daemonset.apps/buildkit-service created

# Step 2: Wait for buildkit pods to be ready
kubectl wait --for=condition=ready pod \
  -l app=buildkit \
  -n kube-system \
  --timeout=300s

# Step 3: Port-forward buildkit service to your dev machine
# Option A: Local tunnel (for same-network dev)
kubectl port-forward -n kube-system service/buildkit 1234:1234 &

# Option B: SSH tunnel (for remote dev)
# ssh -L 1234:192.168.1.12:1234 codeai@192.168.1.12 -N &

# Step 4: Create buildkit context on dev machine
docker buildx create \
  --name fluxibri-cluster \
  --driver remote \
  --driver-opt network=host \
  tcp://127.0.0.1:1234

# Step 5: Set as default
docker buildx use fluxibri-cluster

# Step 6: Verify builders
docker buildx ls
# Output:
# NAME                 DRIVER/ENDPOINT STATUS BUILDKITVERSION
# fluxibri-cluster *   remote          running  v0.13.x
#   └─ unix:// (amd64) running  v0.13.x
#   └─ unix:// (arm64) running  v0.13.x

# ✅ Ready for builds!
```

### 2.3 Verify Buildkit Connectivity

```bash
# Inspect buildkit builder
docker buildx inspect fluxibri-cluster --bootstrap

# Expected:
# Name:   fluxibri-cluster
# Driver: remote
# Nodes:
# - Flags:   --allow-insecure-entitlement security.insecure
#   GCWorkers: 4
#   Buildkit: v0.13.0
#   Platforms: linux/amd64, linux/arm64, linux/arm/v7

# Test build (small image)
docker buildx build --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/test:latest \
  --load \
  -f - << 'EOF'
FROM alpine:latest
RUN echo "Multi-arch test"
EOF

# Verify registry has both architectures
curl -s http://192.168.1.12:5000/v2/test/manifests/latest | jq '.config.digest'
```

---

## Phase 3: Build Your Application

### 3.1 Prepare Dockerfile (SOTA Standards)

```dockerfile
# Dockerfile (SOTA 2026 standards)
# Key principles:
# - Multi-stage builds (reduce final image size)
# - Non-root user (security)
# - Explicit platform specification
# - Minimal dependencies

# Stage 1: Builder (compile on native architecture)
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS builder

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source
COPY . .

# Build for target architecture (buildkit handles this automatically)
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
  -o /tmp/app \
  -ldflags="-s -w" \
  ./cmd/myapp

# Stage 2: Runtime (minimal)
FROM --platform=$TARGETPLATFORM alpine:3.20

# Install runtime dependencies only
RUN apk add --no-cache ca-certificates curl

# Create non-root user
RUN addgroup -g 1000 app && \
    adduser -D -u 1000 -G app app

# Copy binary from builder
COPY --from=builder /tmp/app /usr/local/bin/app
COPY --chown=app:app ./config /etc/app/config

WORKDIR /home/app
USER app

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD curl -f http://localhost:8000/health || exit 1

EXPOSE 8000
CMD ["app", "--config=/etc/app/config/app.toml"]
```

### 3.2 Build Multi-Arch Image

**Method 1: Automatic Detection (RECOMMENDED)**

```bash
# Buildkit automatically compiles on native architecture for each platform
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:v1.0.0 \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  -f Dockerfile \
  .

# Expected output:
# => Building for linux/amd64...
# [0s] exporting to image
# [2s] Pushed 192.168.1.12:5000/myapp:v1.0.0
# => Building for linux/arm64...
# [5s] exporting to image
# [3s] Pushed 192.168.1.12:5000/myapp:v1.0.0
# => Pushing manifest [5s]
# [7s] Done: 192.168.1.12:5000/myapp:v1.0.0

# ✅ Image ready on all architectures!
```

**Method 2: Load to Local Docker (Development)**

```bash
# Build only for current architecture, load locally
docker buildx build \
  --load \
  -t myapp:dev \
  -f Dockerfile \
  .

# Test locally
docker run --rm myapp:dev --help
```

**Method 3: Build Sequential (Slow, Debug Only)**

```bash
# Build AMD64 only
docker buildx build \
  --platform linux/amd64 \
  -t 192.168.1.12:5000/myapp:amd64-latest \
  --push \
  .

# Build ARM64 only
docker buildx build \
  --platform linux/arm64 \
  -t 192.168.1.12:5000/myapp:arm64-latest \
  --push \
  .

# Note: Manual manifest creation needed!
# Prefer Method 1 for automatic manifest
```

### 3.3 Build Output Analysis

```bash
# Check what was built
docker buildx du

# View image manifest (multiple architectures)
docker buildx build . --platform linux/amd64,linux/arm64 \
  --output type=oci \
  --dry-run | jq '.layers'

# Verify image size (should be <500MB each)
curl -s http://192.168.1.12:5000/v2/myapp/blobs/sha256:abcd... | wc -c
```

### 3.4 Build Performance Tuning

```bash
# Use build cache (speeds up rebuilds)
docker buildx build \
  --cache-from=type=registry \
  --cache-to=type=registry \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  .

# Parallel builds on multiple nodes (automatic)
# Check: kubectl get pods -n kube-system -l app=buildkit

# Expected: 2-4 pods building simultaneously
# Total time: 2-5 minutes (vs 30+ with emulation)
```

---

## Phase 4: Define Kubernetes Manifests (GitOps)

### 4.1 Structure (DRY Kustomize Pattern)

```
deploy/k3s/apps/myapp/
├── base/                          # Base configuration
│   ├── kustomization.yaml         # Image, replicas, namespace
│   ├── deployment.yaml            # Pod spec
│   ├── service.yaml               # ClusterIP service
│   ├── ingress.yaml               # Traefik routing
│   ├── configmap.yaml             # Configuration
│   └── rbac.yaml                  # ServiceAccount, Role, RoleBinding
├── overlays/
│   ├── dev/                       # Development overrides
│   │   ├── kustomization.yaml     # 1 replica, no resource limits
│   │   └── patch-replicas.yaml
│   ├── staging/                   # Staging overrides
│   │   └── kustomization.yaml     # 2 replicas, partial limits
│   └── production/                # Production overrides
│       ├── kustomization.yaml     # 3 replicas, strict limits
│       └── patch-production.yaml
└── README.md                      # Deployment instructions
```

### 4.2 Base Deployment Manifest

```yaml
# deploy/k3s/apps/myapp/base/deployment.yaml
# SOTA standards:
# - Explicit image reference (no 'latest' tag)
# - Resource requests/limits (prevent noisy neighbor)
# - Health checks (startup, liveness, readiness)
# - Non-root user (security)
# - Security context (read-only filesystem)

apiVersion: apps/v1
kind: Deployment
metadata:
  name: myapp
  namespace: apps
  labels:
    app.kubernetes.io/name: myapp
    app.kubernetes.io/version: "1.0.0"
    app.kubernetes.io/component: application
    app.kubernetes.io/part-of: fluxibri

spec:
  replicas: 3  # Override in overlays
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 1
      maxUnavailable: 0  # Zero downtime deployments

  selector:
    matchLabels:
      app: myapp

  template:
    metadata:
      labels:
        app: myapp
        version: "1.0.0"
      annotations:
        prometheus.io/scrape: "true"
        prometheus.io/port: "8000"
        prometheus.io/path: "/metrics"

    spec:
      # RBAC: Use namespace-scoped ServiceAccount
      serviceAccountName: myapp

      # Pod security context (read-only filesystem)
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        runAsGroup: 1000
        fsReadOnlyRootFilesystem: true

      # Anti-affinity: spread pods across nodes
      affinity:
        podAntiAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
          - weight: 100
            podAffinityTerm:
              labelSelector:
                matchExpressions:
                - key: app
                  operator: In
                  values:
                  - myapp
              topologyKey: kubernetes.io/hostname

      # Containers
      containers:
      - name: myapp
        image: 192.168.1.12:5000/myapp:1.0.0  # Explicit tag (not 'latest')
        imagePullPolicy: IfNotPresent

        # Port exposure
        ports:
        - name: http
          containerPort: 8000
          protocol: TCP

        # Environment (from ConfigMap)
        envFrom:
        - configMapRef:
            name: myapp-config

        # Environment variables (explicit)
        env:
        - name: LOG_LEVEL
          value: "info"
        - name: PORT
          value: "8000"

        # Resource management (SOTA: always set)
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 500m
            memory: 1Gi

        # Startup probe (wait for app to start)
        startupProbe:
          httpGet:
            path: /health
            port: 8000
            scheme: HTTP
          initialDelaySeconds: 0
          periodSeconds: 10
          timeoutSeconds: 3
          failureThreshold: 30  # 5 minutes max

        # Liveness probe (restart if unresponsive)
        livenessProbe:
          httpGet:
            path: /health
            port: 8000
            scheme: HTTP
          initialDelaySeconds: 30
          periodSeconds: 10
          timeoutSeconds: 3
          failureThreshold: 3

        # Readiness probe (remove from load balancer if not ready)
        readinessProbe:
          httpGet:
            path: /ready
            port: 8000
            scheme: HTTP
          initialDelaySeconds: 10
          periodSeconds: 5
          timeoutSeconds: 3
          failureThreshold: 1

        # Volume mounts
        volumeMounts:
        - name: config
          mountPath: /etc/myapp/config
          readOnly: true
        - name: tmp
          mountPath: /tmp
        - name: cache
          mountPath: /var/cache/myapp

        # Container security context
        securityContext:
          allowPrivilegeEscalation: false
          capabilities:
            drop:
            - ALL
          readOnlyRootFilesystem: true

      # Volumes
      volumes:
      - name: config
        configMap:
          name: myapp-config
          defaultMode: 0444  # Read-only

      - name: tmp
        emptyDir: {}

      - name: cache
        emptyDir:
          sizeLimit: 1Gi

      # Pod disruption budget (high availability)
      # (defined in pdb.yaml)

      # Toleration for node maintenance
      tolerations:
      - key: "node.kubernetes.io/not-ready"
        operator: "Exists"
        effect: "NoExecute"
        tolerationSeconds: 300
```

### 4.3 Service Manifest

```yaml
# deploy/k3s/apps/myapp/base/service.yaml
# Type: ClusterIP (internal routing)
# Traefik Ingress handles external exposure

apiVersion: v1
kind: Service
metadata:
  name: myapp
  namespace: apps
  labels:
    app: myapp

spec:
  type: ClusterIP
  selector:
    app: myapp

  ports:
  - name: http
    port: 8000
    targetPort: http
    protocol: TCP
```

### 4.4 Ingress Manifest (Traefik)

```yaml
# deploy/k3s/apps/myapp/base/ingress.yaml
# SOTA: Use IngressRoute (Traefik CRD)
# Not legacy Ingress resource

apiVersion: traefik.io/v1alpha1
kind: IngressRoute
metadata:
  name: myapp
  namespace: apps
  labels:
    app: myapp

spec:
  # Routing rules
  routes:
  - match: Host(`myapp.fluxibri.lan`)
    kind: Rule
    services:
    - name: myapp
      port: 8000
      weight: 100
    middlewares:
    - name: compress
    - name: retry

  # TLS (automatic self-signed)
  tls:
    secretName: myapp-tls
    certResolver: selfSigned
```

### 4.5 Kustomization Base

```yaml
# deploy/k3s/apps/myapp/base/kustomization.yaml
# Single source of truth for image, replicas, namespace

apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

namespace: apps

# Image configuration (DRY: update here, propagates to all manifests)
images:
- name: 192.168.1.12:5000/myapp
  newTag: "1.0.0"  # Change version here only

# Common labels (added to all resources)
commonLabels:
  fluxibri.ai/team: platform
  fluxibri.ai/component: myapp

# Common annotations (added to all resources)
commonAnnotations:
  fluxibri.ai/managed-by: "kustomize"

# Resources
resources:
- deployment.yaml
- service.yaml
- ingress.yaml
- configmap.yaml
- rbac.yaml
- pdb.yaml

# Patches (replication, resource limits)
replicas:
- name: myapp
  count: 3

# ConfigMap generator (auto-hash for rollouts)
configMapGenerator:
- name: myapp-config
  behavior: create
  files:
  - config/application.toml
  - config/logging.yaml
```

### 4.6 Production Overlay

```yaml
# deploy/k3s/apps/myapp/overlays/production/kustomization.yaml
# Production-specific overrides

apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

# Inherit base configuration
bases:
- ../../base

# Resource quotas (prevent runaway resources)
resources:
- quota.yaml
- pdb.yaml

# Patches for production
patches:
# Increase replicas for HA
- target:
    kind: Deployment
    name: myapp
  patch: |-
    - op: replace
      path: /spec/replicas
      value: 5

# Stricter resource limits
- target:
    kind: Deployment
    name: myapp
  patch: |-
    - op: replace
      path: /spec/template/spec/containers/0/resources/limits/cpu
      value: "2"
    - op: replace
      path: /spec/template/spec/containers/0/resources/limits/memory
      value: "2Gi"

# Update image tag for production
images:
- name: 192.168.1.12:5000/myapp
  newTag: "1.0.0-prod"  # Use explicit production tag
```

---

## Phase 5: Canonical Deployment Workflow

### 5.1 Commit Code + Build Image

```bash
# 1. Make code changes
vi cmd/myapp/main.go

# 2. Commit to Git (IMPORTANT: version control everything)
git add -A
git commit -m "feat: add new feature to myapp"

# 3. Tag release (semantic versioning)
git tag -a v1.0.0 -m "Release myapp v1.0.0"
git push origin main --tags

# 4. Build multi-arch image (automated, all platforms)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:1.0.0 \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  .

# Expected: 2-5 minutes (parallel compilation on 7 nodes)
# ✅ Image ready in registry
```

### 5.2 Update Kubernetes Manifests

```bash
# 1. Update image tag in Kustomize base
vi deploy/k3s/apps/myapp/base/kustomization.yaml
# Change: newTag: "1.0.0"

# 2. Review changes (DRY run)
kubectl kustomize deploy/k3s/apps/myapp/overlays/production

# 3. Commit manifest changes
git add deploy/k3s/apps/myapp/
git commit -m "chore: update myapp to v1.0.0"
git push origin main
```

### 5.3 Deploy to Cluster

**Option A: Manual Deployment (Immediate)**

```bash
# Apply changes immediately
kubectl apply -k deploy/k3s/apps/myapp/overlays/production

# Watch rollout (zero-downtime)
kubectl rollout status deployment/myapp -n apps -w

# Expected output:
# deployment "myapp" successfully rolled out
```

**Option B: GitOps (Recommended for Production)**

```bash
# Configure Flux (automated syncs from Git)
flux create source git fluxibri \
  --url=ssh://git@github.com:fluxibri/fluxibri-core.git \
  --branch=main \
  --interval=5m

# Create kustomization (auto-deploy on Git changes)
flux create kustomization myapp \
  --source=fluxibri \
  --path=./deploy/k3s/apps/myapp/overlays/production \
  --prune=true \
  --interval=5m

# Verify (syncs automatically every 5 minutes)
flux get all -n flux-system
```

### 5.4 Verify Deployment

```bash
# 1. Check rollout status
kubectl get deployment myapp -n apps
# Expected: READY: 5/5, UPDATED: 5, AVAILABLE: 5

# 2. Check pod health
kubectl get pods -n apps -l app=myapp
# Expected: STATUS: Running, READY: 1/1 for all pods

# 3. Check logs
kubectl logs -f -n apps deployment/myapp --tail=50

# 4. Test application
curl https://myapp.fluxibri.lan/health
# Expected: {"status":"ok","version":"1.0.0"}

# 5. Check metrics
kubectl top pod -n apps -l app=myapp
# Expected: CPU and memory within limits

# 6. Verify ingress routing
kubectl get ingressroute -n apps
# Expected: myapp route shows "Ok"
```

---

## Phase 6: Advanced Deployment Patterns

### 6.1 Blue-Green Deployment

```bash
# Deploy new version (green) alongside old (blue)
kubectl apply -k deploy/k3s/apps/myapp/overlays/green

# Test new version
curl https://myapp-green.fluxibri.lan/health

# Switch traffic when ready
kubectl patch service myapp -p '{"spec":{"selector":{"version":"green"}}}'

# Rollback if needed
kubectl patch service myapp -p '{"spec":{"selector":{"version":"blue"}}}'
```

### 6.2 Canary Deployment

```bash
# Send 10% traffic to new version
kubectl patch virtualservice myapp -p '
{
  "spec": {
    "hosts": [{"weight": 90, "subset": "v1.0.0"}, 
              {"weight": 10, "subset": "v1.1.0"}]
  }
}'

# Monitor metrics
kubectl logs -f -n apps deployment/myapp-v1.1.0

# Gradually increase to 100%
kubectl patch virtualservice myapp -p '
{
  "spec": {
    "hosts": [{"weight": 0, "subset": "v1.0.0"}, 
              {"weight": 100, "subset": "v1.1.0"}]
  }
}'
```

### 6.3 Rolling Update (Default)

```bash
# Automatic zero-downtime update
# Strategy: maxSurge=1, maxUnavailable=0

# Change image tag
kubectl set image deployment/myapp \
  myapp=192.168.1.12:5000/myapp:2.0.0 -n apps

# Watch progress
kubectl rollout status deployment/myapp -n apps -w

# Rollback if needed
kubectl rollout undo deployment/myapp -n apps
```

---

## Phase 7: Troubleshooting

### 7.1 Build Failures

```bash
# Check buildkit pod status
kubectl get pods -n kube-system -l app=buildkit

# View buildkit logs
kubectl logs -f -n kube-system deployment/buildkit-amd64

# Test connectivity
docker buildx du

# Rebuild without cache (clean build)
docker buildx build --no-cache -t myapp:latest .
```

### 7.2 Deployment Failures

```bash
# Check pod events
kubectl describe pod <pod-name> -n apps

# View logs
kubectl logs -f -n apps pod/myapp-xxx

# Check resource quotas
kubectl describe quota -n apps

# Check network policies
kubectl get networkpolicies -n apps

# Port-forward for debugging
kubectl port-forward -n apps pod/myapp-xxx 8000:8000
curl http://localhost:8000/health
```

### 7.3 Image Registry Issues

```bash
# Check registry connectivity
curl http://192.168.1.12:5000/v2/_catalog

# Check image exists
curl -I http://192.168.1.12:5000/v2/myapp/manifests/1.0.0

# Check image pull policy
kubectl get deployment myapp -n apps -o yaml | grep -A5 imagePullPolicy

# Force image pull (clear cache)
kubectl rollout restart deployment/myapp -n apps
```

---

## Phase 8: SOTA Compliance Checklist

Before deploying to production, verify:

### Security

- [ ] Image scanned for vulnerabilities: `trivy image 192.168.1.12:5000/myapp:1.0.0`
- [ ] Non-root user (UID 1000+) in Dockerfile
- [ ] Read-only root filesystem enabled
- [ ] No privileged containers
- [ ] RBAC: ServiceAccount with minimal permissions
- [ ] Network policies: Ingress/Egress explicitly defined

### Reliability

- [ ] Health checks: startup, liveness, readiness probes
- [ ] Resource requests/limits defined
- [ ] Pod disruption budget (PDB) configured
- [ ] Replica count ≥2 for HA
- [ ] Logging to stdout (not files)
- [ ] Metrics exposed on `/metrics` endpoint

### Operations

- [ ] Image pushed to private registry (192.168.1.12:5000)
- [ ] Manifests in Git (deploy/k3s/apps/myapp/)
- [ ] Documentation in README.md
- [ ] Multi-arch support (linux/amd64, linux/arm64)
- [ ] Configuration as ConfigMap (not hardcoded)
- [ ] Secrets in Kubernetes Secret resource (encrypted at rest)

### Observability

- [ ] Prometheus metrics exposed
- [ ] Logs captured by container runtime
- [ ] Distributed tracing enabled (if applicable)
- [ ] Alerting rules configured

---

## Summary: Canonical Developer Workflow

```bash
# 1. DEVELOP
git clone ssh://git@github.com:fluxibri/fluxibri-core.git
cd fluxibri-core
vi cmd/myapp/main.go

# 2. BUILD (multi-arch, all platforms simultaneously)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:1.0.0 \
  --push .

# 3. DEPLOY (GitOps with Kustomize)
vi deploy/k3s/apps/myapp/base/kustomization.yaml  # update version
git add -A && git commit -m "chore: deploy v1.0.0"
kubectl apply -k deploy/k3s/apps/myapp/overlays/production

# 4. VERIFY
kubectl rollout status deployment/myapp -n apps -w
curl https://myapp.fluxibri.lan/health
kubectl logs -f -n apps deployment/myapp

# 5. MONITOR
kubectl top pod -n apps -l app=myapp
curl https://prometheus.fluxibri.lan -k  # Check metrics
```

**Key Principles:**
- ✅ Everything in Git (IaC)
- ✅ Distributed builds on cluster (native compilation)
- ✅ Multi-arch support (no emulation)
- ✅ RBAC-aware deployments (minimal permissions)
- ✅ Zero-downtime updates (rolling updates)
- ✅ SOTA standards (health checks, resource limits, security context)

---

**Documentation:**
- Registry Configuration: `docs/3_reference/REGISTRY_BUILD_QUICKREF.md`
- Buildkit Deep Dive: `docs/3_reference/Multi_Arch_Build_Complete_Reference.md`
- Application Deployment: `docs/2_how-to/deploy/Application_Deployment_Guide.md`
- Production Readiness: `docs/5_development/PRODUCTION_READINESS_AUDIT.md`

**Next:** Deploy a sample application following this guide!
