---
title: "Day-1 Deployment SOP"
summary: "Step-by-step checklist for fresh Fluxibri cluster deployment"
updated: 2026-01-19
---

# Day-1 Deployment SOP

Standard Operating Procedure for deploying a fresh Fluxibri cluster from scratch.

---

## Prerequisites Checklist

Before starting, ensure you have:

- [ ] K3s cluster running (control plane + worker nodes)
- [ ] `kubectl` configured with cluster access
- [ ] Docker with Buildx installed
- [ ] Git clone of fluxibri_core repository
- [ ] Network connectivity between all nodes

**Verify Prerequisites:**
```bash
# Check cluster access
kubectl cluster-info
kubectl get nodes -o wide

# Check Docker/Buildx
docker buildx version
```

---

## Phase 1: Core Infrastructure (Day 1, Morning)

### 1.1 Container Registry

```bash
# Deploy container registry
kubectl apply -k deploy/k3s/core/container-registry/

# Verify registry is running
kubectl get pods -n container-registry
kubectl get svc -n container-registry

# Test registry connectivity
curl http://registry.container-registry.svc.cluster.local:5000/v2/_catalog
```

**Validation:** Registry responds with `{"repositories":[]}`

### 1.2 Build Environment Setup

```bash
cd /path/to/fluxibri_core

# Run environment check
make dev-check

# If builder missing, create it
make dev-setup

# Verify unified deploy script works
./scripts/deploy.sh --help
```

**Validation:** `make dev-check` shows all OK, deploy script lists available services

### 1.3 Label Worker Nodes

```bash
# Label nodes by capability
kubectl label node <gpu-node> fluxibri/gpu=true
kubectl label node <amd-node> fluxibri/arch=amd64
kubectl label node <arm-node> fluxibri/arch=arm64

# Verify labels
kubectl get nodes --show-labels
```

---

## Phase 2: LLM Inference Stack (Day 1, Afternoon)

### 2.1 Build llama.cpp Images

```bash
# Canonical method: unified deploy script (auto-detects registry)
./scripts/deploy.sh llama-cpp cpu --build

# Or for GPU variants:
./scripts/deploy.sh llama-cpp rocm --build        # AMD GPU
./scripts/deploy.sh llama-cpp cuda-jetson --build # NVIDIA Jetson
```

**Validation:** Images appear in registry
```bash
# Get a node IP first
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
curl http://${NODE_IP}:30500/v2/_catalog
```

### 2.2 Deploy LLM Stack

```bash
# Deploy llama-box
make deploy-llama-box

# Monitor deployment
kubectl get pods -n llama-box-system -w

# Wait for all workers to be Running (model download can take 5-10 min)
```

### 2.3 Verify LLM API

```bash
# Health check
curl http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/health

# List models
curl http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1/models

# Test inference
curl -X POST http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello!"}]}'
```

**Validation:** API responds with generated text

---

## Phase 3: Networking & Ingress (Day 1, Late Afternoon)

### 3.1 Deploy Traefik Ingress

```bash
kubectl apply -k deploy/k3s/core/traefik/
kubectl get pods -n traefik-system
```

### 3.2 Configure TLS (Optional but Recommended)

See: `docs/2_how-to/setup/TLS_Certificate_Management.md`

---

## Phase 4: Validation & Smoke Tests

### 4.1 Cluster Health Check

```bash
# Run cluster doctor
make cluster-doctor

# Check all namespaces
kubectl get pods -A | grep -v Running | grep -v Completed
```

### 4.2 API Smoke Tests

```bash
# LLM API
curl http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/health

# Registry
curl http://registry.container-registry.svc.cluster.local:5000/v2/_catalog
```

### 4.3 Performance Baseline

```bash
# Simple inference latency test
time curl -s -X POST http://llama-rpc-api.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Say hello"}],"max_tokens":10}'
```

Record baseline metrics for future comparison.

---

## Deployment Verification Checklist

| Component | Namespace | Validation Command | Expected |
|-----------|-----------|-------------------|----------|
| Registry | container-registry | `curl .../v2/_catalog` | `{"repositories":[...]}` |
| LLM Workers | llama-box-system | `kubectl get pods` | All Running |
| LLM API | llama-box-system | `curl .../health` | 200 OK |
| Traefik | traefik-system | `kubectl get pods` | Running |

---

## Troubleshooting Quick Reference

| Issue | Diagnosis | Solution |
|-------|-----------|----------|
| Worker stuck in Pending | `kubectl describe pod <name>` | Check node resources, labels |
| ImagePullBackOff | `kubectl logs <pod>` | Verify registry, image exists |
| API not responding | `kubectl port-forward svc/... 8080:8080` | Test locally, check logs |
| Model download slow | `kubectl logs <pod>` | Check HuggingFace connectivity |

---

## Next Steps After Day 1

1. **Load additional models** - See MIGRATION.md section 9 (multimodal)
2. **Configure monitoring** - Deploy Prometheus/Grafana stack
3. **Set up backups** - Configure PV backup procedures
4. **Performance tuning** - Review RPC-TESTING.md for optimization

---

## Related Documentation

- [MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md) - Complete LLM stack reference
- [Cluster Operations Runbook](../2_how-to/ops/Cluster_Operations_Runbook.md) - Operations procedures
- [DEVELOPER_QUICKSTART.md](../DEVELOPER_QUICKSTART.md) - Developer setup

---

*Last updated: 2026-01-19*
