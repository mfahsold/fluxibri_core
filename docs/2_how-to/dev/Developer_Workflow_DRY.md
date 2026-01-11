---
title: "Developer Workflow (DRY Edition)"
summary: "Streamlined path: Code → Build Multi-Arch → Test in Cluster → Ship"
updated: 2026-01-09
---

# Developer Workflow (DRY Edition)

**Goal:** Get developers from code to production in < 5 minutes using distributed multi-arch builds.

**Audience:** Developers who want to build services locally and deploy them to the Fluxibri K3s cluster.

**Philosophy:** DRY (Don't Repeat Yourself) + KISS (Keep It Simple) + SOTA (State of the Art)

---

## 🎯 Quick Navigation

| I want to... | Jump to... |
|--------------|------------|
| Start fresh (new developer) | [1. First-Time Setup](#1-first-time-setup-15-min) |
| Build multi-arch images | [2. Build Images](#2-build-multi-arch-images-2-5-min) |
| Deploy to cluster | [3. Deploy Services](#3-deploy-to-cluster-1-min) |
| Test my changes | [4. Test & Iterate](#4-test--iterate-30-sec) |
| Debug issues | [5. Troubleshooting](#5-troubleshooting) |

---

## 🚀 The 3-Step Workflow

```mermaid
graph LR
    A[Write Code] --> B[Build Multi-Arch]
    B --> C[Deploy to Cluster]
    C --> D[Test & Verify]
    D --> A
```

**Total time per iteration:** ~3-4 minutes (first build 5-10 min, cached rebuild 30-60 sec)

---

## 1. First-Time Setup (15 min)

### Prerequisites Check

```bash
# Run automated check
bash scripts/dev-quickstart.sh

# Or manual check
docker version    # 24+
kubectl version   # 1.28+
make --version    # GNU Make
git --version     # 2.30+
```

### Kubectl Access (The Canonical Way™)

**One-liner setup:**

```bash
# Fetch fresh kubeconfig with insecure-skip-tls-verify
ssh codeai@192.168.1.12 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/192.168.1.12/g' | \
  sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
  > ~/.kube/config

# Verify cluster access
kubectl cluster-info
kubectl get nodes  # Should show 7 nodes Ready
```

**Why `insecure-skip-tls-verify`?**
- ✅ Standard for self-signed K3s in trusted LANs
- ✅ No manual CA installation needed
- ✅ Survives K3s cert rotation
- ✅ Works across all 7 cluster nodes

**Full docs:** [DX_Quick_Reference.md](DX_Quick_Reference.md#1-kubectl-access-any-node--cluster)

### Registry Trust (Recommended)

```bash
# Preferred: run the TLS helper once per node list change
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh

# Verify NodePort proxy after the helper finishes
curl -vk https://192.168.1.12:30500/v2/_catalog
```

- The helper emits the CA, rewrites `/etc/rancher/k3s/registries.yaml`, and installs the NAT redirect so `192.168.1.12:5000` points to the NodePort/ClusterIP. Today the curl command still times out while `registry-test` pods log “Trying 192.168.1.12:30500” before being killed, so when that happens inspect `sudo nft list chain ip nat {PREROUTING,OUTPUT}` **and** `sudo nft list chain ip filter` (or the `KUBE-EXTERNAL-SERVICES` chain) for dropped `tcp/30500` packets before you assume the registry pod is unhealthy.
- Note: The CA/certs end up in `/etc/rancher/k3s/registry-tls/` and `/etc/docker/certs.d/...`, so you only need to run the helper from one machine per node. Developers can still set `registry.insecure=true` while experimenting, but revert to the helper before shipping.
- See docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md for why the secure registry handshake is blocking the distributed Exo DaemonSet and vLLM StatefulSet today.

### Builder Setup (One-Time)

```bash
# Automated setup across all 7 nodes
bash scripts/setup-distributed-buildkit.sh

# Verify builder health
docker buildx ls | grep fluxibri-builder
# Expected: fluxibri-builder with 7 nodes (linux/amd64, linux/arm64)

# Test builder
docker buildx inspect fluxibri-builder --bootstrap
```

**Troubleshooting:** If nodes show "waiting for connection", see [5. Troubleshooting](#5-troubleshooting)

---

## 2. Build Multi-Arch Images (2-5 min)

### Pattern A: Use Makefile (Recommended)

```bash
# Build specific service
make -C deploy/k3s build-mcp-filesystem  # or fetch, git, searxng

# Build all MCP servers
make -C deploy/k3s build-mcp-all

# Build Exo
make -C deploy/k3s build-exo

# Build custom service
make -C deploy/k3s build-<service-name>
```

**Makefile handles:**
- Multi-arch platforms (amd64+arm64)
- Registry push (192.168.1.12:5000)
- BuildKit cache optimization
- Image tagging (latest + version)

### Pattern B: Manual Buildx (Advanced)

```bash
# Build for both architectures
docker buildx build \
  --builder fluxibri-builder \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/myservice:latest \
  --push \
  .

# Build for single architecture (faster)
docker buildx build \
  --builder fluxibri-builder \
  --platform linux/amd64 \
  -t 192.168.1.12:5000/myservice:amd64 \
  --push \
  .
```

**First build:** 5-10 minutes (downloads base images)  
**Cached rebuild:** 30-60 seconds (uses BuildKit cache)

### Pattern C: Per-Arch Split (GPU-specific)

```bash
# AMD64 only (GPU workloads)
docker buildx build \
  --builder fluxibri-builder \
  --platform linux/amd64 \
  -f Dockerfile.gpu \
  -t 192.168.1.12:5000/myservice:gpu-amd64 \
  --push \
  .

# ARM64 only (Jetson, Pi)
docker buildx build \
  --builder fluxibri-builder \
  --platform linux/arm64 \
  -f Dockerfile.jetson \
  -t 192.168.1.12:5000/myservice:gpu-arm64 \
  --push \
  .
```

**Use case:** When GPU-specific code differs between architectures (AMD ROCm vs NVIDIA Tegra)

---

## 3. Deploy to Cluster (1 min)

### Pattern A: Declarative Kustomize (Recommended)

```bash
# Deploy core services
kubectl apply -k deploy/k3s/core/

# Deploy MCP servers
kubectl apply -k deploy/k3s/core/mcp-servers/

# Deploy apps
kubectl apply -k deploy/k3s/apps/

# Deploy specific service
kubectl apply -f deploy/k3s/apps/myservice/deployment.yaml
```

**Why Kustomize?**
- ✅ DRY: Base + overlays, no duplicate YAMLs
- ✅ Variants: dev/staging/prod from same base
- ✅ GitOps-friendly: declarative, auditable

### Pattern B: Makefile Targets (Quick Deploy)

```bash
# Deploy core stack
make -C deploy/k3s deploy-core

# Deploy MCP servers
make -C deploy/k3s deploy-mcp

# Deploy all
make -C deploy/k3s deploy-all
```

### Pattern C: Manual kubectl (Testing)

```bash
# Create deployment
kubectl create deployment myservice \
  --image=192.168.1.12:5000/myservice:latest

# Expose service
kubectl expose deployment myservice \
  --port=8080 \
  --type=ClusterIP

# Create ingress (Traefik)
kubectl apply -f - <<EOF
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: myservice
spec:
  rules:
  - host: myservice.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: myservice
            port:
              number: 8080
EOF
```

**Cleanup:** `kubectl delete deployment,service,ingress myservice`

### Exo sharded inference (special case)

- Exo is our distributed inference DaemonSet/StatefulSet. Always confirm the secure registry NodePort is reachable before scaling it, e.g. `curl -vk https://192.168.1.12:30500/v2/_catalog`. The helper (`bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh`) now runs a `python3` snippet that re-issues the CA, resyncs `/etc/rancher/k3s/registries.yaml`, and re-applies nft/iptables rules for both `tcp/5000` and NodePort `30500` before restarting k3s/docker; rerun it whenever certificates or netfilter rules change.
- If `curl` still times out or `kubectl describe pod exo-node-*` shows `http: server gave HTTP response to HTTPS client`, inspect host firewalls and the NAT (`sudo nft list chain ip nat PREROUTING | grep 30500`) because connection refusal still prevents kubelet from seeing `192.168.1.12:5000/exo:latest`.
- Monitor [docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md](../../docs/3_reference/status/DISTRIBUTED_INFERENCE_STATUS_2026-01-17.md) whenever you deploy Exo. It now documents the updated NAT helper, the NodePort reachability gap, and the new `vllm.worker.cpu_worker` cache `TypeError` plus `zmq.error.ZMQError('Operation not supported')` that are preventing the StatefulSet pod from staying ready.
- Deploy Exo via `make -C deploy/k3s deploy-exo` or `kubectl apply -k deploy/k3s/exo/`, then watch `kubectl get pods -n kubeai-system -l app=exo`. Until the `exo-node` pods leave `ImagePullBackOff`, the public inference endpoint remains `exo-noshard`.
- If the `exo-vllm` pod crashloops, capture its log (`kubectl logs -n kubeai-system exo-vllm-0`) and inspect `pyzmq`/`uvloop` with a debug pod (`kubectl run --rm -i --namespace=kubeai-system python -- py -m pip show pyzmq uvloop`), then pin or patch the dependency so the `ZMQError` disappears before scaling to multiple replicas.
- Keep the new [Cluster Scope & Roadmap](Cluster_Roadmap.md) handy so you understand the blockers, NodePort proof, and vLLM failure path before taking next steps.

## 4. Test & Iterate (30 sec)

### Check Deployment Status

```bash
# Quick status
kubectl get pods -l app=myservice

# Detailed status
kubectl describe deployment myservice

# Watch rollout
kubectl rollout status deployment/myservice
```

### View Logs

```bash
# Stream logs
kubectl logs -f -l app=myservice

# Last 100 lines
kubectl logs --tail=100 -l app=myservice

# All pods (multi-arch)
kubectl logs -l app=myservice --all-containers=true
```

### Test Service Locally

```bash
# Port-forward to localhost
kubectl port-forward svc/myservice 8080:8080

# Test endpoint
curl http://localhost:8080/health
```

### Test via Ingress

```bash
# Add to /etc/hosts
echo "192.168.1.12 myservice.fluxibri.lan" | sudo tee -a /etc/hosts

# Test via Traefik
curl https://myservice.fluxibri.lan/health
```

### Update & Redeploy (Fast Iteration)

```bash
# 1. Make code changes
vi cmd/myservice/main.go

# 2. Rebuild image (30-60 sec cached)
make -C deploy/k3s build-myservice

# 3. Restart pods (force pull new image)
kubectl rollout restart deployment/myservice

# 4. Watch rollout
kubectl rollout status deployment/myservice

# Total time: ~2-3 minutes per iteration
```

**Tip:** Use `imagePullPolicy: Always` in deployment for development

---

## 5. Troubleshooting

### Issue: Builder nodes "waiting for connection"

**Symptoms:**
```bash
docker buildx ls
# Node shows: waiting for connection
```

**Fix:**
```bash
# Re-run setup (restarts buildkitd with correct perms)
bash scripts/setup-distributed-buildkit.sh

# Verify nodes
docker buildx inspect fluxibri-builder
```

### Issue: Image pull failures (ImagePullBackOff)

**Symptoms:**
```bash
kubectl get pods
# Pod shows: ImagePullBackOff
```

**Diagnosis:**
```bash
kubectl describe pod <pod-name>
# Look for: "Failed to pull image" errors
```

**Common causes:**

1. **Registry not accessible from node:**
   ```bash
   # Check from node
   ssh codeai@<node-ip> 'curl http://192.168.1.12:5000/v2/_catalog'
   ```

2. **registries.yaml missing:**
   ```bash
   # Deploy to all nodes
   bash scripts/ops/push-registries.sh
   
   # Restart k3s services
   ssh codeai@<node-ip> 'sudo systemctl restart k3s-agent'
   ```

3. **Image doesn't exist:**
   ```bash
   # List images in registry
   curl http://192.168.1.12:5000/v2/_catalog | jq
   
   # Check specific image
   curl http://192.168.1.12:5000/v2/myservice/tags/list | jq
   ```

### Issue: Pod stuck in ContainerCreating

**Symptoms:**
```bash
kubectl get pods
# Pod shows: ContainerCreating for > 5 minutes
```

**Diagnosis:**
```bash
kubectl describe pod <pod-name>
# Look for: FailedMount, FailedScheduling events
```

**Common causes:**

1. **Missing volume/hostPath:**
   ```bash
   # Example: mcp-filesystem needs /home/codeai/fluxibri_core
   ssh codeai@<node-ip> 'mkdir -p /home/codeai/fluxibri_core'
   
   # Or use PVC instead of hostPath
   ```

2. **Node selector mismatch:**
   ```bash
   # Check node labels
   kubectl get nodes --show-labels | grep gpu
   
   # Fix deployment nodeSelector
   vi deploy/k3s/apps/myservice/deployment.yaml
   ```

### Issue: Build fails with "exec format error"

**Symptoms:**
```bash
docker buildx build ...
# Error: exec /bin/sh: exec format error
```

**Cause:** Cross-architecture build without QEMU emulation or native builder

**Fix:**
```bash
# Use native builder per architecture
docker buildx build \
  --platform linux/amd64 \
  --builder fluxibri-builder \
  ...  # BuildKit routes to amd64 node automatically

# Or install QEMU (slower, not recommended)
docker run --privileged --rm tonistiigi/binfmt --install all
```

### Issue: DNS resolution failures

**Symptoms:**
```bash
kubectl logs <pod-name>
# Error: failed to resolve 'example.com'
```

**Fix:**
```bash
# Check CoreDNS
kubectl get pods -n kube-system -l k8s-app=kube-dns

# Restart CoreDNS if unhealthy
kubectl rollout restart deployment/coredns -n kube-system

# Verify DNS from pod
kubectl exec -it <pod-name> -- nslookup example.com
```

---

## 6. Best Practices (SOTA 2026)

### Build Performance

**DO:**
- ✅ Use BuildKit cache: `--cache-from=type=registry,ref=192.168.1.12:5000/myservice:cache`
- ✅ Multi-stage builds: separate build + runtime stages
- ✅ Native arch builds: let BuildKit route to correct node
- ✅ Layer caching: order Dockerfile from least → most changed

**DON'T:**
- ❌ Cross-compile in Dockerfile: use native builders
- ❌ `--no-cache`: destroys BuildKit cache benefits
- ❌ Large COPY commands: use .dockerignore

### Deployment Patterns

**DO:**
- ✅ Use Kustomize: base + overlays for variants
- ✅ Resource limits: set requests/limits per tier
- ✅ Health probes: liveness + readiness checks
- ✅ Rolling updates: maxUnavailable=0 for zero downtime

**DON'T:**
- ❌ Hardcode image tags: use Kustomize `images:` field
- ❌ Duplicate YAMLs: violates DRY principle
- ❌ Manual pod deletion: use `kubectl rollout restart`

### Testing

**DO:**
- ✅ Test both architectures: verify amd64 + arm64 pods
- ✅ Load test: simulate production traffic
- ✅ Monitor logs: use `kubectl logs -f --tail=100`
- ✅ Metrics: Prometheus + Grafana dashboards

**DON'T:**
- ❌ Assume same behavior: GPU vs CPU vs ARM may differ
- ❌ Skip health checks: pods may start but not be ready
- ❌ Ignore resource usage: monitor CPU/mem/disk

---

## 7. Common Patterns

### Pattern: Multi-Arch with Conditional Code

```dockerfile
# Dockerfile with arch-specific optimizations
FROM --platform=$BUILDPLATFORM python:3.11-slim AS base

# Install deps
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Conditional GPU support
FROM base AS amd64
RUN pip install torch --index-url https://download.pytorch.org/whl/rocm6.0

FROM base AS arm64  
RUN pip install torch  # ARM CPU-only

# Final stage (auto-selects amd64 or arm64)
FROM $TARGETARCH AS final
COPY app/ /app/
CMD ["python", "/app/main.py"]
```

### Pattern: Node Affinity for GPU

```yaml
# Deploy GPU pods to GPU nodes only
apiVersion: apps/v1
kind: Deployment
metadata:
  name: myservice-gpu
spec:
  template:
    spec:
      nodeSelector:
        fluxibri.ai/gpu-enabled: "true"
      tolerations:
      - key: "gpu"
        operator: "Exists"
        effect: "NoSchedule"
      containers:
      - name: myservice
        image: 192.168.1.12:5000/myservice:gpu-amd64
        resources:
          limits:
            amd.com/gpu: "1"  # AMD GPU
```

### Pattern: MCP Server Integration

```json
// .vscode/settings.json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "myservice-mcp": {
          "command": "kubectl",
          "args": [
            "exec", "-i", 
            "deployment/myservice-mcp", 
            "--", 
            "python", "-m", "mcp_server_myservice"
          ]
        }
      }
    }
  }
}
```

---

## 8. Quick Reference Commands

```bash
# Build
make -C deploy/k3s build-<service>

# Deploy
kubectl apply -k deploy/k3s/<path>/

# Status
kubectl get pods -l app=<service>
kubectl logs -f -l app=<service>

# Update
kubectl rollout restart deployment/<service>
kubectl rollout status deployment/<service>

# Debug
kubectl describe pod <pod-name>
kubectl exec -it <pod-name> -- /bin/sh

# Cleanup
kubectl delete deployment,service,ingress <service>
```

---

## 9. Next Steps

✅ **You've completed the workflow!** You can now:

1. **Build multi-arch images** in 30-60 seconds (cached)
2. **Deploy to cluster** in < 1 minute (declarative)
3. **Test & iterate** in 2-3 minutes per cycle
4. **Scale to production** (add more nodes to builder)

### Advanced Topics

- **GitOps with Flux/ArgoCD:** [Deploy Flux Guide](../deploy/GitOps_Flux_Setup.md)
- **GPU Workloads:** [GPU Deployment Guide](../deploy/GPU_INFERENCE_DEPLOYMENT.md)
- **MCP Server Development:** [MCP Developer Setup](MCP_Developer_Setup.md)
- **Energy Monitoring:** [Kepler Setup Guide](../setup/Kepler_Energy_Monitoring.md)

### Get Help

- **Slack:** #fluxibri-dev
- **GitHub Issues:** https://github.com/fluxibri/fluxibri_core/issues
- **Docs:** [Documentation Hub](../../index.md)

---

**Last Updated:** 2026-01-09  
**Authors:** Fluxibri DevOps Team  
**Status:** ✅ Production-ready, tested on 7-node cluster
