---
title: "Registry TLS & Distributed Multi-Arch Build Guide"
summary: "Complete guide for CA-based TLS registry setup and distributed multi-arch image builds in Fluxibri cluster"
updated: 2026-01-07
---

# Registry TLS & Distributed Multi-Arch Build Guide

**Last Updated:** 2026-01-07
**Status:** ✅ Production (SOTA 2026)
**Cluster:** Fluxibri K3s (8 nodes: ARM64 + AMD64 + GPU)

---

## 📋 Overview

This guide covers the **state-of-the-art (SOTA) 2026** approach for:

1. **CA-Based TLS Registry:** Self-signed CA with proper X.509 certificate chains
2. **Node Trust Distribution:** Automated deployment of CA trust to all 8 K3s nodes
3. **PSS Security:** Pod Security Standards (restricted) compliance for registry
4. **Multi-Arch Builds:** Distributed BuildKit for native ARM64 + AMD64 images
5. **Developer Experience:** Single-command workflows with automatic trust

---

## 🎯 Why This Approach (vs. Previous Methods)

### ❌ Old Approach (Pre-2026)
- Reused server cert as CA (invalid X.509 chain)
- Manual cert distribution to nodes
- Root-privileged registry pods
- Insecure HTTP or self-signed without proper trust
- Cross-platform emulation builds (10x slower)

### ✅ New Approach (SOTA 2026)
- **Dedicated CA + signed server cert** (proper PKI)
- **Automated node trust** (single script)
- **PSS restricted** (non-root, seccomp, drop ALL caps)
- **HTTPS-only** with proper TLS verification
- **Native multi-arch builds** (distributed BuildKit)
- **Developer-friendly** (works with Docker CLI, Buildx, containerd)

---

## 🏗️ Architecture

### TLS Certificate Chain

```
Fluxibri Registry CA (self-signed, CA:TRUE)
    │
    └─→ registry.fluxibri.lan (server cert, CA:FALSE)
            - SAN: registry.fluxibri.lan, registry, 192.168.1.12
            - Extended Key Usage: serverAuth, clientAuth
```

### Trust Distribution

```
┌─────────────────────────────────────────────────────────┐
│ Control Plane (192.168.1.12)                             │
│  - Generate CA + server cert                             │
│  - Deploy registry-tls secret                            │
│  - Restart registry with TLS                             │
└─────────────────────────────────────────────────────────┘
                         │
        ┌────────────────┼────────────────┐
        │                │                │
        ▼                ▼                ▼
┌──────────────┐  ┌──────────────┐  ┌──────────────┐
│ Worker Node  │  │ Worker Node  │  │ Worker Node  │
│              │  │              │  │              │
│ CA → registries.yaml            │
│      /etc/rancher/k3s/          │
│        - ca_file: ca.crt        │
│        - mirrors: HTTPS         │
│                                 │
│ CA → Docker CLI                 │
│      /etc/docker/certs.d/       │
│        - ca.crt                 │
└─────────────────────────────────┘
```

---

## 🚀 Quick Start (TL;DR)

```bash
# 1. Generate CA + deploy trust to all nodes (one-time setup)
cd /home/codeai/fluxibri_core
sudo env SSH_AUTH_SOCK=$SSH_AUTH_SOCK bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh

# 2. Verify all nodes Ready
kubectl get nodes  # 8/8 Ready

# 3. Build + push multi-arch image (DRY via bake/Makefile)
# Either use the generic bake file (works for any Dockerfile):
DOCKER_BUILDKIT=1 REGISTRY=192.168.1.12:5000 NAMESPACE=fluxibri VERSION=latest \
  docker buildx bake -f deploy/k3s/core/mcp-servers/build.hcl \
  --set *.platform=linux/amd64,linux/arm64 \
  --set *.tags=192.168.1.12:5000/fluxibri/${target}:latest \
  --push

# Or a single-image build:
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myapp:latest \
  --push \
  .

# 4. Deploy to cluster
kubectl set image deployment/myapp myapp=192.168.1.12:5000/myapp:latest

# 5. Smoke test (recommended)
make mcp-smoke MCP_NAMESPACE=default  # example health gate for MCP servers
```

**That's it!** No manual cert distribution, no insecure flags, no workarounds.

---

## 📖 Detailed Setup

