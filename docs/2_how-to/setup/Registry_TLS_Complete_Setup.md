---
title: "Docker Registry TLS Setup - Complete Guide"
summary: "Production-ready HTTPS registry for K3s cluster with proper certificate management"
updated: 2026-01-05
---

# Docker Registry TLS/HTTPS Setup

> Note: This document is superseded by the canonical guide
> [Registry TLS & Distributed Multi-Arch Build Guide](../deploy/Registry_TLS_Distributed_Build_Guide.md).
> Prefer the canonical guide for the latest, single-source instructions. Keep this page for background details.

## Problem Statement

**The Core Issue:**
- K3s nodes expect HTTPS registry (secure by default)
- Standard HTTP registry setup creates ImagePullBackOff errors
- Docker CLI and K3s/containerd have different TLS validation requirements
- Workarounds (insecure-skip-verify, HTTP registries) compromise security

**Root Cause:**
```
Control Plane (HTTP registry) ≠ Worker Nodes (HTTPS expectation)
→ ImagePullBackOff on all worker deployments
```

## Solution: Proper TLS/HTTPS Registry

### Architecture

```
┌─────────────────────────────────────────────────────────┐
│  Build Machine (Local Workstation)                       │
│  └─ Docker CLI with CA cert installed                    │
└────────────────────┬────────────────────────────────────┘
                     │
                     │ docker push
                     ▼
┌─────────────────────────────────────────────────────────┐
│  Registry Service (K3s)                                   │
│  ├─ Pod: docker-registry:latest                           │
│  ├─ Service: 192.168.1.12:5000                            │
│  ├─ TLS: registry.fluxibri.lan (self-signed, proper)      │
│  └─ Replicas: 1 (can scale to 3 for HA)                   │
└────────────────────┬────────────────────────────────────┘
                     │
        ┌────────────┼────────────┐
        │            │            │
        ▼            ▼            ▼
    ┌────────┐  ┌────────┐  ┌────────┐
    │ Node 1 │  │ Node 2 │  │ Node 3 │
    │ (K3s)  │  │ (K3s)  │  │ (K3s)  │
    │ ✅TLS  │  │ ✅TLS  │  │ ✅TLS  │
    └────────┘  └────────┘  └────────┘
    All 7 nodes: registries.yaml with proper TLS config
```

### Key Components

1. **Self-Signed Certificate (Proper)**
   - CN: `registry.fluxibri.lan`
   - SANs: Domain + IPs + K8s DNS names
   - 2048-bit RSA, 365-day validity
   - All nodes have copy in `/etc/rancher/k3s/registry-tls/`

2. **K3s registries.yaml (All Nodes)**
   ```yaml
   configs:
     "registry.fluxibri.lan:5000":
       tls:
         cert_file: "/etc/rancher/k3s/registry-tls/registry.crt"
         key_file: "/etc/rancher/k3s/registry-tls/registry.key"
         ca_file: "/etc/rancher/k3s/registry-tls/registry.crt"
   ```
   - Tells K3s/containerd to trust the certificate
   - Works for both image pulls and cross-node communication

3. **Docker CLI Configuration**
   ```
   /etc/docker/certs.d/registry.fluxibri.lan:5000/ca.crt
   /etc/docker/certs.d/192.168.1.12:5000/ca.crt
   ```
   - Allows `docker push/pull` to work
   - No insecure-registries needed

### Setup Steps

#### 1. Run the Setup Script (First Time Only)

```bash
cd /home/codeai/fluxibri_core
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh
```

**What it does:**
- Generates self-signed certificate with proper SANs
- Deploys registries.yaml to all 7 K3s nodes via SSH
- Configures Docker CLI with CA certificate
- Validates setup and waits for K3s to restart

**Duration:** 5-7 minutes (includes K3s restarts)

#### 2. Verify Setup