### Phase 1: Generate CA + Server Certificate

**Script:** `deploy/k3s/registry-tls-secure/setup-registry-tls.sh`

**What it does:**

1. **Generate CA:**

  ```bash
   openssl genrsa -out ca.key 4096
   openssl req -x509 -new -nodes -key ca.key -sha256 -days 365 \
     -out ca.crt \
     -config ca.conf \
     -subj "/CN=Fluxibri Registry CA/O=Fluxibri/C=DE"
   ```

1. **Generate Server Cert:**

  ```bash
   openssl genrsa -out registry.key 2048
   openssl req -new -key registry.key -out registry.csr -config cert.conf
   openssl x509 -req -in registry.csr -CA ca.crt -CAkey ca.key \
     -CAcreateserial -out registry.crt -days 365 -sha256 \
     -extensions v3_server -extfile cert.conf
   ```

1. **Validate:**

  ```bash
   openssl verify -CAfile ca.crt registry.crt
   # registry.crt: OK
   ```

**Key Config Details:**

- **CA Extensions:**
  - `basicConstraints = CA:TRUE`
  - `keyUsage = keyCertSign, cRLSign`
  - `extendedKeyUsage = serverAuth, clientAuth`

- **Server Extensions:**
  - `basicConstraints = CA:FALSE`
  - `keyUsage = digitalSignature, keyEncipherment`
  - `subjectAltName = DNS:registry.fluxibri.lan, IP:192.168.1.12, ...`

---

### Phase 2: Deploy Trust to All Nodes

**Automated by:** `setup-registry-tls.sh` Phase 2

**What it does for each node:**

1. **Create cert directory:**

  ```bash
   sudo mkdir -p /etc/rancher/k3s/registry-tls
   sudo chmod 0700 /etc/rancher/k3s/registry-tls
   ```

1. **Copy CA cert:**

  ```bash
   sudo cp ca.crt /etc/rancher/k3s/registry-tls/ca.crt
   sudo chmod 0644 /etc/rancher/k3s/registry-tls/ca.crt
   ```

1. **Write `registries.yaml`:**

  ```yaml
   # /etc/rancher/k3s/registries.yaml
   configs:
     "192.168.1.12:5000":
       tls:
         ca_file: "/etc/rancher/k3s/registry-tls/ca.crt"

   mirrors:
     "192.168.1.12:5000":
       endpoint:
         - "https://192.168.1.12:5000"
   ```

1. **Restart K3s:**

  ```bash
   sudo systemctl restart k3s-agent  # Workers
   sudo systemctl restart k3s         # Control plane
   ```

1. **Configure Docker CLI:**

  ```bash
   sudo mkdir -p /etc/docker/certs.d/192.168.1.12:5000
   sudo cp ca.crt /etc/docker/certs.d/192.168.1.12:5000/ca.crt
   ```

**Nodes Deployed:**

- `codeai@192.168.1.12` (Control Plane, RPi5)
- `codeaijetson@192.168.1.15` (Jetson Orin Nano)
- `codeai@192.168.1.16` (AMD64 worker)
- `codeai@192.168.1.17` (RPi5 worker)
- `codeai@192.168.1.37` (x86_64 worker)
- `codeai@192.168.1.157` (Esprimo)
- `codeai@192.168.1.237` (ThinkPad, Snapdragon X Elite)

---

### Phase 3: Enable TLS on Registry Deployment

**Manifest:** `deploy/k3s/base/registry.yaml`

**Key Components:**

1. **TLS Secret:**
   ```bash
   kubectl -n registry create secret generic registry-tls \
     --from-file=tls.crt=registry.crt \
     --from-file=tls.key=registry.key
   ```

2. **Deployment Patch:**
   ```yaml
   spec:
     template:
       spec:
         # Pod Security Context (PSS restricted)
         securityContext:
           runAsNonRoot: true
           runAsUser: 1000
           runAsGroup: 1000
           fsGroup: 1000
           seccompProfile:
             type: RuntimeDefault

         containers:
         - name: registry
           image: registry:2

           # TLS Environment
           env:
           - name: REGISTRY_HTTP_ADDR
             value: "0.0.0.0:5000"
           - name: REGISTRY_HTTP_TLS_CERTIFICATE
             value: "/certs/tls.crt"
           - name: REGISTRY_HTTP_TLS_KEY
             value: "/certs/tls.key"

           # Volume Mounts
           volumeMounts:
           - name: registry-storage
             mountPath: /var/lib/registry
           - name: registry-tls
             mountPath: /certs
             readOnly: true

           # Container Security Context
           securityContext:
             allowPrivilegeEscalation: false
             runAsNonRoot: true
             runAsUser: 1000
             runAsGroup: 1000
             readOnlyRootFilesystem: false
             capabilities:
               drop:
               - ALL

           # Health Checks
           livenessProbe:
             httpGet:
               path: /v2/
               port: 5000
               scheme: HTTPS
           readinessProbe:
             httpGet:
               path: /v2/
               port: 5000
               scheme: HTTPS

         volumes:
         - name: registry-storage
           persistentVolumeClaim:
             claimName: registry-pvc
         - name: registry-tls
           secret:
             secretName: registry-tls
   ```

3. **Deploy:**
   ```bash
   kubectl apply -f deploy/k3s/base/registry.yaml
   kubectl -n registry rollout status deploy/registry
   ```

---

## 🛠️ Multi-Arch Build Workflow

### Setup Distributed BuildKit (One-Time)

**Script:** `scripts/setup-distributed-buildkit.sh`

```bash
# Create multi-arch builder
docker buildx create \
  --name secure-multiarch \
  --driver docker-container \
  --config /home/codeai/fluxibri_core/buildkitd.toml \
  --use \
  --bootstrap
```

**Config:** `buildkitd.toml`

```toml
[registry."192.168.1.12:5000"]
  ca = ["/etc/docker/certs.d/192.168.1.12:5000/ca.crt"]
  http = false
  insecure = false
```

### Build + Push Multi-Arch Image

**Example Dockerfile:** `Dockerfile.exo-cached`

```dockerfile
# syntax=docker/dockerfile:1.4

FROM node:20-alpine AS base
WORKDIR /app

# Heavy dependencies with BuildKit cache
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install torch==2.5.1 --index-url https://download.pytorch.org/whl/cpu

# ... rest of Dockerfile
```

**Build Command:**

```bash
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/exo:latest \
  -f Dockerfile.exo-cached \
  --push \
  .
```

**Build Performance:**

- **Cold Build:** 5-10 minutes (downloads + installs)
- **Cached Rebuild:** 30-60 seconds (BuildKit cache hits)
- **ARM64:** Native on RPi5/Jetson (fast)
- **AMD64:** Native on x86 nodes (fast)
- **No Emulation:** QEMU avoided (10x faster)

---

## 🔒 Security Best Practices (SOTA 2026)

### Pod Security Standards (PSS)

**Namespace Label:**

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: registry
  labels:
    pod-security.kubernetes.io/enforce: restricted
    pod-security.kubernetes.io/audit: restricted
    pod-security.kubernetes.io/warn: restricted
```

**Compliance:**

- ✅ `runAsNonRoot: true` (UID 1000)
- ✅ `allowPrivilegeEscalation: false`
- ✅ `seccompProfile: RuntimeDefault`
- ✅ `capabilities.drop: [ALL]`
- ✅ `readOnlyRootFilesystem: false` (registry needs write)

### TLS Cipher Suites

**Registry Configuration:**

```yaml
env:
- name: REGISTRY_HTTP_TLS_CERTIFICATE
  value: "/certs/tls.crt"
- name: REGISTRY_HTTP_TLS_KEY
  value: "/certs/tls.key"
- name: REGISTRY_HTTP_TLS_MINIMUMTLS
  value: "tls1.2"
```

**Default Ciphers:** Modern TLS 1.2+ suites (no weak algorithms)

### Storage Permissions

**Critical:** Registry PVC must be writable by UID 1000 (non-root)

```bash
# On node hosting registry pod (e.g., codeaijetson@192.168.1.15)
PVC_PATH=$(kubectl get pv -o yaml | grep "path:" | head -1 | awk '{print $2}')
ssh codeaijetson@192.168.1.15 "sudo chown -R 1000:1000 $PVC_PATH"
```

**Automated by:** `setup-registry-tls.sh` Phase 3 (checks PVC node affinity)

---

## 🧪 Validation & Testing

### 1. Verify Node Trust

```bash
# Test containerd pull on any node
ssh codeai@192.168.1.17 'sudo crictl pull 192.168.1.12:5000/fluxibri/mcp-search:latest'
# Expected: Image is up to date for sha256:...