```bash
# Check all nodes are Ready
kubectl get nodes
# Expected: 7 nodes, all Ready

# Check registry is accessible from pods
kubectl run --rm -it registry-test --image=alpine:latest \
  -- wget -q -O- https://192.168.1.12:5000/v2/

# Check certificate is valid
echo | openssl s_client -connect 192.168.1.12:5000 2>/dev/null | \
  openssl x509 -noout -text | grep -E "Subject:|Not After|DNS:"
```

#### 3. Build and Push Images

**From any machine with Docker:**

```bash
# Build image
docker build -t registry.fluxibri.lan:5000/myapp:latest .

# Push to registry
docker push registry.fluxibri.lan:5000/myapp:latest

# Or use IP address directly
docker push 192.168.1.12:5000/myapp:latest
```

**From inside Kubernetes:**

```bash
# Pods can use either name or IP
apiVersion: v1
kind: Pod
metadata:
  name: myapp
spec:
  containers:
  - name: myapp
    image: registry.fluxibri.lan:5000/myapp:latest  # or 192.168.1.12:5000/myapp:latest
    imagePullPolicy: IfNotPresent
```

## Troubleshooting

### Issue: ImagePullBackOff on Worker Nodes

**Symptom:**
```
kubectl describe pod <pod> | grep -A 3 "Failed to pull"
→ Error: "http: server gave HTTP response to HTTPS client"
```

**Solution:**
- Verify `registries.yaml` exists on the node: `ssh node cat /etc/rancher/k3s/registries.yaml`
- Verify TLS certificate exists: `ssh node ls -la /etc/rancher/k3s/registry-tls/`
- Check K3s was restarted: `ssh node sudo systemctl status k3s-agent`
- Re-run setup script if needed

### Issue: Docker Push Fails

**Symptom:**
```
Error: "x509: certificate signed by unknown authority"
```

**Solution:**
- Check Docker cert directory: `ls /etc/docker/certs.d/`
- Verify CA certificate is installed: `cat /etc/docker/certs.d/*/ca.crt`
- Restart Docker: `sudo systemctl restart docker`

### Issue: Certificate Expired Warning

**Expected behavior:** Self-signed certificates show warnings in browsers (safe to ignore for local dev).

**Production migration:**
See "Phase 2: Production Certificate" below.

## Maintenance

### Certificate Renewal

Before expiry (365 days), run:
```bash
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh
```

This will:
- Generate new certificate
- Deploy to all nodes
- Restart K3s services
- Update Docker CLI certs

### Backup Certificates

```bash
# Backup to secure location
tar czf registry-tls-backup-$(date +%Y%m%d).tar.gz \
  /etc/rancher/k3s/registry-tls/ \
  /etc/docker/certs.d/

# Store securely (e.g., encrypted USB, secure storage)
```

### Add New Node to Cluster

After adding a new node and joining K3s:

```bash
# Copy certs and config to new node
ssh newnode "mkdir -p /etc/rancher/k3s/registry-tls"
ssh newnode "mkdir -p /etc/docker/certs.d/"

# Copy certificate
scp /etc/rancher/k3s/registry-tls/registry.crt \
  newnode:/tmp/registry.crt
ssh newnode "sudo mv /tmp/registry.crt /etc/rancher/k3s/registry-tls/"

# Copy registries.yaml
scp /etc/rancher/k3s/registries.yaml \
  newnode:/tmp/registries.yaml
ssh newnode "sudo mv /tmp/registries.yaml /etc/rancher/k3s/"

# Restart K3s on new node
ssh newnode "sudo systemctl restart k3s-agent"
```

## Phase 2: Production Certificate (Future)

For production deployments, consider:

### Option 1: Let's Encrypt with DNS Challenge

**Pros:**
- Browser trusted (no warnings)
- Fully automated renewal
- Best for external-facing registry

**Cons:**
- Requires public DNS for registry.fluxibri.lan
- More complex setup

**Implementation:**
```bash
# Use cert-manager in K3s
helm repo add jetstack https://charts.jetstack.io
helm install cert-manager jetstack/cert-manager \
  --namespace cert-manager --create-namespace \
  --set installCRDs=true

# Create Certificate resource for registry
kubectl apply -f - << EOF
apiVersion: cert-manager.io/v1
kind: Certificate
metadata:
  name: registry-cert
  namespace: default
spec:
  secretName: registry-tls
  commonName: registry.fluxibri.lan
  issuerRef:
    name: letsencrypt-prod
    kind: ClusterIssuer
EOF
```

### Option 2: Internal CA (Most Secure for Cluster)

**Pros:**
- Full control of certificate lifecycle
- Can add/revoke anytime
- Scales to multiple registries
- Enterprise-grade setup

**Cons:**
- Manual CA management
- Need to trust CA certificate on build machines

**Implementation:**
```bash
# Create internal CA
openssl genrsa -out /etc/rancher/k3s/ca.key 4096
openssl req -x509 -new -nodes -key /etc/rancher/k3s/ca.key \
  -days 3650 -out /etc/rancher/k3s/ca.crt

# Sign registry certificate with CA
openssl req -new -key registry.key -out registry.csr
openssl x509 -req -days 365 -in registry.csr \
  -CA /etc/rancher/k3s/ca.crt \
  -CAkey /etc/rancher/k3s/ca.key \
  -CAcreateserial -out registry.crt

# Deploy CA cert to all nodes
# Repeat for docker CLI
```

## Multi-Architecture Builds

With proper TLS registry, multi-arch builds work smoothly:

```bash
# Setup buildx (cross-platform builds)
docker buildx create --use

# Build for both amd64 and arm64
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t registry.fluxibri.lan:5000/myapp:latest \
  --push \
  .

# Verify images in registry
curl -s https://192.168.1.12:5000/v2/myapp/manifests/latest \
  -H "Accept: application/vnd.docker.distribution.manifest.list.v2+json"
```

## Security Considerations

### Network Isolation

Registry is **only accessible within cluster network** (192.168.1.0/24):
- Not exposed to internet
- TLS prevents man-in-the-middle attacks between nodes
- No authentication needed (internal trusted network)

### To Add Authentication

If registry becomes public:

```yaml
# Registry with auth (htpasswd)
apiVersion: apps/v1
kind: Deployment
metadata:
  name: registry
spec:
  template:
    spec:
      containers:
      - name: registry
        image: registry:2
        env:
        - name: REGISTRY_AUTH
          value: "htpasswd"
        - name: REGISTRY_AUTH_HTPASSWD_REALM
          value: "Fluxibri Registry"
        - name: REGISTRY_AUTH_HTPASSWD_PATH
          value: "/auth/htpasswd"
        volumeMounts:
        - name: auth
          mountPath: /auth
      volumes:
      - name: auth
        secret:
          secretName: registry-htpasswd
```

## Best Practices (Implemented)

✅ **Proper Certificate:**
- Self-signed with correct SANs
- RSA 2048-bit encryption
- 1-year validity with renewal procedure

✅ **Consistent TLS Configuration:**
- Same certificate on all 7 nodes
- K3s and Docker CLI both configured
- No workarounds or insecure-skip-verify

✅ **Automated Deployment:**
- Single script deploys to all nodes
- SSH-based configuration (no manual SSH sessions)
- Idempotent (safe to re-run)

✅ **Validation & Testing:**
- Certificate verification
- K3s node status checks
- Registry connectivity tests

✅ **Documentation:**
- Clear setup instructions
- Troubleshooting guide
- Maintenance procedures
- Path to production-grade certificates

---

## Related Documentation

- [Node Bootstrap Guide](../node-bootstrap.md) - Setting up new nodes
- [K3s Multi-Node Deployment](./K3s_Multinode_Setup.md) - Cluster initialization
- [Registry Build Quick Reference](../3_reference/REGISTRY_BUILD_QUICKREF.md) - Build workflows

## Next Steps

1. Run `bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh`
2. Verify with `kubectl get nodes` (all Ready)
3. Build and push test image
4. Deploy test pod to verify pull works
5. Integrate with CI/CD (GitHub Actions, Tekton, etc.)