# Test Docker CLI
docker pull 192.168.1.12:5000/fluxibri/mcp-search:latest
# Expected: Status: Downloaded newer image for ...
```

### 2. Verify Registry TLS

```bash
# Check certificate
kubectl -n registry exec -it deploy/registry -- \
  openssl s_client -connect localhost:5000 -showcerts

# Expected:
# - Verify return code: 0 (ok)
# - Subject: CN=registry.fluxibri.lan
# - Issuer: CN=Fluxibri Registry CA

# Test API
curl -k --cacert /tmp/registry-tls-new/ca.crt https://192.168.1.12:5000/v2/_catalog
# Expected: {"repositories":["fluxibri/mcp-search","exo",...]}
```

### 3. Verify Multi-Arch Image

```bash
# Inspect manifest
docker buildx imagetools inspect 192.168.1.12:5000/fluxibri/mcp-search:latest

# Expected:
# Name:      192.168.1.12:5000/fluxibri/mcp-search:latest
# MediaType: application/vnd.oci.image.index.v1+json
# Digest:    sha256:...
#
# Manifests:
#   Name:      192.168.1.12:5000/fluxibri/mcp-search:latest@sha256:...
#   MediaType: application/vnd.oci.image.manifest.v1+json
#   Platform:  linux/amd64
#
#   Name:      192.168.1.12:5000/fluxibri/mcp-search:latest@sha256:...
#   MediaType: application/vnd.oci.image.manifest.v1+json
#   Platform:  linux/arm64
```

### 4. Deployment Test

```bash
# Create test deployment
kubectl create deployment registry-test \
  --image=192.168.1.12:5000/fluxibri/mcp-search:latest

# Verify pod pulls successfully
kubectl wait --for=condition=Ready pod -l app=registry-test --timeout=60s

# Check events
kubectl get events --sort-by=.metadata.creationTimestamp | grep registry-test
# Expected: Successfully pulled image "192.168.1.12:5000/..."
```

---

## 🐛 Troubleshooting

### Issue: NodePort `30500` rejects TLS connections

**Symptom:**

```
curl -vk https://192.168.1.12:30500/v2/_catalog
# ... hangs on "Trying 192.168.1.12:30500" or immediately returns Connection refused

kubectl run --rm -it curlimages/curl -- sh -c "curl -vk https://192.168.1.12:30500/v2/_catalog"
# -> Connection refused
```

**Diagnosis:**

- Run `bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh` and note that Phase 4 may still warn about the jsonpath predicate while the injected `registry-test` pod inside the cluster reports `wget: can't connect ... Connection refused`.
- Check the registry pod’s readiness events; `kubectl describe pod -n registry registry-<hash>` reports `readiness probe failed: dial tcp 10.<pod-ip>:5000: connect: connection refused`.
- Try `curl -vk https://10.<clusterIP>:5000/v2/_catalog` from inside the cluster; if that also fails with `Connection refused`, the pod is not answering the TLS port yet.
- Inspect `sudo nft list table ip nat` and `sudo nft list chain ip filter INPUT` on each node to ensure the previously injected DNAT and accept rules exist for `tcp/5000` and `tcp/30500`.

**Fix:**

[Re-run the TLS helper](#phase-4-validate-setup) to regenerate the CA/registries.yaml/nft rules on every node, then diagnose why the registry Pod is not listening (missing TLS secret, port conflicts, liveness failure). Once `/v2/` responds on the pod, the NodePort and ClusterIP routes stop refusing connections.

### Issue: `x509: certificate signed by unknown authority`

**Symptom:**

```
Failed to pull image: x509: certificate signed by unknown authority
```

**Diagnosis:**

```bash
# Check if CA exists on node
ssh codeai@192.168.1.X 'sudo ls -l /etc/rancher/k3s/registry-tls/ca.crt'

# Check registries.yaml syntax
ssh codeai@192.168.1.X 'sudo cat /etc/rancher/k3s/registries.yaml'
```

**Fix:**

```bash
# Re-run setup script to re-deploy certs
sudo env SSH_AUTH_SOCK=$SSH_AUTH_SOCK bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh
```

---

### Issue: Registry push fails with `500 Internal Server Error`

**Symptom:**

```
error: unexpected status from POST request: 500 Internal Server Error
unknown: unknown error
```

**Diagnosis:**

```bash
# Check registry logs
kubectl -n registry logs deploy/registry | tail -n 20

# Look for permission denied errors
# err.detail="filesystem: mkdir /var/lib/registry/...: permission denied"
```

**Fix:**

```bash
# Identify PVC path
PVC_PATH=$(kubectl get pv -o yaml | grep -A5 "name: registry-pvc" | grep "path:" | awk '{print $2}')

# Get node hosting registry pod
REGISTRY_NODE=$(kubectl -n registry get pod -l app=registry -o jsonpath='{.items[0].spec.nodeName}')

# Fix permissions
ssh $REGISTRY_NODE "sudo chown -R 1000:1000 $PVC_PATH"

# Restart registry
kubectl -n registry rollout restart deploy/registry
```

---

### Issue: Build fails with `failed to push ... dial tcp ... connection refused`

**Symptom:**

```
ERROR: failed to solve: failed to push 192.168.1.12:5000/myapp:latest: failed to do request: dial tcp 192.168.1.12:5000: connection refused
```

**Diagnosis:**

```bash
# Check registry pod status
kubectl -n registry get pods

# Check service
kubectl -n registry get svc registry

# Test connectivity from builder
docker buildx inspect --bootstrap
```

**Fix:**

```bash
# If registry pod not running
kubectl -n registry rollout status deploy/registry

# If service misconfigured
kubectl -n registry get svc registry -o yaml  # Verify port 5000

# If Docker daemon can't reach registry
sudo systemctl restart docker
```

---

### Issue: Multi-arch build slow (emulation detected)

**Symptom:**

```
Building ARM64 image on AMD64 host takes 10+ minutes
```

**Diagnosis:**

```bash
# Check builder platforms
docker buildx inspect --bootstrap

# Look for native vs. emulated platforms
# Expected: Multiple nodes with native architectures
```

**Fix:**

```bash
# Use distributed build across cluster
bash scripts/setup-distributed-buildkit.sh

# Verify native builders available
docker buildx ls
# Expected: secure-multiarch (docker-container) with multiple nodes
```

---

## 📚 Reference Documentation

### File Locations

| Component | Path |
|-----------|------|
| **Setup Script** | `deploy/k3s/registry-tls-secure/setup-registry-tls.sh` |
| **Registry Manifest** | `deploy/k3s/base/registry.yaml` |
| **BuildKit Config** | `buildkitd.toml` |
| **Example Dockerfile** | `Dockerfile.exo-cached` |
| **MCP Search Dockerfile** | `Dockerfile.mcp-search` |

### Related Guides

- `docs/3_reference/REGISTRY_BUILD_QUICKREF.md` - Quick reference commands
- `docs/3_reference/Multi_Arch_Build_Complete_Reference.md` - In-depth build guide
- **See:** `docs/2_how-to/build/Docker_BuildKit_Multi_Arch_Registry_Guide.md` — canonical distributed build & registry guide (5-minute quickstart content included)
- `AGENTS.md` - Full architecture documentation

### Upstream References

- **Docker Registry:** https://docs.docker.com/registry/configuration/#tls
- **Buildx Multi-Platform:** https://docs.docker.com/build/building/multi-platform/
- **K3s Registries:** https://docs.k3s.io/installation/private-registry
- **Pod Security Standards:** https://kubernetes.io/docs/concepts/security/pod-security-standards/

---

## 🎯 Best Practices Summary

### ✅ DO

- **Use dedicated CA** (not reused server cert)
- **Automate trust distribution** (single script for all nodes)
- **Enforce PSS restricted** (non-root, seccomp, drop ALL)
- **Use HTTPS-only** (no insecure HTTP fallback)
- **Cache BuildKit layers** (`--mount=type=cache`)
- **Validate after changes** (crictl pull, docker pull, kubectl deploy)
- **Monitor registry logs** (spot permission/TLS issues early)

### ❌ DON'T

- **Don't reuse server cert as CA** (invalid X.509 chain)
- **Don't run registry as root** (violates PSS)
- **Don't use HTTP** (even for "internal" registries)
- **Don't hardcode IPs** (use DNS/service names when possible)
- **Don't emulate cross-platform** (use native distributed builds)
- **Don't skip validation** (always test after setup)
- **Don't forget PVC permissions** (registry needs UID 1000 write access)

---

## 🔄 Maintenance

### Certificate Renewal (Annual)

```bash
# Re-run setup script (generates new certs automatically)
sudo env SSH_AUTH_SOCK=$SSH_AUTH_SOCK bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh

# Update registry secret
kubectl -n registry delete secret registry-tls
kubectl -n registry create secret generic registry-tls \
  --from-file=tls.crt=/tmp/registry-tls-new/registry.crt \
  --from-file=tls.key=/tmp/registry-tls-new/registry.key

# Restart registry
kubectl -n registry rollout restart deploy/registry
```

### Cleanup Unused Images

```bash
# Run registry garbage collection
kubectl -n registry exec -it deploy/registry -- \
  registry garbage-collect /etc/docker/registry/config.yml

# Or use automated CronJob (see deploy/k3s/iac/registry-gc-cronjob.yaml)
```

---

## 🚀 Next Steps

1. **Integrate with CI/CD:** Use this registry in Tekton/ArgoCD pipelines
2. **Add Image Scanning:** Integrate Trivy/Clair for vulnerability scanning
3. **Monitor Registry Metrics:** Prometheus + Grafana dashboards
4. **Backup Strategy:** Automate PVC snapshots (Velero, restic)
5. **HA Setup:** Multiple registry replicas with shared storage (NFS, Ceph)

---

## 🐛 Known Issues & Troubleshooting

### Issue: Internal Service Connections Fail (2026-01-11)

**Symptoms:**

- Registry pod runs successfully (readiness probe passes)
- External NodePort connections timeout (`curl https://192.168.1.12:30500/v2/_catalog`)
- Internal cluster connections fail (`kubectl run curl --image=curl -- curl -k https://registry.registry.svc.cluster.local:5000/v2/_catalog`)
- Pod-to-pod connections fail (even on same node)
- K3s/containerd cannot pull images: `dial tcp 192.168.1.12:5000: connect: connection refused`

**Root Cause:**

Server TLS certificate Subject Alternative Names (SAN) only include:

- `DNS:registry.fluxibri.lan, DNS:registry, DNS:registry.default, DNS:registry.default.svc, DNS:registry.default.svc.cluster.local`
- `IP:192.168.1.12, IP:127.0.0.1`

Missing: Pod IPs (10.42.x.x), ClusterIP (10.43.x.x), and other node IPs.

**Why Readiness Probe Works:**

- Uses `wget --no-check-certificate` from localhost (127.0.0.1)
- TLS certificate validation is skipped

**Impact:**

- Registry appears functional internally but fails all TLS validation
- Cannot pull images from registry (chicken-and-egg problem)
- NodePort inaccessible due to iptables rules not applying correctly

**Workaround (Temporary):**

Run registry in HTTP mode for internal cluster use:

```yaml
# deploy/k3s/base/registry.yaml - modify env vars
env:
  - name: REGISTRY_HTTP_ADDR
    value: "0.0.0.0:5000"
  # Remove TLS env vars
  # Remove volumeMount for /certs
```

**Proper Fix (Requires Code Change):**

Update `setup-registry-tls.sh` to include all possible IPs in certificate SAN:

```bash
[alt_names]
DNS.1 = registry.fluxibri.lan
DNS.2 = registry
DNS.3 = registry.default
DNS.4 = registry.default.svc
DNS.5 = registry.default.svc.cluster.local
IP.1 = 192.168.1.12    # Control plane
IP.2 = 127.0.0.1       # Localhost
IP.3 = 10.43.105.169   # Current cluster IP (check with kubectl get svc)
IP.4 = 10.42.0.0       # Pod CIDR range (approximate)
# Add all node IPs: 192.168.1.15, 192.168.1.16, etc.
```

**Status:** Identified 2026-01-11, no code changes made yet (per user request).

---

**Questions?** See `AGENTS.md` or file an issue.

**Changelog:**

- 2026-01-11: Added known issue with TLS certificate SAN limitations
- 2026-01-05: Initial SOTA guide with CA-based TLS + PSS security
